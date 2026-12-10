package capture

import (
	"cmp"
	"fmt"
	"hash/maphash"
	"maps"
	"net/netip"
	"slices"
	"strings"
)

// Thresholds of the checks. They are set so a quiet office LAN stays quiet
// and the classic problem captures (ARP storm, loop, scan …) speak up.
const (
	arpStormAvg      = 10   // ARP per second on average …
	arpStormMinSecs  = 5    // … over at least this long
	arpStormPeak     = 50   // or this many in one second
	arpStormMin      = 100  // and at least this many in total
	arpRepeatAsks    = 3    // asking this often for one address without an answer
	arpRepeatTargets = 10   // … for this many addresses is worth a word
	arpScanTargets   = 100  // one sender asking for this many addresses
	gratFlood        = 20   // gratuitous ARPs from one MAC
	bcastStormPeak   = 300  // broadcasts in one second
	bcastHighAvg     = 20   // broadcasts per second on average …
	bcastHighMinSecs = 10   // … over at least this long
	loopDupes        = 20   // the same broadcast frame this often in one second
	scanPorts        = 100  // ports of one host probed by one source
	scanHosts        = 100  // hosts probed by one source
	synUnanswered    = 10   // connection attempts nobody answered
	retransMin       = 20   // TCP retransmissions …
	retransShare     = 0.01 // … and this share of the data segments
	zeroWindowMin    = 10
	icmpUnreachMin   = 20
	ttlExceededMin   = 10
	dnsFailMin       = 5
	dnsNXMin         = 20
	fragMin          = 100
	pauseMin         = 10
	dhcpNoOfferMin   = 3
	electionsMin     = 20 // master browser elections

	maxTracked = 1 << 16 // entries per map: bounded memory on hostile files
	maxPerKey  = 1 << 12 // set entries per key
)

// Warning is one finding of the port check. Filter shows its packets.
type Warning struct {
	Text   string `json:"text"`
	Filter string `json:"filter,omitempty"`
}

type macCount map[[6]byte]int

func (m macCount) inc(k [6]byte) {
	if _, ok := m[k]; ok || len(m) < maxTracked {
		m[k]++
	}
}

func (m macCount) top() ([6]byte, int) {
	var best [6]byte
	n := 0
	for k, v := range m {
		if v > n || (v == n && strings.Compare(macStr(k), macStr(best)) < 0) {
			best, n = k, v
		}
	}
	return best, n
}

type arpAsker struct {
	asks    int
	targets map[netip.Addr]int
}

type flowKey struct {
	src, dst     netip.Addr
	sport, dport uint16
}

type flowState struct {
	next    uint32 // highest seq+len seen
	started bool
}

type fragKey struct {
	src, dst netip.Addr
	id       uint16
	proto    byte
}

type scanKey struct{ src, dst netip.Addr }

// checker collects the raw signals of all packets and turns them into
// warnings at the end. Every map is capped (maxTracked).
type checker struct {
	arpSec      map[int64]int
	arpTotal    int
	askers      map[[6]byte]*arpAsker
	arpSenders  map[netip.Addr]bool // addresses that spoke ARP themselves
	grat        macCount
	bcastFrom   macCount
	dupSec      int64
	dupSeed     maphash.Seed
	dups        map[uint64]int
	dupMax      int
	dupMAC      [6]byte
	uplinkFast  int
	lldpBye     map[string]bool
	pause       macCount
	discovers   int
	answered    bool // any DHCP offer or ACK
	naks        map[netip.Addr]int
	unreach     map[netip.Addr]int
	ttlExceeded map[netip.Addr]int
	redirects   map[netip.Addr]int
	dnsFail     map[netip.Addr]int
	dnsNX       int
	frags       int
	fragRanges  map[fragKey][][2]int
	overlaps    int
	overlapSrc  netip.Addr
	flows       map[flowKey]*flowState
	dataSegs    int
	retrans     int
	zeroWin     map[netip.Addr]int
	syns        map[flowKey]bool // SYN without SYN-ACK yet
	ports       map[scanKey]map[uint16]bool
	hosts       map[netip.Addr]map[netip.Addr]bool
	activeHSRP  map[string]map[string]bool // group → sources claiming Active
	elections   map[netip.Addr]int
}

