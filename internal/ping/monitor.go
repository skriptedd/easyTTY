package ping

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	workers          = 64
	defaultTimeoutMs = 1000
	minTimeoutMs     = 200
	maxTimeoutMs     = 5000
	minIntervalSec   = 1
	maxIntervalSec   = 3600
	maxHistory       = 40 // recent samples kept per host during repeated runs (>=0 ms, -1 = loss)
	flushEvery       = 250 * time.Millisecond
	lookupTimeout    = 2 * time.Second
	maxChanges       = 50 // per update; a whole /24 going dark is one message anyway
	maxLookups       = 16 // reverse DNS lookups at once, beside the pings
)

// Config is one pool run.
type Config struct {
	Spec        string `json:"spec"`
	TimeoutMs   int    `json:"timeoutMs"`   // per echo, 200–5000, 0 = 1000
	IntervalSec int    `json:"intervalSec"` // 0 = one round, else repeat every n seconds (1–3600)
	Names       bool   `json:"names"`       // reverse DNS for hosts that answer
	Ports       []int  `json:"ports"`       // TCP ports to try on every host (max. 8)
}

// Host is the state of one target.
type Host struct {
	Index    int       `json:"index"`
	Target   string    `json:"target"` // as typed: address or name
	IP       string    `json:"ip"`     // resolved address ("" until known)
	Name     string    `json:"name"`   // reverse DNS (with Names)
	Pinged   bool      `json:"pinged"` // has at least one result
	Alive    bool      `json:"alive"`
	RTTms    float64   `json:"rttMs"`
	MinRTTms float64   `json:"minRttMs,omitempty"`
	MaxRTTms float64   `json:"maxRttMs,omitempty"`
	AvgRTTms float64   `json:"avgRttMs,omitempty"`
	TTL      int       `json:"ttl"`
	Status   string    `json:"status"` // why not alive
	Sent     int       `json:"sent"`
	Received int       `json:"received"`
	Since    int64     `json:"since"`             // unix ms of the last change between alive and not
	History  []float64 `json:"history,omitempty"` // recent samples (>=0 ms, -1 = loss), only when repeating
	// Ports: one state per configured TCP port. A host that ignores ping
	// but has an open port counts as alive (NoPing).
	Ports  []PortState `json:"ports,omitempty"`
	NoPing bool        `json:"noPing,omitempty"`
}

// Change is a host that came up or went down between two rounds.
type Change struct {
	Target string `json:"target"`
	IP     string `json:"ip"`
	Name   string `json:"name"`
	Alive  bool   `json:"alive"`
}

// State is everything the dialog needs when it opens.
type State struct {
	Run     int    `json:"run"` // counts starts; updates carry it too
	Running bool   `json:"running"`
	Config  Config `json:"config"`
	Round   int    `json:"round"`
	Hosts   []Host `json:"hosts"`
	Up      int    `json:"up"`
	Down    int    `json:"down"`
	Started int64  `json:"started"`
}

// Update reports progress: the hosts that changed since the last update.
type Update struct {
	Run       int      `json:"run"`
	Round     int      `json:"round"`
	Running   bool     `json:"running"`
	RoundDone bool     `json:"roundDone"`
	Up        int      `json:"up"`
	Down      int      `json:"down"`
	Hosts     []Host   `json:"hosts"`
	Changes   []Change `json:"changes,omitempty"` // at most maxChanges
	CameUp    int      `json:"cameUp,omitempty"`  // all hosts that came up since the last update
	WentDown  int      `json:"wentDown,omitempty"`
}

// Monitor runs one pool at a time. The fields are hooks for tests.
type Monitor struct {
	NewPinger  func() (Pinger, error)
	LookupHost func(ctx context.Context, host string) (netip.Addr, error)
	LookupName func(ctx context.Context, addr netip.Addr) string
	Probe      Prober

	emit func(Update)

	ctl     sync.Mutex // one Start or Stop at a time
	mu      sync.Mutex
	run     int
	cancel  context.CancelFunc
	done    chan struct{}
	state   State
	targets []Target
	rttSum  []float64 // sum of successful RTTms per host index for AvgRTTms
	dirty   map[int]bool
	changes []Change
	cameUp  int // since the last update, all of them (changes keeps only a few)
	wentDn  int
	named   map[int]bool    // reverse lookup already tried
	lookups chan struct{}   // reverse lookups running at once
	lookWG  *sync.WaitGroup // the reverse lookups of this run
}

