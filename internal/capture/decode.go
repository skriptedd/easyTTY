package capture

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net/netip"
	"strings"
)

// proto is a set of protocols seen in one packet (for filters and counts).
type proto uint32

const (
	pARP proto = 1 << iota
	pIPv4
	pIPv6
	pTCP
	pUDP
	pICMP
	pDHCP
	pDNS
	pLLDP
	pCDP
	pSTP
	pHSRP
	pVRRP
	pBcast
	pMcast
	pDTP
	pLACP
	pIGMP
	// marks for troubleshooting, set while reading
	pSYN     // connection attempt (SYN without ACK)
	pRST     // TCP reset
	pRetrans // TCP data sent again
	pZeroWin // receive window full
	pICMPErr // unreachable, TTL exceeded, redirect
	pDNSErr  // DNS answer with an error
	pNAK     // DHCP refused
	pFrag    // IP fragment
	pNoise   // chatter that rarely matters (mDNS, SSDP, LLMNR, NetBIOS name/datagram)
	pClear   // protocols that send logins in clear text
	pL2Ctl   // other switch control (VTP, UDLD, loopback keepalive)
)

// Groups behind the troubleshooting words.
const (
	pProblem = pRST | pRetrans | pZeroWin | pICMPErr | pDNSErr | pNAK
	pL2      = pSTP | pLLDP | pCDP | pDTP | pLACP | pL2Ctl
)

// protoWords are the protocol and troubleshooting words the filter understands.
var protoWords = map[string]proto{
	"arp": pARP, "ip": pIPv4 | pIPv6, "ipv4": pIPv4, "ipv6": pIPv6, "tcp": pTCP, "udp": pUDP,
	"icmp": pICMP, "dhcp": pDHCP, "dns": pDNS, "lldp": pLLDP, "cdp": pCDP, "stp": pSTP,
	"hsrp": pHSRP, "vrrp": pVRRP, "broadcast": pBcast, "bcast": pBcast, "multicast": pMcast,
	"mcast": pMcast, "dtp": pDTP, "lacp": pLACP, "igmp": pIGMP,
	"problem": pProblem, "probleme": pProblem, "syn": pSYN, "reset": pRST, "rst": pRST,
	"wiederholung": pRetrans, "retrans": pRetrans, "fenster": pZeroWin, "zerowindow": pZeroWin,
	"icmpfehler": pICMPErr, "dnsfehler": pDNSErr, "nak": pNAK, "fragment": pFrag,
	"rauschen": pNoise | pL2, "l2": pL2, "nachbar": pLLDP | pCDP, "gateway": pHSRP | pVRRP,
	"klartext": pClear,
}

// Ports of the noise and clear-text groups.
var (
	noisePorts = map[uint16]bool{137: true, 138: true, 1900: true, 5353: true, 5355: true}
	clearPorts = map[uint16]bool{20: true, 21: true, 23: true, 69: true, 80: true, 110: true, 143: true, 161: true, 162: true, 389: true, 513: true}
)

// markPorts sets the port based groups of a TCP or UDP packet.
func (d *dec) markPorts() {
	if noisePorts[d.sport] || noisePorts[d.dport] {
		d.protos |= pNoise
	}
	if clearPorts[d.sport] || clearPorts[d.dport] {
		d.protos |= pClear
	}
}

var bcastMAC = [6]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}

// dec is everything one packet tells us. Findings (neighbor, dhcp …) are
// filled only when the packet carries them; the analyzer sums them up.
type dec struct {
	verbose bool
	lines   []string // detail view, only when verbose

	hasMAC         bool
	srcMAC, dstMAC [6]byte
	vlan           int
	srcIP, dstIP   netip.Addr
	sport, dport   uint16
	protos         proto
	name           string
	info           string

	neighbor *Neighbor
	dhcp     *dhcpMsg
	bpdu     *bpdu
	arp      *arpMsg
	gateway  *Gateway
	ra       bool // IPv6 router advertisement

	// Raw signals for the checks (checks.go) and TLS (tls*.go).
	tcpS     *tcpSeg
	icmpM    *icmpMsg
	dnsResp  bool
	dnsRcode byte
	frag     *ipFrag
	pause    bool // Ethernet flow control
	lldpBye  bool // LLDP with TTL 0: the neighbour signs off
	election bool // Windows master browser election
}

