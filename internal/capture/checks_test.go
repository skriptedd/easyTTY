package capture

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// texts joins the warning texts for substring checks.
func texts(w []Warning) string {
	var s []string
	for _, x := range w {
		s = append(s, x.Text+" ["+x.Filter+"]")
	}
	return strings.Join(s, "\n")
}

// writeTimed writes a pcap whose frame i is captured at i*step.
func writeTimed(t testing.TB, frames [][]byte, step time.Duration) string {
	t.Helper()
	var b bytes.Buffer
	le := binary.LittleEndian
	h := make([]byte, 24)
	le.PutUint32(h, 0xa1b23c4d) // nanosecond pcap
	le.PutUint16(h[4:], 2)
	le.PutUint16(h[6:], 4)
	le.PutUint32(h[16:], 65535)
	le.PutUint32(h[20:], 1)
	b.Write(h)
	start := time.Unix(1_700_000_000, 0)
	for i, f := range frames {
		ts := start.Add(time.Duration(i) * step)
		r := make([]byte, 16)
		le.PutUint32(r, uint32(ts.Unix()))
		le.PutUint32(r[4:], uint32(ts.Nanosecond()))
		le.PutUint32(r[8:], uint32(len(f)))
		le.PutUint32(r[12:], uint32(len(f)))
		b.Write(r)
		b.Write(f)
	}
	path := filepath.Join(t.TempDir(), "timed.pcap")
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func warningsOf(t *testing.T, frames [][]byte, step time.Duration) string {
	t.Helper()
	c, err := Open(writeTimed(t, frames, step))
	if err != nil {
		t.Fatal(err)
	}
	return texts(c.Report.Warnings)
}

func wantWarning(t *testing.T, all string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(all, p) {
			t.Errorf("warning with %q missing in:\n%s", p, all)
		}
	}
}

func arpAsk(sha, spa, tpa []byte) []byte {
	return eth(bcast, sha, 0x0806, arp(1, sha, spa, make([]byte, 6), tpa))
}

func tcpPkt(sport, dport int, seq uint32, flags byte, payload []byte) []byte {
	return cat(u16(sport), u16(dport), u32(int(seq)), u32(0), []byte{0x50, flags}, u16(64240), u16(0), u16(0), payload)
}

func tcpFrame(src, dst []byte, seg []byte) []byte {
	return eth(macB, macA, 0x0800, ipv4(src, dst, 6, seg))
}

// The pattern of the classic ARP storm capture: one router asks ~20 times a
// second for hundreds of addresses, again and again, and nobody answers.
func TestARPStorm(t *testing.T) {
	var frames [][]byte
	for i := range 620 {
		frames = append(frames, arpAsk(macC, ipb(198, 51, 100, 1), ipb(198, 51, 100, byte(2+i%200))))
	}
	all := warningsOf(t, frames, 47*time.Millisecond) // ~21 per second, 29 s
	wantWarning(t, all, "ARP-Sturm: 620 ARP-Pakete", "100 % davon fragt 02:00:00:00:00:0c", "[arp mac 02:00:00:00:00:0c]",
		"nach 200 verschiedenen Adressen, nach 200 davon immer wieder ohne Antwort")
	if strings.Contains(all, "Viele Broadcasts") {
		t.Errorf("ARP storm reported twice:\n%s", all)
	}
}

func TestARPRepeatsWithoutAnswer(t *testing.T) {
	var frames [][]byte
	for range 4 {
		for i := range 12 {
			frames = append(frames, arpAsk(macA, ipb(192, 0, 2, 10), ipb(192, 0, 2, byte(100+i))))
		}
	}
	// One of them answers: it must not count as silent.
	frames = append(frames, eth(macA, macB, 0x0806, arp(2, macB, ipb(192, 0, 2, 100), macA, ipb(192, 0, 2, 10))))
	all := warningsOf(t, frames, 500*time.Millisecond)
	wantWarning(t, all, "immer wieder nach 11 Adressen, die nie antworten")
	if strings.Contains(all, "ARP-Sturm") {
		t.Errorf("49 ARPs in 24 s are no storm:\n%s", all)
	}
}