func newChecker() *checker {
	return &checker{
		arpSec: map[int64]int{}, askers: map[[6]byte]*arpAsker{}, arpSenders: map[netip.Addr]bool{},
		grat: macCount{}, bcastFrom: macCount{}, dupSeed: maphash.MakeSeed(), dups: map[uint64]int{},
		lldpBye: map[string]bool{}, pause: macCount{}, naks: map[netip.Addr]int{},
		unreach: map[netip.Addr]int{}, ttlExceeded: map[netip.Addr]int{}, redirects: map[netip.Addr]int{},
		dnsFail: map[netip.Addr]int{}, fragRanges: map[fragKey][][2]int{}, flows: map[flowKey]*flowState{},
		zeroWin: map[netip.Addr]int{}, syns: map[flowKey]bool{}, ports: map[scanKey]map[uint16]bool{},
		hosts: map[netip.Addr]map[netip.Addr]bool{}, activeHSRP: map[string]map[string]bool{}, elections: map[netip.Addr]int{},
	}
}

func incAddr(m map[netip.Addr]int, k netip.Addr) {
	if _, ok := m[k]; ok || len(m) < maxTracked {
		m[k]++
	}
}

func (c *checker) add(f frame, d *dec) {
	sec := f.time.Unix()
	if d.protos&pBcast != 0 && d.hasMAC {
		c.bcastFrom.inc(d.srcMAC)
	}
	if d.protos&(pBcast|pMcast) != 0 && d.hasMAC {
		c.loop(sec, f.data, d.srcMAC)
	}
	if d.dstMAC == [6]byte{0x01, 0x00, 0x0c, 0xcd, 0xcd, 0xcd} {
		c.uplinkFast++
	}
	if d.lldpBye && d.neighbor != nil && len(c.lldpBye) < maxTracked {
		c.lldpBye[cmp.Or(d.neighbor.Device, d.neighbor.MAC)] = true
	}
	if d.pause {
		c.pause.inc(d.srcMAC)
	}
	if d.election {
		incAddr(c.elections, d.srcIP)
	}
	if d.arp != nil {
		c.arpMsg(sec, d)
	}
	if d.dhcp != nil {
		c.dhcpMsg(d.dhcp)
	}
	if d.icmpM != nil {
		c.icmpMsg(d)
	}
	if d.dnsResp {
		c.dnsMsg(d)
	}
	if d.frag != nil {
		c.fragment(d)
	}
	if d.tcpS != nil {
		c.tcpSeg(d)
	}
	if g := d.gateway; g != nil && g.State == "Active" {
		c.active(g)
	}
}

func (c *checker) active(g *Gateway) {
	k := fmt.Sprintf("%s Gruppe %d", g.Proto, g.Group)
	if c.activeHSRP[k] == nil && len(c.activeHSRP) < maxTracked {
		c.activeHSRP[k] = map[string]bool{}
	}
	if s := c.activeHSRP[k]; s != nil && len(s) < maxPerKey {
		s[g.Source] = true
	}
}

// loop counts identical broadcast/multicast frames within one second: a
// frame that keeps coming back is the fingerprint of a switching loop.
func (c *checker) loop(sec int64, data []byte, src [6]byte) {
	if sec != c.dupSec {
		c.dupSec = sec
		clear(c.dups)
	}
	h := maphash.Bytes(c.dupSeed, data)
	if _, ok := c.dups[h]; !ok && len(c.dups) >= maxTracked {
		return
	}
	c.dups[h]++
	if n := c.dups[h]; n > c.dupMax {
		c.dupMax, c.dupMAC = n, src
	}
}

func (c *checker) arpMsg(sec int64, d *dec) {
	m := d.arp
	c.arpTotal++
	c.arpSec[sec]++
	if !m.spa.IsUnspecified() && len(c.arpSenders) < maxTracked {
		c.arpSenders[m.spa] = true
	}
	if m.spa == m.tpa {
		c.grat.inc(m.sha)
		return
	}
	if m.op != 1 {
		return
	}
	a := c.askers[m.sha]
	if a == nil {
		if len(c.askers) >= maxTracked {
			return
		}
		a = &arpAsker{targets: map[netip.Addr]int{}}
		c.askers[m.sha] = a
	}
	a.asks++
	if _, ok := a.targets[m.tpa]; ok || len(a.targets) < maxPerKey {
		a.targets[m.tpa]++
	}
}