// New returns a monitor that reports through emit.
func New(emit func(Update)) *Monitor {
	return &Monitor{NewPinger: NewPinger, LookupHost: lookupHost, LookupName: lookupName, Probe: probeTCP, emit: emit}
}

// Normalize fills defaults and checks limits.
func (c Config) Normalize() (Config, error) {
	if c.TimeoutMs == 0 {
		c.TimeoutMs = defaultTimeoutMs
	}
	if c.TimeoutMs < minTimeoutMs || c.TimeoutMs > maxTimeoutMs {
		return c, errors.New("Wartezeit pro Ping: 200 bis 5000 ms")
	}
	if c.IntervalSec != 0 && (c.IntervalSec < minIntervalSec || c.IntervalSec > maxIntervalSec) {
		return c, errors.New("Wiederholen: alle 1 bis 3600 Sekunden")
	}
	c.Spec = strings.TrimSpace(c.Spec)
	ports, err := checkPorts(c.Ports)
	if err != nil {
		return c, err
	}
	c.Ports = ports
	return c, nil
}

// Start stops a previous run and pings cfg's pool in the background.
func (m *Monitor) Start(cfg Config) (State, error) {
	cfg, err := cfg.Normalize()
	if err != nil {
		return State{}, err
	}
	targets, err := Parse(cfg.Spec)
	if err != nil {
		return State{}, err
	}
	m.ctl.Lock()
	defer m.ctl.Unlock()
	p, err := m.NewPinger()
	if err != nil {
		return State{}, err
	}
	m.stop()

	hosts := make([]Host, len(targets))
	for i, t := range targets {
		hosts[i] = Host{Index: i, Target: t.Label()}
		if t.Addr.IsValid() {
			hosts[i].IP = t.Addr.String()
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	m.run++
	run := m.run
	m.cancel, m.done = cancel, make(chan struct{})
	m.targets, m.rttSum, m.dirty, m.changes, m.named = targets, make([]float64, len(targets)), map[int]bool{}, nil, map[int]bool{}
	m.cameUp, m.wentDn = 0, 0
	m.lookups, m.lookWG = make(chan struct{}, maxLookups), &sync.WaitGroup{}
	m.state = State{Running: true, Config: cfg, Hosts: hosts, Started: time.Now().UnixMilli()}
	st := m.snapshotLocked()
	done := m.done
	m.mu.Unlock()

	go m.loop(ctx, run, p, done)
	return st, nil
}

// Stop ends the current run and waits for it (at most one ping timeout).
func (m *Monitor) Stop() {
	m.ctl.Lock()
	defer m.ctl.Unlock()
	m.stop()
}

func (m *Monitor) stop() {
	m.mu.Lock()
	cancel, done := m.cancel, m.done
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done // also after a finished run: its last update is out once done closes
	}
}

// State returns a copy of the current (or last) run.
func (m *Monitor) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshotLocked()
}

func copyHost(h Host) Host {
	if len(h.History) > 0 {
		h.History = append([]float64(nil), h.History...)
	}
	if len(h.Ports) > 0 {
		h.Ports = append([]PortState(nil), h.Ports...)
	}
	return h
}

func (m *Monitor) snapshotLocked() State {
	st := m.state
	st.Run = m.run
	st.Hosts = make([]Host, len(m.state.Hosts))
	for i, h := range m.state.Hosts {
		st.Hosts[i] = copyHost(h)
	}
	return st
}