// tcpSeg is what the checks and the stream reassembly need of a TCP segment.
type tcpSeg struct {
	flags   byte
	seq     uint32
	ack     uint32
	win     uint16
	payload []byte // aliases the frame data
}

// TCP flag bits.
const (
	tcpFIN = 1 << iota
	tcpSYN
	tcpRST
	tcpPSH
	tcpACK
)

type icmpMsg struct {
	v6         bool
	typ, code  byte
	echoTarget bool // echo request
}

// ipFrag is one IPv4 fragment (or the first part of a fragmented packet).
type ipFrag struct {
	id       uint16
	proto    byte
	off, end int // byte range in the original payload
}

func (d *dec) add(format string, args ...any) {
	if d.verbose {
		d.lines = append(d.lines, fmt.Sprintf(format, args...))
	}
}

func (d *dec) set(name, info string) { d.name, d.info = name, info }

func be16(b []byte) uint16 { return binary.BigEndian.Uint16(b) }
func be32(b []byte) uint32 { return binary.BigEndian.Uint32(b) }

func macStr(m [6]byte) string {
	return fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", m[0], m[1], m[2], m[3], m[4], m[5])
}

func mac6(b []byte) [6]byte {
	var m [6]byte
	copy(m[:], b)
	return m
}

func ip4(b []byte) netip.Addr { return netip.AddrFrom4([4]byte(b[:4])) }

// decode reads one frame. It never panics on short or garbled data: every
// parser checks lengths, and a recover turns a missed check into a note.
func decode(link uint16, b []byte, verbose bool) (d *dec) {
	d = &dec{verbose: verbose}
	defer func() {
		if recover() != nil {
			d.info = "nicht lesbar"
		}
	}()
	switch link {
	case linkEthernet:
		d.ethernet(b)
	case linkRaw, linkIPv4, linkIPv6:
		if len(b) > 0 && b[0]>>4 == 6 {
			d.ipv6(b)
		} else {
			d.ipv4(b)
		}
	default:
		d.set(fmt.Sprintf("Linktyp %d", link), "nicht unterstützt")
	}
	return d
}

func (d *dec) ethernet(b []byte) {
	if len(b) < 14 {
		d.set("Ethernet", "zu kurz")
		return
	}
	d.hasMAC = true
	d.dstMAC, d.srcMAC = mac6(b), mac6(b[6:])
	if d.dstMAC == bcastMAC {
		d.protos |= pBcast
	} else if d.dstMAC[0]&1 == 1 {
		d.protos |= pMcast
	}
	d.add("Ethernet: %s → %s", macStr(d.srcMAC), macStr(d.dstMAC))
	et := be16(b[12:])
	b = b[14:]
	for (et == 0x8100 || et == 0x88a8 || et == 0x9100) && len(b) >= 4 {
		vid := int(be16(b) & 0x0fff)
		if d.vlan == 0 {
			d.vlan = vid
		}
		d.add("VLAN-Tag: VLAN %d, Priorität %d", vid, b[0]>>5)
		et, b = be16(b[2:]), b[4:]
	}
	if et <= 1500 {
		d.llc(b[:min(int(et), len(b))])
		return
	}
	d.ethertype(et, b)
}