// A normal office minute: a little ARP, some TCP. No warning at all.
func TestQuietLANStaysQuiet(t *testing.T) {
	var frames [][]byte
	for i := range 60 {
		frames = append(frames, arpAsk(macA, ipb(192, 0, 2, 10), ipb(192, 0, 2, byte(1+i%5))))
		frames = append(frames, eth(macA, macB, 0x0806, arp(2, macB, ipb(192, 0, 2, byte(1+i%5)), macA, ipb(192, 0, 2, 10))))
		frames = append(frames, tcpFrame(ipb(192, 0, 2, 10), ipb(198, 51, 100, 7), tcpPkt(50000, 443, uint32(1000+i*100), 0x18, make([]byte, 100))))
	}
	if all := warningsOf(t, frames, 300*time.Millisecond); all != "" {
		t.Errorf("quiet LAN warns:\n%s", all)
	}
}

func TestLoopDuplicates(t *testing.T) {
	f := eth(bcast, macB, 0x0800, ipv4(ipb(192, 0, 2, 9), ipb(255, 255, 255, 255), 17, udp(138, 138, []byte("hello"))))
	var frames [][]byte
	for range 40 {
		frames = append(frames, f)
	}
	wantWarning(t, warningsOf(t, frames, 10*time.Millisecond), "Dasselbe Broadcast-Paket kam bis zu 40-mal", "Schleife")
}

func TestGratuitousFlood(t *testing.T) {
	var frames [][]byte
	for range 25 {
		frames = append(frames, eth(bcast, macC, 0x0806, arp(2, macC, ipb(192, 0, 2, 1), bcast, ipb(192, 0, 2, 1))))
	}
	wantWarning(t, warningsOf(t, frames, 2*time.Second), "02:00:00:00:00:0c schickt 25 Gratuitous ARP", "ARP-Spoofing")
}

func TestPortScan(t *testing.T) {
	var frames [][]byte
	for p := 1; p <= 150; p++ {
		frames = append(frames, tcpFrame(ipb(203, 0, 113, 66), ipb(192, 0, 2, 20), tcpPkt(40000+p, p, 1, 0x02, nil)))
	}
	// port 22 answers, port 23 refuses: both are answers
	frames = append(frames, tcpFrame(ipb(192, 0, 2, 20), ipb(203, 0, 113, 66), tcpPkt(22, 40022, 9, 0x12, nil)))
	frames = append(frames, tcpFrame(ipb(192, 0, 2, 20), ipb(203, 0, 113, 66), tcpPkt(23, 40023, 0, 0x14, nil)))
	all := warningsOf(t, frames, 5*time.Millisecond)
	wantWarning(t, all, "203.0.113.66 probiert 150 Ports von 192.0.2.20 durch: Portscan")
	if strings.Contains(all, "ohne Antwort") {
		t.Errorf("the scan is reported twice:\n%s", all)
	}
}

func TestNetworkSweep(t *testing.T) {
	var frames [][]byte
	for i := range 120 {
		echo := cat([]byte{8, 0, 0, 0}, u16(1), u16(i))
		frames = append(frames, eth(macB, macA, 0x0800, ipv4(ipb(192, 0, 2, 5), ipb(198, 51, 100, byte(i)), 1, echo)))
	}
	wantWarning(t, warningsOf(t, frames, 5*time.Millisecond), "192.0.2.5 spricht 120 verschiedene Geräte an", "Netz-Scan")
}