func (m *Monitor) loop(ctx context.Context, run int, p Pinger, done chan struct{}) {
	defer close(done)
	defer p.Close()
	stopFlush := make(chan struct{})
	flushed := make(chan struct{})
	go func() { // progress while a round runs
		defer close(flushed)
		t := time.NewTicker(flushEvery)
		defer t.Stop()
		for {
			select {
			case <-stopFlush:
				return
			case <-t.C:
				m.flush(run, false)
			}
		}
	}()
	m.mu.Lock()
	interval := time.Duration(m.state.Config.IntervalSec) * time.Second
	m.mu.Unlock()
	for {
		m.mu.Lock()
		m.state.Round++
		m.mu.Unlock()
		began := time.Now()
		m.round(ctx, p, run)
		if ctx.Err() != nil {
			break
		}
		m.flush(run, true)
		if interval == 0 {
			break
		}
		// "Every 5 s" counts from the start of a round: a round of many dead
		// hosts takes long itself, the next one then starts right away.
		select {
		case <-ctx.Done():
		case <-time.After(max(0, interval-time.Since(began))):
		}
		if ctx.Err() != nil {
			break
		}
	}
	close(stopFlush)
	<-flushed
	m.waitLookups(lookupTimeout + time.Second) // names found by now go into the last update
	m.mu.Lock()
	m.state.Running = false
	m.cancel = nil
	m.mu.Unlock()
	m.flush(run, true)
}

// round pings every target once, workers at a time.
func (m *Monitor) round(ctx context.Context, p Pinger, run int) {
	m.mu.Lock()
	targets := m.targets
	timeout := time.Duration(m.state.Config.TimeoutMs) * time.Millisecond
	names := m.state.Config.Names
	ports := m.state.Config.Ports
	m.mu.Unlock()

	dials := make(chan struct{}, maxDials)
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(workers, len(targets)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				m.pingOne(ctx, p, run, i, targets[i], timeout, names, ports, dials)
			}
		}()
	}
	for i := range targets {
		select {
		case jobs <- i:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
	}
	close(jobs)
	wg.Wait()
}

func (m *Monitor) pingOne(ctx context.Context, p Pinger, run, i int, t Target, timeout time.Duration, names bool, ports []int, dials chan struct{}) {
	addr := t.Addr
	if !addr.IsValid() {
		// A name is resolved every round: a device that got a new address
		// (DHCP, a move) is pinged there, not at the old one.
		lctx, cancel := context.WithTimeout(ctx, lookupTimeout)
		a, err := m.LookupHost(lctx, t.Host)
		cancel()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			m.mu.Lock()
			known := m.state.Hosts[i].IP
			m.mu.Unlock()
			if a, err = netip.ParseAddr(known); err != nil { // DNS hiccup: the last address still counts
				m.record(i, netip.Addr{}, Reply{Status: "Name unbekannt"}, nil, false)
				return
			}
		}
		addr = a
	}
	r := p.Ping(addr, timeout)
	states, connect := m.probePorts(ctx, addr, ports, timeout, dials)
	if ctx.Err() != nil {
		return
	}
	noPing := !r.OK && connect > 0
	if noPing { // no ping, but a port answered: the host is there
		r = Reply{OK: true, RTT: connect}
	}
	m.record(i, addr, r, states, noPing)
	if names && r.OK {
		m.lookupName(ctx, run, i, addr)
	}
}

// lookupName finds the DNS name of a host once, beside the pings: a slow
// resolver must not hold up the round.
func (m *Monitor) lookupName(ctx context.Context, run, i int, addr netip.Addr) {
	m.mu.Lock()
	tried := m.named[i]
	m.named[i] = true
	slots, wg := m.lookups, m.lookWG
	m.mu.Unlock()
	if tried {
		return
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return
		}
		defer func() { <-slots }()
		lctx, cancel := context.WithTimeout(ctx, lookupTimeout)
		name := m.LookupName(lctx, addr)
		cancel()
		m.mu.Lock()
		defer m.mu.Unlock()
		if name == "" || ctx.Err() != nil || m.run != run { // a new run owns the hosts now
			return
		}
		m.state.Hosts[i].Name = name
		m.dirty[i] = true
	}()
}

// waitLookups waits for this run's reverse lookups, at most d.
func (m *Monitor) waitLookups(d time.Duration) {
	m.mu.Lock()
	wg := m.lookWG
	m.mu.Unlock()
	if wg == nil {
		return
	}
	idle := make(chan struct{})
	go func() { wg.Wait(); close(idle) }()
	select {
	case <-idle:
	case <-time.After(d):
	}
}

