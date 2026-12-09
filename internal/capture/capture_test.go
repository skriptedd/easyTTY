package capture

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// --- frame builders (synthetic, documentation addresses only) ---

var (
	macA   = []byte{0x02, 0, 0, 0, 0, 0x0a}
	macB   = []byte{0x02, 0, 0, 0, 0, 0x0b}
	macC   = []byte{0x02, 0, 0, 0, 0, 0x0c}
	bcast  = []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	lldpMC = []byte{0x01, 0x80, 0xc2, 0, 0, 0x0e}
	cdpMC  = []byte{0x01, 0, 0x0c, 0xcc, 0xcc, 0xcc}
	stpMC  = []byte{0x01, 0x80, 0xc2, 0, 0, 0}
)

func cat(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
func u16(v int) []byte           { return binary.BigEndian.AppendUint16(nil, uint16(v)) }
func u32(v int) []byte           { return binary.BigEndian.AppendUint32(nil, uint32(v)) }
func ipb(a, b, c, d byte) []byte { return []byte{a, b, c, d} }

func eth(dst, src []byte, etype int, payload []byte) []byte {
	return cat(dst, src, u16(etype), payload)
}

func tagged(dst, src []byte, vlan, etype int, payload []byte) []byte {
	return cat(dst, src, u16(0x8100), u16(vlan), u16(etype), payload)
}

func ipv4(src, dst []byte, proto byte, payload []byte) []byte {
	h := cat([]byte{0x45, 0}, u16(20+len(payload)), []byte{0, 0, 0, 0, 64, proto, 0, 0}, src, dst)
	return cat(h, payload)
}

func udp(sport, dport int, payload []byte) []byte {
	return cat(u16(sport), u16(dport), u16(8+len(payload)), u16(0), payload)
}

func tcpSyn(sport, dport int) []byte {
	return cat(u16(sport), u16(dport), u32(1), u32(0), []byte{0x50, 0x02}, u16(64240), u16(0), u16(0))
}

func arp(op int, sha, spa, tha, tpa []byte) []byte {
	return cat(u16(1), u16(0x0800), []byte{6, 4}, u16(op), sha, spa, tha, tpa)
}

func tlv(t, l int) []byte { return u16(t<<9 | l) }

// medVoice is an LLDP-MED network policy for voice in VLAN vlan.
func medVoice(vlan int) []byte {
	p := uint32(vlan) << 9 // U, T, X = 0; priority and DSCP 0
	return []byte{0x00, 0x12, 0xbb, 2, 1, byte(p >> 16), byte(p >> 8), byte(p)}
}

func lldpFrame() []byte {
	name, port := []byte("sw-access-01"), []byte("Gi1/0/7")
	body := cat(
		tlv(1, 7), []byte{4}, macB,
		tlv(2, 1+len(port)), []byte{5}, port,
		tlv(3, 2), u16(120),
		tlv(4, 8), []byte("Drucker "),
		tlv(5, len(name)), name,
		tlv(7, 4), u16(0x14), u16(0x04),
		tlv(8, 12), []byte{5, 1}, ipb(192, 0, 2, 2), []byte{2}, u32(1), []byte{0},
		tlv(127, 6), []byte{0x00, 0x80, 0xc2, 1}, u16(20),
		tlv(127, 8), medVoice(40),
		tlv(0, 0),
	)
	return eth(lldpMC, macB, 0x88cc, body)
}

func cdpTLV(t int, v []byte) []byte { return cat(u16(t), u16(4+len(v)), v) }

func cdpFrame() []byte {
	addr := cat(u32(1), []byte{1, 1, 0xcc}, u16(4), ipb(192, 0, 2, 3))
	body := cat([]byte{2, 180, 0, 0},
		cdpTLV(1, []byte("core-sw")),
		cdpTLV(2, addr),
		cdpTLV(3, []byte("TenGigabitEthernet1/1/1")),
		cdpTLV(4, u32(0x28)),
		cdpTLV(5, []byte("Software 17.9\nmore")),
		cdpTLV(6, []byte("C9300")),
		cdpTLV(0x0a, u16(30)),
		cdpTLV(0x0e, cat([]byte{1}, u16(31))),
	)
	llc := cat([]byte{0xaa, 0xaa, 3, 0, 0, 0x0c}, u16(0x2000), body)
	return cat(cdpMC, macC, u16(len(llc)), llc)
}

func stpFrame(rootMAC []byte, tc bool) []byte {
	flags := byte(0)
	if tc {
		flags = 1
	}
	bpdu := cat(u16(0), []byte{2, 2, flags}, u16(32769), rootMAC, u32(4), u16(32769), macB, u16(0x8007),
		u16(0), u16(20*256), u16(2*256), u16(15*256), []byte{0})
	llc := cat([]byte{0x42, 0x42, 3}, bpdu)
	return cat(stpMC, macB, u16(len(llc)), llc)
}

func dhcp(typ byte, server []byte, client []byte) []byte {
	b := make([]byte, 240)
	b[0] = 2
	copy(b[16:], ipb(192, 0, 2, 100))
	copy(b[28:], client)
	copy(b[236:], u32(0x63825363))
	opts := cat([]byte{53, 1, typ}, []byte{54, 4}, server, []byte{1, 4, 255, 255, 255, 0},
		[]byte{3, 4}, ipb(192, 0, 2, 1), []byte{6, 4}, ipb(192, 0, 2, 53), []byte{51, 4}, u32(86400),
		[]byte{15, 8}, []byte("lab.test"), []byte{255})
	return cat(b, opts)
}

func dhcpFrame(server []byte, smac []byte) []byte {
	return eth(bcast, smac, 0x0800, ipv4(server, ipb(255, 255, 255, 255), 17, udp(67, 68, dhcp(2, server, macA))))
}

func hsrpFrame() []byte {
	h := cat([]byte{0, 0, 16, 3, 10, 110, 5, 0}, []byte("secret\x00\x00"), ipb(192, 0, 2, 254))
	return eth([]byte{0x01, 0, 0x5e, 0, 0, 2}, macB, 0x0800, ipv4(ipb(192, 0, 2, 252), ipb(224, 0, 0, 2), 17, udp(1985, 1985, h)))
}

func dtpFrame() []byte {
	llc := cat([]byte{0xaa, 0xaa, 3, 0, 0, 0x0c}, u16(0x2004), make([]byte, 20))
	return cat([]byte{0x01, 0, 0x0c, 0xcc, 0xcc, 0xcc}, macB, u16(len(llc)), llc)
}

// sample is a capture with one of everything the port check looks at.
func sample() [][]byte {
	return [][]byte{
		lldpFrame(),
		cdpFrame(),
		stpFrame(macB, false),
		stpFrame(macB, true),
		dhcpFrame(ipb(192, 0, 2, 1), macB),
		dhcpFrame(ipb(198, 51, 100, 9), macC), // a second, unexpected server
		eth(bcast, macA, 0x0806, arp(1, macA, ipb(192, 0, 2, 50), make([]byte, 6), ipb(192, 0, 2, 1))),
		eth(macA, macC, 0x0806, arp(2, macC, ipb(192, 0, 2, 50), macA, ipb(192, 0, 2, 1))),
		tagged(macB, macA, 20, 0x0800, ipv4(ipb(192, 0, 2, 50), ipb(192, 0, 2, 10), 6, tcpSyn(50123, 22))),
		hsrpFrame(),
		dtpFrame(),
	}
}

// writePcap writes frames as a classic little-endian pcap, one per second.
func writePcap(t testing.TB, frames [][]byte) string {
	t.Helper()
	var b bytes.Buffer
	le := binary.LittleEndian
	h := make([]byte, 24)
	le.PutUint32(h, 0xa1b2c3d4)
	le.PutUint16(h[4:], 2)
	le.PutUint16(h[6:], 4)
	le.PutUint32(h[16:], 65535)
	le.PutUint32(h[20:], 1)
	b.Write(h)
	for i, f := range frames {
		r := make([]byte, 16)
		le.PutUint32(r, uint32(1_700_000_000+i))
		le.PutUint32(r[4:], 250_000)
		le.PutUint32(r[8:], uint32(len(f)))
		le.PutUint32(r[12:], uint32(len(f)))
		b.Write(r)
		b.Write(f)
	}
	p := filepath.Join(t.TempDir(), "port.pcap")
	if err := os.WriteFile(p, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// writePcapng writes frames as big-endian pcapng with nanosecond stamps.
func writePcapng(t testing.TB, frames [][]byte) string {
	t.Helper()
	be := binary.BigEndian
	block := func(typ uint32, body []byte) []byte {
		for len(body)%4 != 0 {
			body = append(body, 0)
		}
		n := uint32(12 + len(body))
		out := be.AppendUint32(nil, typ)
		out = be.AppendUint32(out, n)
		out = append(out, body...)
		return be.AppendUint32(out, n)
	}
	var b bytes.Buffer
	shb := cat(u32(0x1A2B3C4D), u16(1), u16(0), []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff})
	b.Write(block(0x0A0D0D0A, shb))
	idb := cat(u16(1), u16(0), u32(0), u16(9), u16(1), []byte{9, 0, 0, 0}, u32(0))
	b.Write(block(1, idb))
	for i, f := range frames {
		ns := uint64(1_700_000_000+i) * 1e9
		epb := cat(u32(0), u32(int(ns>>32)), u32(int(ns&0xffffffff)), u32(len(f)), u32(len(f)), f)
		b.Write(block(6, epb))
	}
	p := filepath.Join(t.TempDir(), "port.pcapng")
	if err := os.WriteFile(p, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func open(t *testing.T, path string) *Capture {
	t.Helper()
	c, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return c
}

func TestPortCheckReport(t *testing.T) {
	c := open(t, writePcap(t, sample()))
	r := c.Report
	if r.Format != "pcap" || r.Packets != 11 || r.Listed != 11 || r.Seconds != 10 {
		t.Fatalf("header: %+v", r)
	}
	if len(r.Neighbors) != 2 {
		t.Fatalf("neighbors = %+v", r.Neighbors)
	}
	cdp, lldp := r.Neighbors[0], r.Neighbors[1]
	if cdp.Proto != "CDP" || cdp.Device != "core-sw" || cdp.Port != "TenGigabitEthernet1/1/1" || cdp.MgmtIP != "192.0.2.3" ||
		cdp.NativeVLAN != 30 || cdp.VoiceVLAN != 31 || cdp.Platform != "C9300" || cdp.Software != "Software 17.9" || cdp.Caps != "Switch, IGMP" {
		t.Errorf("cdp = %+v", cdp)
	}
	if lldp.Proto != "LLDP" || lldp.Device != "sw-access-01" || lldp.Port != "Gi1/0/7" || lldp.PortDesc != "Drucker" ||
		lldp.MgmtIP != "192.0.2.2" || lldp.NativeVLAN != 20 || lldp.VoiceVLAN != 40 || lldp.Caps != "Bridge" {
		t.Errorf("lldp = %+v", lldp)
	}
	if len(r.DHCP) != 2 || r.DHCP[0].Router != "192.0.2.1" || r.DHCP[0].Mask != "255.255.255.0" || r.DHCP[0].Domain != "lab.test" || r.DHCP[0].LeaseSec != 86400 {
		t.Errorf("dhcp = %+v", r.DHCP)
	}
	if len(r.STP) != 1 || r.STP[0].Version != "RSTP" || r.STP[0].RootPrio != 32769 || r.TopologyChanges != 1 {
		t.Errorf("stp = %+v, tc %d", r.STP, r.TopologyChanges)
	}
	if len(r.Gateways) != 1 || r.Gateways[0].VirtualIP != "192.0.2.254" || r.Gateways[0].State != "Active" || r.Gateways[0].Priority != 110 {
		t.Errorf("gateways = %+v", r.Gateways)
	}
	if len(r.Conflicts) != 1 || r.Conflicts[0].IP != "192.0.2.50" || len(r.Conflicts[0].MACs) != 2 {
		t.Errorf("conflicts = %+v", r.Conflicts)
	}
	if r.DTP != 1 || r.Broadcast.Packets != 3 {
		t.Errorf("dtp %d, broadcast %+v", r.DTP, r.Broadcast)
	}
	if !slices.ContainsFunc(r.VLANs, func(c Count) bool { return c.Name == "VLAN 20" && c.Packets == 1 }) {
		t.Errorf("vlans = %+v", r.VLANs)
	}
	all := strings.Join(r.Warnings, "\n")
	for _, want := range []string{"2 DHCP-Server", "192.0.2.50 wird von 2 MAC", "1 Topologie-Änderungen", "DTP"} {
		if !strings.Contains(all, want) {
			t.Errorf("warning %q missing in:\n%s", want, all)
		}
	}
}

func TestPcapngMatchesPcap(t *testing.T) {
	a := open(t, writePcap(t, sample())).Report
	b := open(t, writePcapng(t, sample())).Report
	if b.Format != "pcapng" || b.Packets != a.Packets || len(b.Neighbors) != len(a.Neighbors) || len(b.DHCP) != len(a.DHCP) {
		t.Fatalf("pcapng report differs: %+v", b)
	}
	if b.Seconds != 10 || time.UnixMilli(b.Start).Unix() != 1_700_000_000 {
		t.Errorf("pcapng times: start %d, %v s", b.Start, b.Seconds)
	}
}

func TestQueryFilters(t *testing.T) {
	c := open(t, writePcap(t, sample()))
	cases := map[string]int{
		"":                      11,
		"dhcp":                  2,
		"lldp":                  1,
		"cdp":                   1,
		"stp":                   2,
		"arp":                   2,
		"!arp":                  9,
		"not arp":               9,
		"port 22":               1,
		"vlan 20":               1,
		"192.0.2.50":            3,
		"src 192.0.2.50":        3,
		"dst 192.0.2.1":         2,
		"192.0.2.0/24 tcp":      1,
		"mac 02:00:00:00:00:0c": 3,
		"0200.0000.000c":        3,
		"broadcast":             3,
		"core-sw":               1,
		"SSH":                   1,
		"topologie":             1,
		"dhcp -198.51.100.9":    1,
		"hsrp 192.0.2.252 udp":  1,
	}
	for f, want := range cases {
		p, err := c.Query(f, 0, 100)
		if err != nil {
			t.Errorf("%q: %v", f, err)
			continue
		}
		if p.Total != want || len(p.Rows) != want {
			t.Errorf("%q: total %d rows %d, want %d", f, p.Total, len(p.Rows), want)
		}
	}
	for _, bad := range []string{"port", "port x", "vlan 5000", "mac 10.0.0.1", "host nix"} {
		if _, err := c.Query(bad, 0, 10); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
	p, _ := c.Query("", 9, 5)
	if p.Total != 11 || len(p.Rows) != 2 || p.Rows[0].No != 10 {
		t.Errorf("paging: %+v", p)
	}
}

func TestDetailReadsPacketAgain(t *testing.T) {
	path := writePcap(t, sample())
	c := open(t, path)
	d, err := c.Detail(2)
	if err != nil {
		t.Fatal(err)
	}
	if d.Packet.Proto != "CDP" || !strings.Contains(strings.Join(d.Lines, "\n"), `Gerät "core-sw"`) || !strings.HasPrefix(d.Hex, "00000000  01 00 0c cc cc cc") {
		t.Errorf("detail = %+v", d)
	}
	if _, err := c.Detail(0); err == nil {
		t.Error("packet 0 must not exist")
	}
	if err := os.WriteFile(path, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Detail(2); err == nil || !strings.Contains(err.Error(), "geändert") {
		t.Errorf("changed file: err = %v", err)
	}
}

func TestBrokenFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if _, err := Open(write("text.pcap", []byte("hello world, no capture here"))); err == nil {
		t.Error("text file must fail")
	}
	if _, err := Open(write("empty.pcap", nil)); err == nil {
		t.Error("empty file must fail")
	}
	full, err := os.ReadFile(writePcap(t, sample()))
	if err != nil {
		t.Fatal(err)
	}
	c, err := Open(write("cut.pcap", full[:len(full)-5]))
	if err != nil {
		t.Fatalf("cut file: %v", err)
	}
	if c.Report.Packets != 10 || !strings.Contains(strings.Join(c.Report.Warnings, " "), "abgeschnitten") {
		t.Errorf("cut file report: %d packets, %v", c.Report.Packets, c.Report.Warnings)
	}
	huge := append([]byte{}, full[:24]...)
	huge = binary.LittleEndian.AppendUint32(huge, 0)
	huge = binary.LittleEndian.AppendUint32(huge, 0)
	huge = binary.LittleEndian.AppendUint32(huge, 1<<30)
	huge = binary.LittleEndian.AppendUint32(huge, 1<<30)
	if _, err := Open(write("huge.pcap", huge)); err == nil {
		t.Error("oversized packet must fail, not allocate a gigabyte")
	}
}

func TestDecodeNeverPanics(t *testing.T) {
	for _, f := range sample() {
		for n := 0; n <= len(f); n++ {
			if d := decode(linkEthernet, f[:n], true); d == nil {
				t.Fatal("nil decode")
			}
		}
	}
}

func FuzzDecode(f *testing.F) {
	for _, fr := range sample() {
		f.Add(fr)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		// "nicht lesbar" only comes from the recover in decode: a missed
		// length check, which the fuzzer must report instead of hiding.
		for _, link := range []uint16{linkEthernet, linkRaw} {
			if d := decode(link, b, true); d.info == "nicht lesbar" {
				t.Fatalf("decoder panicked on % x", b)
			}
		}
	})
}

func FuzzOpen(f *testing.F) {
	f.Add([]byte{0xd4, 0xc3, 0xb2, 0xa1})
	f.Add([]byte{0x0a, 0x0d, 0x0d, 0x0a, 0x1c, 0, 0, 0, 0x4d, 0x3c, 0x2b, 0x1a})
	f.Fuzz(func(t *testing.T, b []byte) {
		p := filepath.Join(t.TempDir(), "f.pcap")
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		if c, err := Open(p); err == nil {
			_, _ = c.Query("dhcp !arp port 22", 0, 10)
		}
	})
}

func ipv6(src, dst [16]byte, next byte, payload []byte) []byte {
	return cat([]byte{0x60, 0, 0, 0}, u16(len(payload)), []byte{next, 255}, src[:], dst[:], payload)
}

func TestMoreProtocols(t *testing.T) {
	ll := [16]byte{0xfe, 0x80, 15: 1}
	all := [16]byte{0xff, 0x02, 15: 1}
	dnsQ := cat(u16(7), u16(0x0100), u16(1), u16(0), u16(0), u16(0), []byte{4}, []byte("host"), []byte{3}, []byte("lab"), []byte{0}, u16(1), u16(1))
	vrrp := cat([]byte{0x21, 7, 120, 1, 0, 1}, u16(0), ipb(192, 0, 2, 254))
	frames := [][]byte{
		eth(macB, macA, 0x86dd, ipv6(ll, all, 58, cat([]byte{134, 0}, u16(0), make([]byte, 12)))),
		eth(macB, macA, 0x0800, ipv4(ipb(192, 0, 2, 50), ipb(192, 0, 2, 53), 17, udp(53000, 53, dnsQ))),
		eth(macB, macA, 0x0800, ipv4(ipb(192, 0, 2, 50), ipb(192, 0, 2, 1), 1, []byte{8, 0, 0, 0, 0, 1, 0, 1})),
		eth(macB, macA, 0x0800, ipv4(ipb(192, 0, 2, 1), ipb(192, 0, 2, 50), 1, []byte{3, 3, 0, 0, 0, 0, 0, 0})),
		eth([]byte{0x01, 0, 0x5e, 0, 0, 0x12}, macB, 0x0800, ipv4(ipb(192, 0, 2, 253), ipb(224, 0, 0, 18), 112, vrrp)),
		eth([]byte{0x01, 0x80, 0xc2, 0, 0, 2}, macB, 0x8809, []byte{1, 1}),
		eth(macB, macA, 0x888e, []byte{1, 0}),
		eth(bcast, macA, 0x0806, arp(1, macA, ipb(0, 0, 0, 0), make([]byte, 6), ipb(192, 0, 2, 60))),
		eth(bcast, macA, 0x0806, arp(1, macA, ipb(192, 0, 2, 60), make([]byte, 6), ipb(192, 0, 2, 60))),
		{0x02, 0, 0},
	}
	c := open(t, writePcap(t, frames))
	infos := map[string]string{}
	p, _ := c.Query("", 0, 100)
	for _, r := range p.Rows {
		infos[r.Proto] += r.Info + "|"
	}
	for proto, want := range map[string]string{
		"ICMPv6": "Router-Ankündigung", "DNS": "Anfrage host.lab", "ICMP": "Echo-Anfrage", "VRRP": "192.0.2.254",
		"LACP": "Port-Channel", "802.1X": "EAPOL", "ARP": "Probe: ist 192.0.2.60 frei?",
	} {
		if !strings.Contains(infos[proto], want) {
			t.Errorf("%s: info %q, want %q", proto, infos[proto], want)
		}
	}
	if !strings.Contains(infos["ARP"], "Gratuitous") || !strings.Contains(infos["ICMP"], "Ziel unerreichbar (Code 3)") {
		t.Errorf("infos = %v", infos)
	}
	r := c.Report
	if len(r.Routers6) != 1 || r.Routers6[0] != "fe80::1" {
		t.Errorf("routers6 = %v", r.Routers6)
	}
	if len(r.Gateways) != 1 || r.Gateways[0].Proto != "VRRPv2" || r.Gateways[0].Group != 7 || r.Gateways[0].Priority != 120 {
		t.Errorf("gateways = %+v", r.Gateways)
	}
	if len(r.Conflicts) != 0 {
		t.Errorf("a probe is no conflict: %+v", r.Conflicts)
	}
	for _, q := range []string{"icmp", "dns", "vrrp", "lacp", "ipv6", "multicast"} {
		if p, _ := c.Query(q, 0, 10); p.Total == 0 {
			t.Errorf("filter %q finds nothing", q)
		}
	}
}

func TestStormWarning(t *testing.T) {
	frames := make([][]byte, bcastStormPerSec)
	for i := range frames {
		frames[i] = eth(bcast, macA, 0x0806, arp(1, macA, ipb(192, 0, 2, 50), make([]byte, 6), ipb(192, 0, 2, 1)))
	}
	// all in the same second
	path := writePcap(t, frames)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for off := 24; off < len(raw); {
		binary.LittleEndian.PutUint32(raw[off:], 1_700_000_000)
		off += 16 + int(binary.LittleEndian.Uint32(raw[off+8:]))
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	r := open(t, path).Report
	if r.Broadcast.Peak != bcastStormPerSec || !strings.Contains(strings.Join(r.Warnings, " "), "Broadcast-Sturm") {
		t.Errorf("broadcast %+v, warnings %v", r.Broadcast, r.Warnings)
	}
}

// The UI iterates every list of the report: none may arrive as null.
func TestReportListsNeverNull(t *testing.T) {
	r := open(t, writePcap(t, [][]byte{{0x02, 0, 0}})).Report
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("null")) {
		t.Errorf("report has null lists: %s", raw)
	}
}
