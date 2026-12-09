package capture

import (
	"cmp"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"time"
)

// Thresholds for warnings and list sizes.
const (
	bcastStormPerSec = 500 // broadcasts in one second that look like a storm or loop
	topTalkers       = 10
	topProtocols     = 16
	maxMACsPerIP     = 8
)

// Count is a name with packets (and bytes where it matters).
type Count struct {
	Name    string `json:"name"`
	Packets int    `json:"packets"`
	Bytes   int64  `json:"bytes,omitempty"`
}

// DHCPServer is a server that answered on the port.
type DHCPServer struct {
	Server   string `json:"server"`
	MAC      string `json:"mac"`
	Offers   int    `json:"offers"`
	Acks     int    `json:"acks"`
	Naks     int    `json:"naks"`
	Router   string `json:"router,omitempty"`
	Mask     string `json:"mask,omitempty"`
	DNS      string `json:"dns,omitempty"`
	Domain   string `json:"domain,omitempty"`
	TFTP     string `json:"tftp,omitempty"`
	LeaseSec uint32 `json:"leaseSec,omitempty"`
	Clients  int    `json:"clients"`
}

// Bridge is one spanning-tree speaker and the root it believes in.
type Bridge struct {
	VLAN       int    `json:"vlan,omitempty"`
	Version    string `json:"version"`
	Root       string `json:"root"`
	RootPrio   int    `json:"rootPrio"`
	Bridge     string `json:"bridge"`
	BridgePrio int    `json:"bridgePrio"`
	Cost       uint32 `json:"cost"`
	Seen       int    `json:"seen"`
}

// Conflict is an IPv4 address claimed by more than one MAC address.
type Conflict struct {
	IP   string   `json:"ip"`
	MACs []string `json:"macs"`
}

// Load is how much broadcast or multicast went by.
type Load struct {
	Packets int     `json:"packets"`
	PerSec  float64 `json:"perSec"`
	Peak    int     `json:"peak"` // most in one second
}

// Report is the port check: what this capture says about the link.
type Report struct {
	File            string       `json:"file"`
	Format          string       `json:"format"`
	Packets         int          `json:"packets"`
	Bytes           int64        `json:"bytes"`
	Listed          int          `json:"listed"` // packets kept for the list (MaxRows)
	Start           int64        `json:"start"`  // unix ms
	Seconds         float64      `json:"seconds"`
	Neighbors       []Neighbor   `json:"neighbors"`
	DHCP            []DHCPServer `json:"dhcp"`
	STP             []Bridge     `json:"stp"`
	TopologyChanges int          `json:"topologyChanges"`
	Gateways        []Gateway    `json:"gateways"`
	Routers6        []string     `json:"routers6"`
	Conflicts       []Conflict   `json:"conflicts"`
	VLANs           []Count      `json:"vlans"`
	Protocols       []Count      `json:"protocols"`
	Talkers         []Count      `json:"talkers"`
	Broadcast       Load         `json:"broadcast"`
	Multicast       Load         `json:"multicast"`
	DTP             int          `json:"dtp"`
	Warnings        []string     `json:"warnings"`
}

type analyzer struct {
	r           Report
	first, last time.Time
	neighbors   map[string]*Neighbor
	dhcp        map[netip.Addr]*DHCPServer
	dhcpClients map[netip.Addr]map[[6]byte]bool
	bridges     map[string]*Bridge
	gateways    map[string]*Gateway
	routers6    map[string]bool
	arp         map[netip.Addr]map[[6]byte]bool
	vlans       map[int]int
	protos      map[string]int
	talkers     map[string]*Count
	bcastSec    map[int64]int
	mcastSec    map[int64]int
	unknownLink int
}