func (d *dec) ethertype(et uint16, b []byte) {
	switch et {
	case 0x0800:
		d.ipv4(b)
	case 0x86dd:
		d.ipv6(b)
	case 0x0806:
		d.arpPacket(b)
	case 0x88cc:
		d.lldp(b)
	case 0x8809:
		d.slow(b)
	case 0x8808:
		d.pause = len(b) >= 4 && be16(b) == 1
		d.set("Flow Control", "Pause-Frame: Gegenstelle soll kurz nicht senden")
	case 0x888e:
		d.set("802.1X", "Anmeldung am Port (EAPOL)")
	case 0x9000:
		d.protos |= pL2Ctl
		d.set("Loopback", "Keepalive (Schleifen-Erkennung)")
	case 0x8847, 0x8848:
		d.set("MPLS", "")
	case 0x88f7:
		d.set("PTP", "Zeitsynchronisation")
	case 0x88e5:
		d.set("MACsec", "verschlüsselt (802.1AE)")
	case 0x8863, 0x8864:
		d.set("PPPoE", "")
	case 0x8137:
		d.set("IPX", "")
	case 0x809b, 0x80f3:
		d.set("AppleTalk", "")
	default:
		d.set(fmt.Sprintf("0x%04x", et), "")
	}
}

func (d *dec) slow(b []byte) {
	if len(b) > 0 && b[0] == 1 {
		d.protos |= pLACP
		d.set("LACP", "Port-Channel-Aushandlung")
		return
	}
	d.set("Slow Protocol", "")
}

// llc handles 802.3 frames: spanning tree, CDP, DTP and friends.
func (d *dec) llc(b []byte) {
	if len(b) < 3 {
		d.set("LLC", "")
		return
	}
	if b[0] == 0x42 && b[1] == 0x42 {
		d.stp(b[3:], false)
		return
	}
	if b[0] == 0xaa && b[1] == 0xaa && len(b) >= 8 {
		oui, pid, p := uint32(b[3])<<16|uint32(b[4])<<8|uint32(b[5]), be16(b[6:]), b[8:]
		if oui == 0 {
			d.ethertype(pid, p)
			return
		}
		if oui == 0x00000c {
			switch pid {
			case 0x2000:
				d.cdp(p)
				return
			case 0x010b:
				d.stp(p, true)
				return
			case 0x2004:
				d.protos |= pDTP
				d.set("DTP", "Trunk-Aushandlung: dieser Port kann zum Trunk werden")
				return
			case 0x2003:
				d.protos |= pL2Ctl
				d.set("VTP", "VLAN-Verteilung")
				return
			case 0x0111:
				d.protos |= pL2Ctl
				d.set("UDLD", "Einweg-Link-Erkennung")
				return
			}
		}
		d.set("SNAP", fmt.Sprintf("OUI %06x, Typ 0x%04x", oui, pid))
		return
	}
	d.set("LLC", fmt.Sprintf("DSAP 0x%02x", b[0]))
}

// --- ARP ---

type arpMsg struct {
	op       uint16
	sha, tha [6]byte
	spa, tpa netip.Addr
}

func (d *dec) arpPacket(b []byte) {
	d.protos |= pARP
	if len(b) < 28 || be16(b) != 1 || be16(b[2:]) != 0x0800 || b[4] != 6 || b[5] != 4 {
		d.set("ARP", "")
		return
	}
	a := &arpMsg{op: be16(b[6:]), sha: mac6(b[8:]), spa: ip4(b[14:]), tha: mac6(b[18:]), tpa: ip4(b[24:])}
	d.arp = a
	d.srcIP, d.dstIP = a.spa, a.tpa
	switch {
	case a.spa == a.tpa:
		d.set("ARP", fmt.Sprintf("Gratuitous: %s ist bei %s", a.spa, macStr(a.sha)))
	case a.op == 1 && !a.spa.IsUnspecified():
		d.set("ARP", fmt.Sprintf("Wer hat %s? Sag es %s", a.tpa, a.spa))
	case a.op == 1:
		d.set("ARP", fmt.Sprintf("Probe: ist %s frei?", a.tpa))
	case a.op == 2:
		d.set("ARP", fmt.Sprintf("%s ist bei %s", a.spa, macStr(a.sha)))
	default:
		d.set("ARP", fmt.Sprintf("Operation %d", a.op))
	}
	d.add("ARP: %s", d.info)
}

// --- IP ---