func (c *checker) dhcpMsg(m *dhcpMsg) {
	switch m.typ {
	case 1:
		c.discovers++
	case 2, 5:
		c.answered = true
	case 6:
		incAddr(c.naks, m.server)
	}
}

func (c *checker) icmpMsg(d *dec) {
	m := d.icmpM
	switch {
	case !m.v6 && m.typ == 3, m.v6 && m.typ == 1:
		incAddr(c.unreach, d.srcIP)
	case !m.v6 && m.typ == 11, m.v6 && m.typ == 3:
		incAddr(c.ttlExceeded, d.srcIP)
	case !m.v6 && m.typ == 5, m.v6 && m.typ == 137:
		incAddr(c.redirects, d.srcIP)
	case m.echoTarget:
		c.probe(d.srcIP, d.dstIP)
	}
}

func (c *checker) dnsMsg(d *dec) {
	switch d.dnsRcode {
	case 2, 5: // server failure, refused
		incAddr(c.dnsFail, d.srcIP)
	case 3:
		c.dnsNX++
	}
}

func (c *checker) fragment(d *dec) {
	c.frags++
	k := fragKey{d.srcIP, d.dstIP, d.frag.id, d.frag.proto}
	ranges, ok := c.fragRanges[k]
	if !ok && len(c.fragRanges) >= maxTracked {
		return
	}
	r := [2]int{d.frag.off, d.frag.end}
	for _, o := range ranges {
		if r[0] < o[1] && o[0] < r[1] && r != o { // overlapping, not a plain duplicate
			c.overlaps++
			c.overlapSrc = d.srcIP
			break
		}
	}
	if len(ranges) < 64 {
		c.fragRanges[k] = append(ranges, r)
	}
}

func (c *checker) probe(src, dst netip.Addr) {
	s := c.hosts[src]
	if s == nil {
		if len(c.hosts) >= maxTracked {
			return
		}
		s = map[netip.Addr]bool{}
		c.hosts[src] = s
	}
	if len(s) < maxPerKey {
		s[dst] = true
	}
}

func (c *checker) syn(d *dec, k flowKey) {
	if len(c.syns) < maxTracked {
		c.syns[k] = true
	}
	c.probe(d.srcIP, d.dstIP)
	sk := scanKey{d.srcIP, d.dstIP}
	p := c.ports[sk]
	if p == nil {
		if len(c.ports) >= maxTracked {
			return
		}
		p = map[uint16]bool{}
		c.ports[sk] = p
	}
	if len(p) < maxPerKey {
		p[d.dport] = true
	}
}

func (c *checker) tcpSeg(d *dec) {
	t := d.tcpS
	k := flowKey{d.srcIP, d.dstIP, d.sport, d.dport}
	switch t.flags & (tcpSYN | tcpACK | tcpRST) {
	case tcpSYN:
		c.syn(d, k)
	case tcpSYN | tcpACK:
		delete(c.syns, flowKey{d.dstIP, d.srcIP, d.dport, d.sport})
	case tcpRST, tcpRST | tcpACK: // a refusal is an answer too
		delete(c.syns, flowKey{d.dstIP, d.srcIP, d.dport, d.sport})
	}
	if t.win == 0 && t.flags&(tcpRST|tcpSYN|tcpFIN) == 0 && t.flags&tcpACK != 0 {
		incAddr(c.zeroWin, d.srcIP)
	}
	if n := len(t.payload); n > 0 && t.flags&(tcpSYN|tcpRST) == 0 && c.data(k, t.seq, n) {
		d.protos |= pRetrans
	}
}

// data spots retransmissions: a data segment that ends at or before what the
// flow already sent is sent again. One-byte segments are keep-alives.
func (c *checker) data(k flowKey, seq uint32, n int) (retrans bool) {
	c.dataSegs++
	fs := c.flows[k]
	if fs == nil {
		if len(c.flows) >= maxTracked {
			return false
		}
		fs = &flowState{}
		c.flows[k] = fs
	}
	end := seq + uint32(n)
	if fs.started && int32(end-fs.next) <= 0 {
		if n > 1 {
			c.retrans++
		}
		return n > 1
	}
	fs.next, fs.started = end, true
	return false
}