func newAnalyzer() *analyzer {
	return &analyzer{
		neighbors: map[string]*Neighbor{}, dhcp: map[netip.Addr]*DHCPServer{}, dhcpClients: map[netip.Addr]map[[6]byte]bool{},
		bridges: map[string]*Bridge{}, gateways: map[string]*Gateway{}, routers6: map[string]bool{},
		arp: map[netip.Addr]map[[6]byte]bool{}, vlans: map[int]int{}, protos: map[string]int{},
		talkers: map[string]*Count{}, bcastSec: map[int64]int{}, mcastSec: map[int64]int{},
	}
}

func (a *analyzer) add(f frame, d *dec) {
	r := &a.r
	r.Packets++
	r.Bytes += int64(f.origLen)
	if !f.time.IsZero() && (a.first.IsZero() || f.time.Before(a.first)) {
		a.first = f.time
	}
	if f.time.After(a.last) {
		a.last = f.time
	}
	switch f.link {
	case linkEthernet, linkRaw, linkIPv4, linkIPv6:
	default:
		a.unknownLink++
	}
	a.protos[d.name]++
	a.vlans[d.vlan]++
	sec := f.time.Unix()
	if d.protos&pBcast != 0 {
		r.Broadcast.Packets++
		a.bcastSec[sec]++
	}
	if d.protos&pMcast != 0 {
		r.Multicast.Packets++
		a.mcastSec[sec]++
	}
	if d.protos&pDTP != 0 {
		r.DTP++
	}
	if src := talker(d); src != "" {
		t := a.talkers[src]
		if t == nil {
			t = &Count{Name: src}
			a.talkers[src] = t
		}
		t.Packets++
		t.Bytes += int64(f.origLen)
	}
	a.neighbor(d)
	a.dhcpMsg(d)
	a.stp(d)
	a.gateway(d)
	a.arpMsg(d)
	if d.ra {
		a.routers6[d.srcIP.String()] = true
	}
}

func talker(d *dec) string {
	if d.srcIP.IsValid() && !d.srcIP.IsUnspecified() {
		return d.srcIP.String()
	}
	if d.hasMAC {
		return macStr(d.srcMAC)
	}
	return ""
}

func (a *analyzer) neighbor(d *dec) {
	n := d.neighbor
	if n == nil {
		return
	}
	key := n.Proto + "|" + n.MAC + "|" + n.Device + "|" + n.Port
	if old := a.neighbors[key]; old != nil {
		old.Seen++
		return
	}
	n.Seen = 1
	a.neighbors[key] = n
}

func (a *analyzer) dhcpMsg(d *dec) {
	m := d.dhcp
	if m == nil || (m.typ != 2 && m.typ != 5 && m.typ != 6) || !m.server.IsValid() {
		return
	}
	s := a.dhcp[m.server]
	if s == nil {
		s = &DHCPServer{Server: m.server.String(), MAC: macStr(d.srcMAC)}
		a.dhcp[m.server] = s
		a.dhcpClients[m.server] = map[[6]byte]bool{}
	}
	switch m.typ {
	case 2:
		s.Offers++
	case 5:
		s.Acks++
	case 6:
		s.Naks++
		return
	}
	a.dhcpClients[m.server][m.client] = true
	if len(m.routers) > 0 {
		s.Router = joinAddrs(m.routers)
	}
	if m.mask.IsValid() {
		s.Mask = m.mask.String()
	}
	if len(m.dns) > 0 {
		s.DNS = joinAddrs(m.dns)
	}
	s.Domain = cmp.Or(m.domain, s.Domain)
	s.TFTP = cmp.Or(m.tftp, s.TFTP)
	s.LeaseSec = cmp.Or(m.lease, s.LeaseSec)
}

func joinAddrs(l []netip.Addr) string {
	s := make([]string, len(l))
	for i, a := range l {
		s[i] = a.String()
	}
	return strings.Join(s, ", ")
}