func (d *dec) ipv4(b []byte) {
	d.protos |= pIPv4
	d.name = "IPv4"
	if len(b) < 20 || b[0]>>4 != 4 {
		d.info = "kaputter IPv4-Kopf"
		return
	}
	ihl, total := int(b[0]&0x0f)*4, int(be16(b[2:]))
	if ihl < 20 || ihl > len(b) {
		d.info = "kaputter IPv4-Kopf"
		return
	}
	if total >= ihl && total < len(b) {
		b = b[:total] // Ethernet padding
	}
	d.srcIP, d.dstIP = ip4(b[12:]), ip4(b[16:])
	d.markIPDest()
	d.add("IPv4: %s → %s, TTL %d, Protokoll %d", d.srcIP, d.dstIP, b[8], b[9])
	flags := be16(b[6:])
	if off := int(flags&0x1fff) * 8; off != 0 || flags&0x2000 != 0 {
		d.frag = &ipFrag{id: be16(b[4:]), proto: b[9], off: off, end: off + len(b) - ihl}
		d.protos |= pFrag
		if off != 0 {
			d.info = fmt.Sprintf("Fragment ab Byte %d", off)
			d.add("IPv4-Fragment: ID %d, Bytes %d–%d", d.frag.id, off, d.frag.end)
			return
		}
	}
	d.transport(b[9], b[ihl:])
}

func (d *dec) markIPDest() {
	if d.dstIP.IsMulticast() {
		d.protos |= pMcast
	} else if d.dstIP == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		d.protos |= pBcast
	}
}

func (d *dec) ipv6(b []byte) {
	d.protos |= pIPv6
	d.name = "IPv6"
	if len(b) < 40 || b[0]>>4 != 6 {
		d.info = "kaputter IPv6-Kopf"
		return
	}
	next, plen := b[6], int(be16(b[4:]))
	d.srcIP, d.dstIP = netip.AddrFrom16([16]byte(b[8:24])), netip.AddrFrom16([16]byte(b[24:40]))
	d.markIPDest()
	d.add("IPv6: %s → %s, Hop-Limit %d", d.srcIP, d.dstIP, b[7])
	b = b[40:]
	if plen <= len(b) {
		b = b[:plen]
	}
ext:
	for hops := 0; hops < 8; hops++ {
		switch next {
		case 0, 43, 60: // hop-by-hop, routing, destination options
			if len(b) < 8 || len(b) < (int(b[1])+1)*8 {
				return
			}
			next, b = b[0], b[(int(b[1])+1)*8:]
			continue
		case 44: // fragment
			if len(b) < 8 {
				return
			}
			d.protos |= pFrag
			if be16(b[2:])&0xfff8 != 0 {
				d.info = "Fragment"
				return
			}
			next, b = b[0], b[8:]
			continue
		}
		break ext
	}
	d.transport(next, b)
}

var ipProtoNames = map[uint8]string{2: "IGMP", 47: "GRE", 50: "ESP", 51: "AH", 88: "EIGRP", 89: "OSPF", 103: "PIM", 112: "VRRP", 132: "SCTP"}

func (d *dec) transport(p uint8, b []byte) {
	switch p {
	case 6:
		d.tcp(b)
	case 17:
		d.udp(b)
	case 1:
		d.icmp(b)
	case 58:
		d.icmp6(b)
	case 112:
		d.vrrp(b)
	case 2:
		d.igmp(b)
	default:
		if n, ok := ipProtoNames[p]; ok {
			d.name = n
		} else {
			d.info = fmt.Sprintf("Protokoll %d", p)
		}
	}
}

var icmpTypes = map[uint8]string{0: "Echo-Antwort", 3: "Ziel unerreichbar", 5: "Umleitung", 8: "Echo-Anfrage", 11: "TTL abgelaufen"}

func (d *dec) icmp(b []byte) {
	d.protos |= pICMP
	d.name = "ICMP"
	if len(b) < 4 {
		return
	}
	t, ok := icmpTypes[b[0]]
	if !ok {
		t = fmt.Sprintf("Typ %d", b[0])
	}
	if b[0] == 3 || b[0] == 11 || b[0] == 5 {
		t += fmt.Sprintf(" (Code %d)", b[1])
	}
	d.icmpM = &icmpMsg{typ: b[0], code: b[1], echoTarget: b[0] == 8}
	if b[0] == 3 || b[0] == 5 || b[0] == 11 {
		d.protos |= pICMPErr
	}
	d.info = t
	d.add("ICMP: %s", t)
}