// --- findings ---

func (c *checker) warnings(r *Report) []Warning {
	var w []Warning
	w = append(w, c.arpWarnings(r)...)
	w = append(w, c.l2Warnings(r)...)
	w = append(w, c.dhcpWarnings(r)...)
	w = append(w, c.ipWarnings()...)
	w = append(w, c.tcpWarnings()...)
	return w
}

func peak(m map[int64]int) int {
	n := 0
	for _, v := range m {
		n = max(n, v)
	}
	return n
}

func (c *checker) arpStorm(r *Report) bool {
	if c.arpTotal < arpStormMin {
		return false
	}
	return peak(c.arpSec) >= arpStormPeak || (r.Seconds >= arpStormMinSecs && float64(c.arpTotal)/r.Seconds >= arpStormAvg)
}

func (c *checker) arpWarnings(r *Report) []Warning {
	var w []Warning
	if c.arpStorm(r) {
		text := fmt.Sprintf("ARP-Sturm: %s ARP-Pakete in %s (Ø %.0f/s, Spitze %d/s).", num(c.arpTotal), secsText(r.Seconds),
			float64(c.arpTotal)/max(r.Seconds, 1), peak(c.arpSec))
		filter := "arp"
		if mac, n := c.topAsker(); n*2 >= c.arpTotal {
			text += fmt.Sprintf(" %d %% davon fragt %s.", n*100/c.arpTotal, macStr(mac))
			filter = "arp mac " + macStr(mac)
		}
		w = append(w, Warning{text, filter})
	}
	for _, mac := range c.askerOrder() {
		if x, ok := c.askerWarning(mac); ok {
			w = append(w, x)
		}
	}
	if mac, n := c.grat.top(); n >= gratFlood {
		w = append(w, Warning{fmt.Sprintf("%s schickt %d Gratuitous ARP: ARP-Spoofing (Mann in der Mitte) oder ein Gerät mit Adress-Problem?", macStr(mac), n), "arp mac " + macStr(mac)})
	}
	return w
}

// askerWarning speaks up when one MAC asks for many addresses, or keeps
// asking for the same ones that never answer.
func (c *checker) askerWarning(mac [6]byte) (Warning, bool) {
	a := c.askers[mac]
	repeat := 0
	for ip, n := range a.targets {
		if n >= arpRepeatAsks && !c.arpSenders[ip] {
			repeat++
		}
	}
	filter := "arp mac " + macStr(mac)
	switch {
	case len(a.targets) >= arpScanTargets:
		return Warning{fmt.Sprintf("%s fragt per ARP nach %s verschiedenen Adressen, nach %s davon immer wieder ohne Antwort: Scan, oder ein Router sucht Geräte, die es nicht (mehr) gibt.",
			macStr(mac), num(len(a.targets)), num(repeat)), filter}, true
	case repeat >= arpRepeatTargets:
		return Warning{fmt.Sprintf("%s fragt per ARP immer wieder nach %d Adressen, die nie antworten: Geräte aus, falsches Netz oder falsche Maske?",
			macStr(mac), repeat), filter}, true
	}
	return Warning{}, false
}

func (c *checker) topAsker() ([6]byte, int) {
	m := macCount{}
	for k, a := range c.askers {
		m[k] = a.asks
	}
	return m.top()
}

// askerOrder lists the three busiest ARP askers, busiest first.
func (c *checker) askerOrder() [][6]byte {
	keys := make([][6]byte, 0, len(c.askers))
	for k := range c.askers {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(x, y [6]byte) int {
		return cmp.Or(cmp.Compare(c.askers[y].asks, c.askers[x].asks), strings.Compare(macStr(x), macStr(y)))
	})
	return keys[:min(3, len(keys))]
}