func TestRetransmissionsAndZeroWindow(t *testing.T) {
	var frames [][]byte
	src, dst := ipb(192, 0, 2, 10), ipb(198, 51, 100, 7)
	for i := range 100 {
		seq := uint32(1000 + i*500)
		frames = append(frames, tcpFrame(src, dst, tcpPkt(50000, 445, seq, 0x18, make([]byte, 500))))
		if i%4 == 0 {
			frames = append(frames, tcpFrame(src, dst, tcpPkt(50000, 445, seq, 0x18, make([]byte, 500))))
		}
	}
	zero := cat(u16(445), u16(50000), u32(1), u32(2000), []byte{0x50, 0x10}, u16(0), u16(0), u16(0))
	for range 12 {
		frames = append(frames, tcpFrame(dst, src, zero))
	}
	all := warningsOf(t, frames, 10*time.Millisecond)
	wantWarning(t, all, "25 TCP-Wiederholungen (20.0 % der Datenpakete)", "198.51.100.7 meldet 12-mal ein volles Empfangsfenster")
}

func TestKeepAliveIsNoRetransmission(t *testing.T) {
	var frames [][]byte
	src, dst := ipb(192, 0, 2, 10), ipb(198, 51, 100, 7)
	frames = append(frames, tcpFrame(src, dst, tcpPkt(50000, 22, 1000, 0x18, make([]byte, 100))))
	for range 40 {
		frames = append(frames, tcpFrame(src, dst, tcpPkt(50000, 22, 1099, 0x10, []byte{0})))
	}
	if all := warningsOf(t, frames, time.Second); strings.Contains(all, "Wiederholungen") {
		t.Errorf("keep-alives counted as retransmissions:\n%s", all)
	}
}

func TestICMPProblems(t *testing.T) {
	var frames [][]byte
	unreach := cat([]byte{3, 1, 0, 0}, make([]byte, 4))
	ttl := cat([]byte{11, 0, 0, 0}, make([]byte, 4))
	redirect := cat([]byte{5, 1, 0, 0}, ipb(192, 0, 2, 2))
	for range 25 {
		frames = append(frames, eth(macA, macB, 0x0800, ipv4(ipb(192, 0, 2, 1), ipb(192, 0, 2, 10), 1, unreach)))
	}
	for range 12 {
		frames = append(frames, eth(macA, macB, 0x0800, ipv4(ipb(198, 51, 100, 1), ipb(192, 0, 2, 10), 1, ttl)))
	}
	frames = append(frames, eth(macA, macB, 0x0800, ipv4(ipb(192, 0, 2, 1), ipb(192, 0, 2, 10), 1, redirect)))
	all := warningsOf(t, frames, 100*time.Millisecond)
	wantWarning(t, all, "25× „Ziel unerreichbar“, meist von 192.0.2.1", "12× „TTL abgelaufen“, meist von 198.51.100.1", "192.0.2.1 schickt 1 ICMP-Umleitungen")
}

func fragFrame(id, off int, more bool, n int) []byte {
	flags := off / 8
	if more {
		flags |= 0x2000
	}
	h := cat([]byte{0x45, 0}, u16(20+n), u16(id), u16(flags), []byte{64, 17, 0, 0}, ipb(203, 0, 113, 9), ipb(192, 0, 2, 20))
	return eth(macB, macA, 0x0800, cat(h, make([]byte, n)))
}

func TestTeardropFragments(t *testing.T) {
	frames := [][]byte{fragFrame(7, 0, true, 48), fragFrame(7, 24, false, 48)}
	wantWarning(t, warningsOf(t, frames, time.Millisecond), "1 überlappende IP-Fragmente von 203.0.113.9", "Teardrop")
	// Clean fragments in order, and the same fragment twice, are fine.
	ok := [][]byte{fragFrame(8, 0, true, 48), fragFrame(8, 48, false, 48), fragFrame(8, 48, false, 48)}
	if all := warningsOf(t, ok, time.Millisecond); all != "" {
		t.Errorf("clean fragments warn:\n%s", all)
	}
}