var icmp6Types = map[uint8]string{1: "Ziel unerreichbar", 3: "Hop-Limit abgelaufen", 128: "Echo-Anfrage", 129: "Echo-Antwort",
	130: "MLD-Abfrage", 131: "MLD-Meldung", 133: "Router-Anfrage", 134: "Router-Ankündigung", 135: "Nachbar-Anfrage",
	136: "Nachbar-Ankündigung", 137: "Umleitung", 143: "MLDv2-Meldung"}

func (d *dec) icmp6(b []byte) {
	d.protos |= pICMP
	d.name = "ICMPv6"
	if len(b) < 4 {
		return
	}
	t, ok := icmp6Types[b[0]]
	if !ok {
		t = fmt.Sprintf("Typ %d", b[0])
	}
	if b[0] == 135 && len(b) >= 24 {
		t += " für " + netip.AddrFrom16([16]byte(b[8:24])).String()
	}
	d.ra = b[0] == 134
	d.icmpM = &icmpMsg{v6: true, typ: b[0], code: b[1], echoTarget: b[0] == 128}
	if b[0] == 1 || b[0] == 3 || b[0] == 137 {
		d.protos |= pICMPErr
	}
	d.info = t
	d.add("ICMPv6: %s", t)
}

func (d *dec) igmp(b []byte) {
	d.protos |= pIGMP
	d.name = "IGMP"
	if len(b) < 1 {
		return
	}
	switch b[0] {
	case 0x11:
		d.info = "Abfrage (Querier)"
	case 0x12, 0x16, 0x22:
		d.info = "Mitgliedschaft"
	case 0x17:
		d.info = "Verlassen"
	}
}

var portNames = map[uint16]string{20: "FTP", 21: "FTP", 22: "SSH", 23: "Telnet", 25: "SMTP", 49: "TACACS+", 53: "DNS",
	67: "DHCP", 68: "DHCP", 69: "TFTP", 80: "HTTP", 88: "Kerberos", 110: "POP3", 123: "NTP", 137: "NetBIOS",
	138: "NetBIOS", 139: "NetBIOS", 143: "IMAP", 161: "SNMP", 162: "SNMP-Trap", 179: "BGP", 389: "LDAP",
	443: "HTTPS", 445: "SMB", 500: "IKE", 514: "Syslog", 520: "RIP", 546: "DHCPv6", 547: "DHCPv6", 636: "LDAPS",
	853: "DNS-TLS", 1812: "RADIUS", 1813: "RADIUS", 1900: "SSDP", 1985: "HSRP", 2029: "HSRP", 3222: "GLBP",
	3389: "RDP", 4789: "VXLAN", 5060: "SIP", 5353: "mDNS", 5355: "LLMNR", 8080: "HTTP", 8443: "HTTPS"}

// service names the lower known port of a connection.
func service(a, b uint16) string {
	na, oka := portNames[a]
	nb, okb := portNames[b]
	switch {
	case okb && (!oka || b < a):
		return nb
	case oka:
		return na
	}
	return ""
}

var tcpFlagNames = []string{"FIN", "SYN", "RST", "PSH", "ACK", "URG"}