func (c *checker) l2Warnings(r *Report) []Warning {
	var w []Warning
	if c.dupMax >= loopDupes {
		w = append(w, Warning{fmt.Sprintf("Dasselbe Broadcast-Paket kam bis zu %d-mal in einer Sekunde (zuerst von %s): Schleife im Netz?", c.dupMax, macStr(c.dupMAC)), "mac " + macStr(c.dupMAC)})
	}
	bmac, bn := c.bcastFrom.top()
	from := ""
	if bn > 0 {
		from = fmt.Sprintf(", am meisten von %s (%s)", macStr(bmac), num(bn))
	}
	switch {
	case r.Broadcast.Peak >= bcastStormPeak:
		w = append(w, Warning{fmt.Sprintf("Bis zu %s Broadcasts pro Sekunde%s: Broadcast-Sturm oder Schleife?", num(r.Broadcast.Peak), from), "broadcast"})
	case r.Seconds >= bcastHighMinSecs && r.Broadcast.PerSec >= bcastHighAvg && !c.arpStorm(r):
		w = append(w, Warning{fmt.Sprintf("Viele Broadcasts: Ø %.0f pro Sekunde%s.", r.Broadcast.PerSec, from), "broadcast"})
	}
	if c.uplinkFast > 0 {
		w = append(w, Warning{fmt.Sprintf("Ein Switch hat per UplinkFast auf seinen Ersatz-Uplink umgeschaltet (%d Meldungen): sein Root-Port ist ausgefallen.", c.uplinkFast), "mac 01:00:0c:cd:cd:cd"})
	}
	for _, n := range slices.Sorted(maps.Keys(c.lldpBye)) {
		w = append(w, Warning{fmt.Sprintf("%s meldet sich per LLDP ab (TTL 0): LLDP am Port abgeschaltet oder der Port geht gerade runter.", n), "lldp"})
	}
	if mac, n := c.pause.top(); n >= pauseMin {
		w = append(w, Warning{fmt.Sprintf("%d Pause-Frames (Flow Control), meist von %s: ein Gerät kommt nicht hinterher.", n, macStr(mac)), "mac " + macStr(mac)})
	}
	for _, k := range slices.Sorted(maps.Keys(c.activeHSRP)) {
		if src := c.activeHSRP[k]; len(src) > 1 {
			w = append(w, Warning{fmt.Sprintf("%s: %d Router halten sich gleichzeitig für aktiv (%s). Sehen sie sich nicht?", k, len(src), strings.Join(slices.Sorted(maps.Keys(src)), ", ")), "hsrp"})
		}
	}
	if ip, n := topAddr(c.elections); sum(c.elections) >= electionsMin {
		w = append(w, Warning{fmt.Sprintf("%d Wahlen zum Master-Browser (Windows-Netzwerkumgebung), meist von %s (%d). Typisch: ein Rechner mit gesperrtem UDP 138 erzwingt immer neue Wahlen, das bremst das Netz.", sum(c.elections), ip, n), "src " + ip.String() + " port 138"})
	}
	if len(r.Routers6) > 1 {
		w = append(w, Warning{fmt.Sprintf("%d IPv6-Router kündigen sich an (%s). Ist einer davon fremd?", len(r.Routers6), strings.Join(r.Routers6, ", ")), "icmp"})
	}
	return w
}

func (c *checker) dhcpWarnings(r *Report) []Warning {
	var w []Warning
	if c.discovers >= dhcpNoOfferMin && !c.answered {
		w = append(w, Warning{fmt.Sprintf("%d DHCP-Anfragen, aber kein Angebot: kein DHCP-Server erreichbar (VLAN, ip helper-address)?", c.discovers), "dhcp"})
	}
	for _, ip := range sortedAddrs(c.naks) {
		w = append(w, Warning{fmt.Sprintf("DHCP-Server %s lehnt %d-mal ab (NAK): Client im falschen Netz oder Adresse schon vergeben?", ip, c.naks[ip]), "dhcp " + ip.String()})
	}
	return w
}

