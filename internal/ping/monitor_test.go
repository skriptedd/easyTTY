package ping

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"
)

// fakePinger answers for the addresses in up; the set can change between rounds.
type fakePinger struct {
	mu     sync.Mutex
	up     map[string]bool
	calls  int
	closed bool
}

func (f *fakePinger) Ping(a netip.Addr, _ time.Duration) Reply {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.up[a.String()] {
		return Reply{OK: true, RTT: 1500 * time.Microsecond, TTL: 255}
	}
	return Reply{Status: statusTimeout}
}
func (f *fakePinger) Close() error { f.mu.Lock(); f.closed = true; f.mu.Unlock(); return nil }
func (f *fakePinger) set(ip string, on bool) {
	f.mu.Lock()
	f.up[ip] = on
	f.mu.Unlock()
}

type updates struct {
	mu   sync.Mutex
	list []Update
}

func (u *updates) add(x Update) { u.mu.Lock(); u.list = append(u.list, x); u.mu.Unlock() }
func (u *updates) all() []Update {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]Update(nil), u.list...)
}

func testMonitor(f *fakePinger, u *updates) *Monitor {
	m := New(u.add)
	m.NewPinger = func() (Pinger, error) { return f, nil }
	m.LookupHost = func(_ context.Context, host string) (netip.Addr, error) {
		if host == "core-sw1" {
			return netip.MustParseAddr("10.0.0.9"), nil
		}
		return netip.Addr{}, errors.New("nx")
	}
	m.LookupName = func(_ context.Context, a netip.Addr) string { return "host-" + a.String() }
	return m
}