func (d *dec) tcp(b []byte) {
	d.protos |= pTCP
	d.name = "TCP"
	if len(b) < 20 {
		return
	}
	d.sport, d.dport = be16(b), be16(b[2:])
	var flags []string
	for i, n := range tcpFlagNames {
		if b[13]&(1<<i) != 0 {
			flags = append(flags, n)
		}
	}
	if s := service(d.sport, d.dport); s != "" {
		d.name = s
	}
	seg := &tcpSeg{flags: b[13], seq: be32(b[4:]), ack: be32(b[8:]), win: be16(b[14:])}
	switch {
	case seg.flags&tcpRST != 0:
		d.protos |= pRST
	case seg.flags&(tcpSYN|tcpACK) == tcpSYN:
		d.protos |= pSYN
	case seg.win == 0 && seg.flags&(tcpSYN|tcpFIN) == 0 && seg.flags&tcpACK != 0:
		d.protos |= pZeroWin
	}
	d.markPorts()
	if hl := int(b[12]>>4) * 4; hl >= 20 && hl <= len(b) {
		seg.payload = b[hl:]
	}
	d.tcpS = seg
	d.info = fmt.Sprintf("%d → %d [%s]", d.sport, d.dport, strings.Join(flags, ", "))
	if n := len(seg.payload); n > 0 {
		d.info += fmt.Sprintf(" %d Bytes", n)
	}
	d.add("TCP: Port %d → %d, Flags %s, Fenster %d", d.sport, d.dport, strings.Join(flags, " "), be16(b[14:]))
}

func (d *dec) udp(b []byte) {
	d.protos |= pUDP
	d.name = "UDP"
	if len(b) < 8 {
		return
	}
	d.sport, d.dport = be16(b), be16(b[2:])
	p := b[8:]
	if n := int(be16(b[4:])); n >= 8 && n-8 < len(p) {
		p = p[:n-8]
	}
	d.markPorts()
	d.add("UDP: Port %d → %d", d.sport, d.dport)
	d.info = fmt.Sprintf("%d → %d", d.sport, d.dport)
	if s := service(d.sport, d.dport); s != "" {
		d.name = s
	}
	has := func(port uint16) bool { return d.sport == port || d.dport == port }
	switch {
	case has(67) || has(68):
		d.dhcpPacket(p)
	case has(53) || has(5353) || has(5355):
		d.dns(p)
	case has(1985) || has(2029):
		d.hsrp(p)
	case d.sport == 138 && d.dport == 138:
		d.browser(p)
	}
}

var browseSlot = []byte("\\MAILSLOT\\BROWSE\x00")

var browserOps = map[byte]string{1: "Rechner meldet sich", 2: "Liste angefragt", 8: "Wahl zum Master-Browser",
	9: "Liste angefragt", 11: "Master-Browser meldet sich", 12: "Domäne meldet sich", 15: "Master-Browser meldet sich"}

// browser reads the Windows browser mailslot inside a NetBIOS datagram.
func (d *dec) browser(b []byte) {
	i := bytes.Index(b, browseSlot)
	if i < 0 || i+len(browseSlot) >= len(b) {
		return
	}
	op := b[i+len(browseSlot)]
	d.election = op == 8
	if t, ok := browserOps[op]; ok {
		d.info = "Browser: " + t
		d.add("NetBIOS-Browser: %s", t)
	}
}

// --- DNS ---

func (d *dec) dns(b []byte) {
	d.protos |= pDNS
	if len(b) < 12 {
		return
	}
	kind := "Anfrage"
	if b[2]&0x80 != 0 {
		kind = "Antwort"
		d.dnsResp, d.dnsRcode = true, b[3]&0x0f
		if d.dnsRcode != 0 {
			d.protos |= pDNSErr
		}
		if rc := b[3] & 0x0f; rc == 3 {
			kind = "Antwort: gibt es nicht"
		} else if rc != 0 {
			kind = fmt.Sprintf("Antwort: Fehler %d", rc)
		}
	}
	name := ""
	if be16(b[4:]) > 0 {
		name = dnsName(b[12:])
	}
	d.info = strings.TrimSpace(kind + " " + name)
	d.add("DNS: %s", d.info)
}

func dnsName(b []byte) string {
	var parts []string
	for i := 0; i < len(b) && len(parts) < 64; {
		n := int(b[i])
		if n == 0 || n&0xc0 != 0 || i+1+n > len(b) {
			break
		}
		parts = append(parts, string(b[i+1:i+1+n]))
		i += 1 + n
	}
	return strings.Join(parts, ".")
}