func (c *checker) ipWarnings() []Warning {
	var w []Warning
	if ip, n := topAddr(c.unreach); sum(c.unreach) >= icmpUnreachMin {
		w = append(w, Warning{fmt.Sprintf("%s× „Ziel unerreichbar“, meist von %s (%s): Route, Firewall oder Dienst fehlt.", num(sum(c.unreach)), ip, num(n)), "icmp " + ip.String()})
	}
	if ip, n := topAddr(c.ttlExceeded); sum(c.ttlExceeded) >= ttlExceededMin {
		w = append(w, Warning{fmt.Sprintf("%s× „TTL abgelaufen“, meist von %s (%s): Routing-Schleife?", num(sum(c.ttlExceeded)), ip, num(n)), "icmp " + ip.String()})
	}
	for _, ip := range sortedAddrs(c.redirects) {
		w = append(w, Warning{fmt.Sprintf("%s schickt %d ICMP-Umleitungen: Geräte nutzen ein ungünstiges Gateway.", ip, c.redirects[ip]), "icmp " + ip.String()})
	}
	if ip, n := topAddr(c.dnsFail); n >= dnsFailMin {
		w = append(w, Warning{fmt.Sprintf("DNS-Server %s antwortet %d-mal mit Fehler (Serverfehler oder abgelehnt).", ip, n), "dns " + ip.String()})
	}
	if c.dnsNX >= dnsNXMin {
		w = append(w, Warning{fmt.Sprintf("%d DNS-Antworten „gibt es nicht“: Tippfehler, falscher Suffix oder Schadsoftware, die Namen rät?", c.dnsNX), "dns"})
	}
	if c.overlaps > 0 {
		w = append(w, Warning{fmt.Sprintf("%d überlappende IP-Fragmente von %s: Angriff (Teardrop) oder kaputter Stack.", c.overlaps, c.overlapSrc), c.overlapSrc.String()})
	} else if c.frags >= fragMin {
		w = append(w, Warning{fmt.Sprintf("%s IP-Fragmente: irgendwo ist die MTU kleiner als die Pakete.", num(c.frags)), "Fragment"})
	}
	return w
}

func (c *checker) tcpWarnings() []Warning {
	var w []Warning
	scanners := map[netip.Addr]bool{}
	for k, ports := range c.ports {
		if len(ports) >= scanPorts {
			scanners[k.src] = true
			w = append(w, Warning{fmt.Sprintf("%s probiert %s Ports von %s durch: Portscan.", k.src, num(len(ports)), k.dst), fmt.Sprintf("src %s dst %s", k.src, k.dst)})
		}
	}
	for src, dst := range c.hosts {
		if len(dst) >= scanHosts {
			scanners[src] = true
			w = append(w, Warning{fmt.Sprintf("%s spricht %s verschiedene Geräte an (Ping oder Verbindungsversuch): Netz-Scan.", src, num(len(dst))), "src " + src.String()})
		}
	}
	slices.SortFunc(w, func(x, y Warning) int { return strings.Compare(x.Text, y.Text) })
	unanswered := 0 // a scanner's probes are told already
	for k := range c.syns {
		if !scanners[k.src] {
			unanswered++
		}
	}
	if unanswered >= synUnanswered {
		w = append(w, Warning{fmt.Sprintf("%s Verbindungsversuche (SYN) ohne Antwort: Ziel aus, Firewall verwirft oder falsche Route.", num(unanswered)), "tcp"})
	}
	if c.retrans >= retransMin && float64(c.retrans) >= retransShare*float64(c.dataSegs) {
		w = append(w, Warning{fmt.Sprintf("%s TCP-Wiederholungen (%.1f %% der Datenpakete): Paketverlust, Duplex-Fehler oder Überlast.", num(c.retrans), 100*float64(c.retrans)/float64(c.dataSegs)), "tcp"})
	}
	if ip, n := topAddr(c.zeroWin); n >= zeroWindowMin {
		w = append(w, Warning{fmt.Sprintf("%s meldet %d-mal ein volles Empfangsfenster: das Gerät kommt mit dem Lesen nicht hinterher.", ip, n), "tcp " + ip.String()})
	}
	return w
}

// --- small helpers ---

func sum(m map[netip.Addr]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

func topAddr(m map[netip.Addr]int) (netip.Addr, int) {
	var best netip.Addr
	n := 0
	for k, v := range m {
		if v > n || (v == n && k.Less(best)) {
			best, n = k, v
		}
	}
	return best, n
}

func sortedAddrs(m map[netip.Addr]int) []netip.Addr {
	out := make([]netip.Addr, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.SortFunc(out, func(x, y netip.Addr) int { return x.Compare(y) })
	return out
}

// num writes a count with German thousands dots.
func num(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0 && s[i-1] != '-'; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return s
}

func secsText(s float64) string {
	if s < 120 {
		return fmt.Sprintf("%.0f s", s)
	}
	return fmt.Sprintf("%.0f min", s/60)
}
