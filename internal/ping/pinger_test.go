package ping

import (
	"net/netip"
	"strings"
	"testing"
	"time"
)

// Real echo requests to this machine: on the Windows CI this checks the
// IcmpSendEcho / Icmp6SendEcho2 reply layout, elsewhere the ICMP sockets.
func TestPingLoopback(t *testing.T) {
	p, err := NewPinger()
	if err != nil {
		t.Skipf("no ICMP here: %v", err)
	}
	defer p.Close()
	r := p.Ping(netip.MustParseAddr("127.0.0.1"), 2*time.Second)
	if !r.OK {
		if strings.HasPrefix(r.Status, "Ping nicht möglich") {
			t.Skipf("unprivileged ICMP not allowed here: %s", r.Status)
		}
		t.Fatalf("127.0.0.1 should answer: %+v", r)
	}
	// 0 is fine: Windows reports whole milliseconds and its clock may not tick in between.
	if r.RTT < 0 || r.RTT > time.Second {
		t.Fatalf("implausible RTT %v", r.RTT)
	}
	t.Logf("127.0.0.1: %+v", r)

	r6 := p.Ping(netip.MustParseAddr("::1"), 2*time.Second)
	t.Logf("::1: %+v", r6) // IPv6 may be off on a runner; a wrong layout shows up as an odd status
	if !r6.OK && r6.Status != "IPv6 ist auf diesem PC nicht verfügbar" && !strings.HasPrefix(r6.Status, "Ping nicht möglich") {
		t.Errorf("::1 should answer when IPv6 is there: %+v", r6)
	}
}

func TestPingSilentAddressTimesOut(t *testing.T) {
	p, err := NewPinger()
	if err != nil {
		t.Skipf("no ICMP here: %v", err)
	}
	defer p.Close()
	start := time.Now()
	r := p.Ping(netip.MustParseAddr("192.0.2.1"), 300*time.Millisecond) // TEST-NET-1, never answers
	if r.OK {
		t.Fatalf("192.0.2.1 must not answer: %+v", r)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("timeout not kept: %v", time.Since(start))
	}
	t.Logf("192.0.2.1: %+v", r)
}