func TestDHCPWithoutServer(t *testing.T) {
	var frames [][]byte
	for range 4 {
		frames = append(frames, eth(bcast, macA, 0x0800, ipv4(ipb(0, 0, 0, 0), ipb(255, 255, 255, 255), 17, udp(68, 67, dhcp(1, ipb(0, 0, 0, 0), macA)))))
	}
	nak := eth(bcast, macB, 0x0800, ipv4(ipb(192, 0, 2, 1), ipb(255, 255, 255, 255), 17, udp(67, 68, dhcp(6, ipb(192, 0, 2, 1), macA))))
	all := warningsOf(t, append(frames, nak), time.Second)
	wantWarning(t, all, "4 DHCP-Anfragen, aber kein Angebot", "DHCP-Server 192.0.2.1 lehnt 1-mal ab (NAK)")
}

func TestSwitchEvents(t *testing.T) {
	bye := eth(lldpMC, macB, 0x88cc, cat(tlv(1, 7), []byte{4}, macB, tlv(2, 3), []byte{5}, []byte("p1"),
		tlv(3, 2), u16(0), tlv(5, 4), []byte("sw-9"), tlv(0, 0)))
	uplink := eth([]byte{0x01, 0, 0x0c, 0xcd, 0xcd, 0xcd}, macA, 0x0806, arp(1, macA, ipb(192, 0, 2, 10), make([]byte, 6), ipb(192, 0, 2, 10)))
	pause := eth([]byte{0x01, 0x80, 0xc2, 0, 0, 1}, macC, 0x8808, cat(u16(1), u16(0xffff)))
	frames := [][]byte{bye, uplink}
	for range 12 {
		frames = append(frames, pause)
	}
	all := warningsOf(t, frames, 200*time.Millisecond)
	wantWarning(t, all, "sw-9 meldet sich per LLDP ab (TTL 0)", "UplinkFast", "12 Pause-Frames (Flow Control), meist von 02:00:00:00:00:0c")
}

func TestTwoActiveHSRP(t *testing.T) {
	h := cat([]byte{0, 0, 16, 3, 10, 110, 5, 0}, []byte("cisco\x00\x00\x00"), ipb(192, 0, 2, 254))
	a := eth([]byte{0x01, 0, 0x5e, 0, 0, 2}, macB, 0x0800, ipv4(ipb(192, 0, 2, 252), ipb(224, 0, 0, 2), 17, udp(1985, 1985, h)))
	b := eth([]byte{0x01, 0, 0x5e, 0, 0, 2}, macC, 0x0800, ipv4(ipb(192, 0, 2, 253), ipb(224, 0, 0, 2), 17, udp(1985, 1985, h)))
	wantWarning(t, warningsOf(t, [][]byte{a, b}, time.Second), "HSRP Gruppe 5: 2 Router halten sich gleichzeitig für aktiv (192.0.2.252, 192.0.2.253)")
}

func TestDNSFailures(t *testing.T) {
	answer := func(rcode byte) []byte {
		msg := cat(u16(1), []byte{0x81, 0x80 | rcode}, u16(1), u16(0), u16(0), u16(0), []byte{3, 'e', 'x', 'y', 0}, u16(1), u16(1))
		return eth(macA, macB, 0x0800, ipv4(ipb(192, 0, 2, 53), ipb(192, 0, 2, 10), 17, udp(53, 50000, msg)))
	}
	var frames [][]byte
	for range 6 {
		frames = append(frames, answer(2))
	}
	for range 21 {
		frames = append(frames, answer(3))
	}
	wantWarning(t, warningsOf(t, frames, 100*time.Millisecond), "DNS-Server 192.0.2.53 antwortet 6-mal mit Fehler", "21 DNS-Antworten „gibt es nicht“")
}