func (a *analyzer) stp(d *dec) {
	s := d.bpdu
	if s == nil {
		return
	}
	if s.tcn || s.tc {
		a.r.TopologyChanges++
	}
	if s.root == "" {
		return
	}
	vlan := cmp.Or(s.vlan, d.vlan)
	key := fmt.Sprintf("%d|%s|%s", vlan, s.bridge, s.version)
	b := a.bridges[key]
	if b == nil {
		b = &Bridge{VLAN: vlan, Version: s.version, Bridge: s.bridge, BridgePrio: s.brPrio}
		a.bridges[key] = b
	}
	b.Root, b.RootPrio, b.Cost = s.root, s.rootPrio, s.cost
	b.Seen++
}

func (a *analyzer) gateway(d *dec) {
	g := d.gateway
	if g == nil {
		return
	}
	key := fmt.Sprintf("%s|%d|%s", g.Proto, g.Group, g.Source)
	if old := a.gateways[key]; old != nil {
		old.Seen++
		old.State, old.Priority, old.VirtualIP = g.State, g.Priority, g.VirtualIP
		return
	}
	g.Seen = 1
	a.gateways[key] = g
}

func (a *analyzer) arpMsg(d *dec) {
	m := d.arp
	if m == nil || m.spa.IsUnspecified() || (m.op != 1 && m.op != 2) {
		return
	}
	set := a.arp[m.spa]
	if set == nil {
		set = map[[6]byte]bool{}
		a.arp[m.spa] = set
	}
	if len(set) < maxMACsPerIP {
		set[m.sha] = true
	}
}

func load(packets int, perSec map[int64]int, secs float64) Load {
	l := Load{Packets: packets}
	for _, n := range perSec {
		l.Peak = max(l.Peak, n)
	}
	if secs >= 1 {
		l.PerSec = float64(packets) / secs
	} else {
		l.PerSec = float64(l.Peak)
	}
	return l
}

func byCount(x, y Count) int {
	return cmp.Or(cmp.Compare(y.Packets, x.Packets), strings.Compare(x.Name, y.Name))
}

