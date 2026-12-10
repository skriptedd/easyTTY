package capture

import (
	"os"
	"regexp"
	"slices"
	"testing"
	"time"
)

// Every ready-made filter of the UI must parse.
func TestUIPresetsParse(t *testing.T) {
	js, err := os.ReadFile("../../frontend/dist/js/captureView.js")
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`filter: "([^"]*)"`).FindAllSubmatch(js, -1)
	if len(found) < 15 {
		t.Fatalf("only %d presets found", len(found))
	}
	for _, m := range found {
		if _, err := parseFilter(string(m[1])); err != nil {
			t.Errorf("preset %q: %v", m[1], err)
		}
		if w := string(m[1]); w != "" && w[0] != '!' && protoWords[w] == 0 {
			t.Errorf("preset %q is no filter word, it would search text", w)
		}
	}
}

// Each troubleshooting word finds exactly its packets.
func TestTroubleshootingWords(t *testing.T) {
	cli, srv := ipb(192, 0, 2, 10), ipb(198, 51, 100, 7)
	data := tcpFrame(cli, srv, tcpPkt(50000, 443, 1000, 0x18, make([]byte, 100)))
	zero := tcpFrame(srv, cli, cat(u16(443), u16(50000), u32(1), u32(1100), []byte{0x50, 0x10}, u16(0), u16(0), u16(0)))
	dnsErr := eth(macA, macB, 0x0800, ipv4(ipb(192, 0, 2, 53), cli, 17, udp(53, 50000,
		cat(u16(1), []byte{0x81, 0x83}, u16(1), u16(0), u16(0), u16(0), []byte{1, 'x', 0}, u16(1), u16(1)))))
	frames := [][]byte{
		tcpFrame(cli, srv, tcpPkt(50000, 443, 999, 0x02, nil)), // 1 syn
		tcpFrame(srv, cli, tcpPkt(443, 50000, 0, 0x14, nil)),   // 2 reset
		data, // 3
		data, // 4 wiederholung
		zero, // 5 fenster
		eth(macA, macB, 0x0800, ipv4(ipb(192, 0, 2, 1), cli, 1, cat([]byte{3, 1, 0, 0}, u32(0)))), // 6 icmpfehler
		dnsErr, // 7 dnsfehler
		eth(bcast, macB, 0x0800, ipv4(ipb(192, 0, 2, 1), ipb(255, 255, 255, 255), 17, udp(67, 68, dhcp(6, ipb(192, 0, 2, 1), macA)))), // 8 nak
		fragFrame(9, 0, true, 48), // 9 fragment
		eth(lldpMC, macB, 0x88cc, cat(tlv(1, 7), []byte{4}, macB, tlv(0, 0))),                                                       // 10 l2 nachbar rauschen
		eth([]byte{0x01, 0, 0x5e, 0, 0, 0xfb}, macA, 0x0800, ipv4(cli, ipb(224, 0, 0, 251), 17, udp(5353, 5353, make([]byte, 12)))), // 11 rauschen (mDNS)
		tcpFrame(cli, srv, tcpPkt(50001, 23, 1, 0x18, []byte("login"))),                                                             // 12 klartext
		hsrpFrame(), // 13 gateway
	}
	c := open(t, writeTimed(t, frames, 10*time.Millisecond))
	for word, want := range map[string][]int{
		"syn": {1}, "reset": {2}, "wiederholung": {4}, "fenster": {5}, "icmpfehler": {6}, "dnsfehler": {7}, "nak": {8},
		"fragment": {9}, "nachbar": {10}, "l2": {10}, "rauschen": {10, 11}, "klartext": {12}, "gateway": {13},
		"problem": {2, 4, 5, 6, 7, 8},
	} {
		p, err := c.Query(word, 0, 100)
		if err != nil {
			t.Fatal(err)
		}
		var got []int
		for _, r := range p.Rows {
			got = append(got, r.No)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: packets %v, want %v", word, got, want)
		}
	}
	if p, _ := c.Query("!rauschen", 0, 100); p.Total != len(frames)-2 {
		t.Errorf("!rauschen keeps %d of %d", p.Total, len(frames))
	}
}