func waitStopped(t *testing.T, m *Monitor) State {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if st := m.State(); !st.Running {
			return st
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("run did not finish")
	return State{}
}

func TestOneRound(t *testing.T) {
	f := &fakePinger{up: map[string]bool{"10.0.0.1": true, "10.0.0.9": true}}
	u := &updates{}
	m := testMonitor(f, u)
	st, err := m.Start(Config{Spec: "10.0.0.1-3 core-sw1 gibtsnicht", Names: true})
	if err != nil {
		t.Fatal(err)
	}
	if !st.Running || len(st.Hosts) != 5 || st.Hosts[3].Target != "core-sw1" || st.Hosts[3].IP != "" {
		t.Fatalf("initial state wrong: %+v", st)
	}
	waitStopped(t, m)
	m.Stop() // returns once the final update is out
	st = m.State()
	if st.Up != 2 || st.Down != 3 || st.Round != 1 {
		t.Fatalf("want 2 up, 3 down after one round: %+v", st)
	}
	h := st.Hosts
	if !h[0].Alive || h[0].RTTms != 1.5 || h[0].TTL != 255 || h[0].Name != "host-10.0.0.1" {
		t.Errorf("alive host wrong: %+v", h[0])
	}
	if h[1].Alive || h[1].Status != statusTimeout || h[1].Name != "" {
		t.Errorf("silent host wrong: %+v", h[1])
	}
	if !h[3].Alive || h[3].IP != "10.0.0.9" {
		t.Errorf("name should resolve and answer: %+v", h[3])
	}
	if h[4].Status != "Name unbekannt" || h[4].Sent != 0 {
		t.Errorf("unknown name: %+v", h[4])
	}
	all := u.all()
	last := all[len(all)-1]
	if last.Running || !last.RoundDone || last.Up != 2 {
		t.Fatalf("last update should close the run: %+v", last)
	}
	seen := map[int]bool{}
	for _, x := range all {
		for _, hh := range x.Hosts {
			seen[hh.Index] = true
		}
	}
	if len(seen) != 5 {
		t.Fatalf("every host must be reported once at least, got %v", seen)
	}
	f.mu.Lock()
	closed := f.closed
	f.mu.Unlock()
	if !closed {
		t.Fatal("pinger not closed")
	}
}

func TestRepeatReportsChanges(t *testing.T) {
	f := &fakePinger{up: map[string]bool{"10.0.0.1": true}}
	u := &updates{}
	m := testMonitor(f, u)
	cfg, _ := Config{Spec: "10.0.0.1 10.0.0.2", IntervalSec: 2}.Normalize()
	if _, err := m.Start(cfg); err != nil {
		t.Fatal(err)
	}
	// Wait for round 1, flip both hosts, wait for round 2.
	waitRound := func(n int) {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			for _, x := range u.all() {
				if x.RoundDone && x.Round == n {
					return
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("round %d not finished", n)
	}
	waitRound(1)
	f.set("10.0.0.1", false)
	f.set("10.0.0.2", true)
	waitRound(2)
	m.Stop()
	st := m.State()
	if st.Running {
		t.Fatal("Stop must end the run")
	}
	var changes []Change
	for _, x := range u.all() {
		changes = append(changes, x.Changes...)
	}
	if len(changes) != 2 {
		t.Fatalf("want 2 changes (one down, one up), got %+v", changes)
	}
	h := st.Hosts
	if h[0].Sent != 2 || h[0].Received != 1 || h[1].Received != 1 || h[0].Since == 0 {
		t.Fatalf("counters wrong: %+v", h)
	}
}

func TestStopIsQuickAndRestartReplaces(t *testing.T) {
	f := &fakePinger{up: map[string]bool{}}
	m := testMonitor(f, &updates{})
	if _, err := m.Start(Config{Spec: "10.0.0.0/24", IntervalSec: 60}); err != nil {
		t.Fatal(err)
	}
	st, err := m.Start(Config{Spec: "10.0.1.1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Hosts) != 1 {
		t.Fatalf("a new start replaces the pool: %d hosts", len(st.Hosts))
	}
	start := time.Now()
	m.Stop()
	if time.Since(start) > time.Second {
		t.Fatal("Stop took too long")
	}
	m.Stop() // idempotent
}

func TestConfigLimits(t *testing.T) {
	m := testMonitor(&fakePinger{}, &updates{})
	for _, c := range []Config{
		{Spec: "10.0.0.1", TimeoutMs: 50},
		{Spec: "10.0.0.1", TimeoutMs: 9000},
		{Spec: "10.0.0.1", IntervalSec: -1},
		{Spec: "10.0.0.1", IntervalSec: 4000},
		{Spec: ""},
		{Spec: "10.0.0.0/8"},
	} {
		if _, err := m.Start(c); err == nil {
			t.Errorf("Start(%+v) should fail", c)
		}
	}
	if c, _ := (Config{Spec: " x "}).Normalize(); c.TimeoutMs != defaultTimeoutMs || c.Spec != "x" {
		t.Fatalf("defaults not filled: %+v", c)
	}
	if c, err := (Config{Spec: "10.0.0.1", IntervalSec: 1}).Normalize(); err != nil || c.IntervalSec != 1 {
		t.Fatalf("1s interval should be allowed: %+v, err=%v", c, err)
	}
}

func TestContinuousStatsAndHistory(t *testing.T) {
	var mu sync.Mutex
	rtts := []time.Duration{2 * time.Millisecond, 6 * time.Millisecond, 0, 4 * time.Millisecond}
	call := 0
	p := &seqPinger{fn: func(_ netip.Addr) Reply {
		mu.Lock()
		defer mu.Unlock()
		d := rtts[min(call, len(rtts)-1)]
		call++
		if d == 0 {
			return Reply{Status: statusTimeout}
		}
		return Reply{OK: true, RTT: d, TTL: 64}
	}}
	u := &updates{}
	m := New(u.add)
	m.NewPinger = func() (Pinger, error) { return p, nil }
	if _, err := m.Start(Config{Spec: "10.0.0.1", IntervalSec: 1}); err != nil {
		t.Fatal(err)
	}
	// Trigger additional recordings directly to test ring-buffer cap without waiting 45s.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st := m.State(); len(st.Hosts) == 1 && st.Hosts[0].Sent >= 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	m.Stop()
	// Reset and drive record() deterministically for stats & history ring buffer.
	addr := netip.MustParseAddr("10.0.0.1")
	m.mu.Lock()
	m.state.Config.IntervalSec = 1
	m.state.Hosts = []Host{{Index: 0, Target: "10.0.0.1", IP: "10.0.0.1"}}
	m.rttSum = []float64{0}
	m.dirty = map[int]bool{}
	m.mu.Unlock()
	m.record(0, addr, Reply{OK: true, RTT: 2 * time.Millisecond, TTL: 64}, nil, false)
	m.record(0, addr, Reply{OK: true, RTT: 6 * time.Millisecond, TTL: 64}, nil, false)
	m.record(0, addr, Reply{Status: statusTimeout}, nil, false)
	m.record(0, addr, Reply{OK: true, RTT: 4 * time.Millisecond, TTL: 64}, nil, false)
	h := m.State().Hosts[0]
	if h.MinRTTms != 2 || h.MaxRTTms != 6 || h.AvgRTTms != 4 {
		t.Fatalf("want min=2 avg=4 max=6, got min=%v avg=%v max=%v", h.MinRTTms, h.AvgRTTms, h.MaxRTTms)
	}
	wantHist := []float64{2, 6, -1, 4}
	if len(h.History) != len(wantHist) {
		t.Fatalf("history len: got %v, want %v", h.History, wantHist)
	}
	for i, w := range wantHist {
		if h.History[i] != w {
			t.Fatalf("history[%d]: got %v, want %v", i, h.History[i], w)
		}
	}
	for range maxHistory + 10 {
		m.record(0, addr, Reply{OK: true, RTT: 3 * time.Millisecond, TTL: 64}, nil, false)
	}
	if got := len(m.State().Hosts[0].History); got != maxHistory {
		t.Fatalf("history should cap at %d, got %d", maxHistory, got)
	}
}

type seqPinger struct{ fn func(netip.Addr) Reply }

func (s *seqPinger) Ping(a netip.Addr, _ time.Duration) Reply { return s.fn(a) }
func (s *seqPinger) Close() error                             { return nil }

func TestConcurrentStartsLeaveOneRun(t *testing.T) {
	f := &fakePinger{up: map[string]bool{}}
	m := testMonitor(f, &updates{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = m.Start(Config{Spec: "10.0.0.0/28", IntervalSec: 60}) }()
	}
	wg.Wait()
	if st := m.State(); !st.Running || st.Run != 8 {
		t.Fatalf("the last start should be the one running: %+v", st)
	}
	m.Stop()
	if m.State().Running {
		t.Fatal("still running after Stop")
	}
}

func TestPortsAndHostsThatIgnorePing(t *testing.T) {
	f := &fakePinger{up: map[string]bool{"10.0.0.1": true}}
	u := &updates{}
	m := testMonitor(f, u)
	open := map[string]string{"10.0.0.1:22": PortOpen, "10.0.0.1:23": PortClosed, "10.0.0.2:443": PortOpen}
	m.Probe = func(_ context.Context, ap netip.AddrPort, _ time.Duration) (string, time.Duration) {
		if s, ok := open[ap.String()]; ok {
			return s, 3 * time.Millisecond
		}
		return PortSilent, 0
	}
	if _, err := m.Start(Config{Spec: "10.0.0.1-3", Ports: []int{22, 23, 443, 22}}); err != nil {
		t.Fatal(err)
	}
	waitStopped(t, m)
	m.Stop()
	h := m.State().Hosts
	if got := h[0].Ports; len(got) != 3 || got[0] != (PortState{22, PortOpen}) || got[1].State != PortClosed || got[2].State != PortSilent {
		t.Fatalf("ports of 10.0.0.1 wrong (duplicates dropped, order kept): %+v", got)
	}
	if h[0].NoPing {
		t.Error("a host that pings is no NoPing host")
	}
	if !h[1].Alive || !h[1].NoPing || h[1].RTTms != 3 || h[1].Status != "" {
		t.Fatalf("open port without ping should count as alive: %+v", h[1])
	}
	if h[2].Alive || h[2].NoPing {
		t.Fatalf("nothing answered: %+v", h[2])
	}
	if st := m.State(); st.Up != 2 || st.Down != 1 {
		t.Fatalf("counts: %+v", st)
	}
	for _, x := range u.all() {
		if len(x.Changes) != 0 {
			t.Fatalf("one round has no changes: %+v", x.Changes)
		}
	}
}

func TestPortLimits(t *testing.T) {
	for _, ports := range [][]int{{0}, {65536}, {1, 2, 3, 4, 5, 6, 7, 8, 9}} {
		if _, err := (Config{Spec: "10.0.0.1", Ports: ports}).Normalize(); err == nil {
			t.Errorf("ports %v should be refused", ports)
		}
	}
}

func TestProbeTCPReal(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	ap := netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), uint16(port))
	if st, _ := probeTCP(context.Background(), ap, time.Second); st != PortOpen {
		t.Fatalf("listening port: %s", st)
	}
	ln.Close()
	if st, _ := probeTCP(context.Background(), ap, time.Second); st != PortClosed {
		t.Fatalf("closed port on a live host should be %q, got %q", PortClosed, st)
	}
}