func sortedCounts(m map[string]int, limit int) []Count {
	out := make([]Count, 0, len(m))
	for k, v := range m {
		out = append(out, Count{Name: k, Packets: v})
	}
	slices.SortFunc(out, byCount)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func values[K comparable, V any](m map[K]*V) []V {
	out := make([]V, 0, len(m))
	for _, v := range m {
		out = append(out, *v)
	}
	return out
}

func (a *analyzer) finish() Report {
	r := a.r
	if !a.first.IsZero() {
		r.Start = a.first.UnixMilli()
		r.Seconds = a.last.Sub(a.first).Seconds()
	}
	r.Broadcast = load(r.Broadcast.Packets, a.bcastSec, r.Seconds)
	r.Multicast = load(r.Multicast.Packets, a.mcastSec, r.Seconds)

	r.Neighbors = values(a.neighbors)
	slices.SortFunc(r.Neighbors, func(x, y Neighbor) int {
		return cmp.Or(strings.Compare(x.Device, y.Device), strings.Compare(x.Proto, y.Proto), strings.Compare(x.Port, y.Port))
	})
	r.DHCP = make([]DHCPServer, 0, len(a.dhcp))
	for ip, s := range a.dhcp {
		s.Clients = len(a.dhcpClients[ip])
		r.DHCP = append(r.DHCP, *s)
	}
	slices.SortFunc(r.DHCP, func(x, y DHCPServer) int {
		return cmp.Or(cmp.Compare(y.Offers+y.Acks, x.Offers+x.Acks), strings.Compare(x.Server, y.Server))
	})
	r.STP = values(a.bridges)
	slices.SortFunc(r.STP, func(x, y Bridge) int {
		return cmp.Or(cmp.Compare(x.VLAN, y.VLAN), strings.Compare(x.Bridge, y.Bridge), strings.Compare(x.Version, y.Version))
	})
	r.Gateways = values(a.gateways)
	slices.SortFunc(r.Gateways, func(x, y Gateway) int {
		return cmp.Or(strings.Compare(x.Proto, y.Proto), cmp.Compare(x.Group, y.Group), strings.Compare(x.Source, y.Source))
	})
	r.Routers6 = append([]string{}, slices.Sorted(maps.Keys(a.routers6))...) // [] not null in JSON
	r.Conflicts = a.conflicts()

	vl := map[string]int{}
	for v, n := range a.vlans {
		name := "ohne Tag"
		if v > 0 {
			name = fmt.Sprintf("VLAN %d", v)
		}
		vl[name] = n
	}
	r.VLANs = sortedCounts(vl, 0)
	r.Protocols = sortedCounts(a.protos, topProtocols)
	r.Talkers = values(a.talkers)
	slices.SortFunc(r.Talkers, func(x, y Count) int {
		return cmp.Or(cmp.Compare(y.Bytes, x.Bytes), strings.Compare(x.Name, y.Name))
	})
	if len(r.Talkers) > topTalkers {
		r.Talkers = r.Talkers[:topTalkers]
	}
	r.Warnings = append(slices.Clone(r.Warnings), a.warnings(&r)...)
	if r.Warnings == nil {
		r.Warnings = []string{}
	}
	return r
}

func (a *analyzer) conflicts() []Conflict {
	out := []Conflict{}
	for ip, macs := range a.arp {
		if len(macs) < 2 {
			continue
		}
		c := Conflict{IP: ip.String()}
		for m := range macs {
			c.MACs = append(c.MACs, macStr(m))
		}
		slices.Sort(c.MACs)
		out = append(out, c)
	}
	slices.SortFunc(out, func(x, y Conflict) int { return strings.Compare(x.IP, y.IP) })
	return out
}

func (a *analyzer) warnings(r *Report) []string {
	var w []string
	var answering []string
	for _, s := range r.DHCP {
		if s.Offers+s.Acks > 0 {
			answering = append(answering, s.Server)
		}
	}
	if len(answering) > 1 {
		w = append(w, fmt.Sprintf("%d DHCP-Server antworten (%s). Ist einer davon fremd?", len(answering), strings.Join(answering, ", ")))
	}
	for _, c := range r.Conflicts {
		w = append(w, fmt.Sprintf("%s wird von %d MAC-Adressen beansprucht (%s): doppelte IP?", c.IP, len(c.MACs), strings.Join(c.MACs, ", ")))
	}
	roots := map[int]map[string]bool{}
	for _, b := range r.STP {
		if roots[b.VLAN] == nil {
			roots[b.VLAN] = map[string]bool{}
		}
		roots[b.VLAN][b.Root] = true
	}
	for _, vlan := range slices.Sorted(maps.Keys(roots)) {
		if len(roots[vlan]) > 1 {
			w = append(w, fmt.Sprintf("Verschiedene Root-Bridges%s: der Spanning Tree ist sich nicht einig.", vlanSuffix(vlan)))
		}
	}
	if r.TopologyChanges > 0 {
		w = append(w, fmt.Sprintf("%d Topologie-Änderungen im Spanning Tree: flattert ein Port?", r.TopologyChanges))
	}
	if r.DTP > 0 {
		w = append(w, "Der Port spricht DTP und kann sich selbst zum Trunk machen. An Endgeräte-Ports besser fest auf Access stellen.")
	}
	if r.Broadcast.Peak >= bcastStormPerSec {
		w = append(w, fmt.Sprintf("Bis zu %d Broadcasts pro Sekunde: Broadcast-Sturm oder Schleife?", r.Broadcast.Peak))
	}
	if a.unknownLink > 0 {
		w = append(w, fmt.Sprintf("%d Pakete mit einem Linktyp, den easyTTY nicht entschlüsselt.", a.unknownLink))
	}
	return w
}

func vlanSuffix(v int) string {
	if v == 0 {
		return ""
	}
	return fmt.Sprintf(" in VLAN %d", v)
}