// probePorts tries every port in parallel. connect is the time of the
// first open port (0 = none open).
func (m *Monitor) probePorts(ctx context.Context, addr netip.Addr, ports []int, timeout time.Duration, dials chan struct{}) ([]PortState, time.Duration) {
	if len(ports) == 0 {
		return nil, 0
	}
	states := make([]PortState, len(ports))
	took := make([]time.Duration, len(ports))
	var wg sync.WaitGroup
	for k, port := range ports {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case dials <- struct{}{}:
			case <-ctx.Done():
				states[k] = PortState{Port: port, State: PortSilent}
				return
			}
			defer func() { <-dials }()
			st, d := m.Probe(ctx, netip.AddrPortFrom(addr, uint16(port)), timeout)
			states[k], took[k] = PortState{Port: port, State: st}, d
		}()
	}
	wg.Wait()
	var connect time.Duration
	for k, s := range states {
		if s.State == PortOpen && connect == 0 {
			connect = max(took[k], time.Microsecond)
		}
	}
	return states, connect
}

func (m *Monitor) record(i int, addr netip.Addr, r Reply, ports []PortState, noPing bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h := &m.state.Hosts[i]
	if addr.IsValid() {
		h.IP = addr.String()
		h.Sent++
	}
	if r.OK {
		h.Received++
	}
	m.setAlive(h, r.OK)
	h.TTL, h.Status, h.Ports, h.NoPing = r.TTL, r.Status, ports, noPing
	h.RTTms = 0
	if r.OK {
		h.RTTms = float64(r.RTT.Microseconds()) / 1000
		if h.Received == 1 || h.RTTms < h.MinRTTms {
			h.MinRTTms = h.RTTms
		}
		if h.RTTms > h.MaxRTTms {
			h.MaxRTTms = h.RTTms
		}
		m.rttSum[i] += h.RTTms
		h.AvgRTTms = m.rttSum[i] / float64(h.Received)
	}
	if m.state.Config.IntervalSec > 0 && addr.IsValid() {
		sample := -1.0
		if r.OK {
			sample = h.RTTms
		}
		h.History = append(h.History, sample)
		if len(h.History) > maxHistory {
			h.History = append(h.History[:0], h.History[len(h.History)-maxHistory:]...)
		}
	}
	m.dirty[i] = true
}

// setAlive marks a result; a change against the previous round is reported.
func (m *Monitor) setAlive(h *Host, alive bool) {
	if h.Pinged && h.Alive != alive {
		h.Since = time.Now().UnixMilli()
		if alive {
			m.cameUp++
		} else {
			m.wentDn++
		}
		if len(m.changes) < maxChanges {
			m.changes = append(m.changes, Change{Target: h.Target, IP: h.IP, Name: h.Name, Alive: alive})
		}
	} else if !h.Pinged {
		h.Since = time.Now().UnixMilli()
	}
	h.Pinged, h.Alive = true, alive
}

// flush emits the hosts changed since the last update (always when final).
func (m *Monitor) flush(run int, final bool) {
	m.mu.Lock()
	if len(m.dirty) == 0 && !final {
		m.mu.Unlock()
		return
	}
	up, down := 0, 0
	for _, h := range m.state.Hosts {
		switch {
		case !h.Pinged:
		case h.Alive:
			up++
		default:
			down++
		}
	}
	m.state.Up, m.state.Down = up, down
	u := Update{Run: run, Round: m.state.Round, Running: m.state.Running, RoundDone: final,
		Up: up, Down: down, Hosts: make([]Host, 0, len(m.dirty)), Changes: m.changes, CameUp: m.cameUp, WentDown: m.wentDn}
	for i := range m.state.Hosts {
		if m.dirty[i] {
			u.Hosts = append(u.Hosts, copyHost(m.state.Hosts[i]))
		}
	}
	m.dirty, m.changes, m.cameUp, m.wentDn = map[int]bool{}, nil, 0, 0
	m.mu.Unlock()
	if m.emit != nil {
		m.emit(u)
	}
}

// lookupHost resolves a name, IPv4 first (what switches and most tools use).
func lookupHost(ctx context.Context, host string) (netip.Addr, error) {
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(addrs) == 0 {
		return netip.Addr{}, errors.New("Name unbekannt")
	}
	for _, a := range addrs {
		if a.Unmap().Is4() {
			return a.Unmap(), nil
		}
	}
	return addrs[0], nil
}

func lookupName(ctx context.Context, addr netip.Addr) string {
	names, err := net.DefaultResolver.LookupAddr(ctx, addr.String())
	if err != nil || len(names) == 0 {
		return ""
	}
	return strings.TrimSuffix(names[0], ".")
}