func TestNum(t *testing.T) {
	for in, want := range map[int]string{0: "0", 999: "999", 1000: "1.000", 1234567: "1.234.567", -1500: "-1.500"} {
		if got := num(in); got != want {
			t.Errorf("num(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestUnansweredSYNs(t *testing.T) {
	var frames [][]byte
	for i := range 12 {
		frames = append(frames, tcpFrame(ipb(192, 0, 2, 10), ipb(198, 51, 100, byte(i)), tcpPkt(50000+i, 443, 1, 0x02, nil)))
	}
	wantWarning(t, warningsOf(t, frames, 100*time.Millisecond), "12 Verbindungsversuche (SYN) ohne Antwort")
}

func browserFrame(src []byte, op byte) []byte {
	body := cat(make([]byte, 82), browseSlot, []byte{op}, make([]byte, 20))
	return eth(bcast, macA, 0x0800, ipv4(src, ipb(192, 0, 2, 255), 17, udp(138, 138, body)))
}

func TestBrowserElections(t *testing.T) {
	var frames [][]byte
	for range 22 {
		frames = append(frames, browserFrame(ipb(192, 0, 2, 2), 8))
		frames = append(frames, browserFrame(ipb(192, 0, 2, 1), 1))
	}
	all := warningsOf(t, frames, 3*time.Second)
	wantWarning(t, all, "22 Wahlen zum Master-Browser", "meist von 192.0.2.2 (22)", "[src 192.0.2.2 port 138]")
	if d := decode(linkEthernet, browserFrame(ipb(192, 0, 2, 2), 8), false); d.info != "Browser: Wahl zum Master-Browser" {
		t.Errorf("info %q", d.info)
	}
}

// snoop and gzip-packed captures read like plain pcap.
func TestSnoopAndGzip(t *testing.T) {
	frames := sample()
	plain := open(t, writePcap(t, frames))
	defer plain.Close()

	var sn bytes.Buffer
	sn.WriteString("snoop\x00\x00\x00")
	sn.Write(u32(2))
	sn.Write(u32(4))
	for i, f := range frames {
		pad := (4 - len(f)%4) % 4
		sn.Write(cat(u32(len(f)), u32(len(f)), u32(24+len(f)+pad), u32(0), u32(1_700_000_000+i), u32(250_000), f, make([]byte, pad)))
	}
	snPath := filepath.Join(t.TempDir(), "x.snoop")
	if err := os.WriteFile(snPath, sn.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	s := open(t, snPath)
	defer s.Close()
	if s.Report.Format != "snoop" || s.Report.Packets != plain.Report.Packets || len(s.Report.Neighbors) != len(plain.Report.Neighbors) || s.Report.Seconds != plain.Report.Seconds {
		t.Errorf("snoop %+v", s.Report)
	}

	raw, err := os.ReadFile(writePcap(t, frames))
	if err != nil {
		t.Fatal(err)
	}
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	zw.Write(raw)
	zw.Close()
	gzPath := filepath.Join(t.TempDir(), "x.pcap.gz")
	if err := os.WriteFile(gzPath, gz.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	g := open(t, gzPath)
	if g.Report.Format != "pcap (gzip)" || g.Report.File != "x.pcap.gz" || g.Report.Packets != plain.Report.Packets {
		t.Errorf("gzip %+v", g.Report)
	}
	if d, err := g.Detail(1); err != nil || d.Packet.No != 1 {
		t.Errorf("detail from unpacked copy: %v", err)
	}
	tmp := g.tmp
	g.Close()
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Errorf("unpacked copy %s still there after Close", tmp)
	}
	if _, err := Open(filepath.Join(t.TempDir(), "missing.pcap")); err == nil {
		t.Error("missing file opened")
	}
	bad := filepath.Join(t.TempDir(), "bad.gz")
	os.WriteFile(bad, []byte{0x1f, 0x8b, 1, 2, 3}, 0o600)
	if _, err := Open(bad); err == nil {
		t.Error("broken gzip opened")
	}
}
