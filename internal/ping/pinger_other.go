//go:build !windows

package ping

import (
	"errors"
	"net"
	"net/netip"
	"os"
	"sync/atomic"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

// sockPinger uses unprivileged ICMP sockets (Linux: net.ipv4.ping_group_range,
// macOS: always). The kernel hands each socket only its own replies.
type sockPinger struct{ seq atomic.Uint32 }

// NewPinger returns a pinger for this platform.
func NewPinger() (Pinger, error) { return &sockPinger{}, nil }

func (p *sockPinger) Close() error { return nil }

func (p *sockPinger) Ping(addr netip.Addr, timeout time.Duration) Reply {
	network, proto, typ := "udp4", 1, icmp.Type(ipv4.ICMPTypeEcho)
	bind := "0.0.0.0"
	if addr.Is6() {
		network, proto, typ, bind = "udp6", 58, ipv6.ICMPTypeEchoRequest, "::"
	}
	c, err := icmp.ListenPacket(network, bind)
	if err != nil {
		return Reply{Status: "Ping nicht möglich: " + err.Error()}
	}
	defer c.Close()
	seq := int(p.seq.Add(1) & 0xffff)
	msg, _ := (&icmp.Message{Type: typ, Body: &icmp.Echo{ID: os.Getpid() & 0xffff, Seq: seq, Data: payload}}).Marshal(nil)
	start := time.Now()
	dst := &net.UDPAddr{IP: addr.AsSlice()}
	if _, err := c.WriteTo(msg, dst); err != nil {
		return Reply{Status: "Senden fehlgeschlagen: " + err.Error()}
	}
	_ = c.SetReadDeadline(start.Add(timeout))
	buf := make([]byte, 1500)
	for {
		n, _, err := c.ReadFrom(buf)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				return Reply{Status: statusTimeout}
			}
			return Reply{Status: err.Error()}
		}
		m, err := icmp.ParseMessage(proto, buf[:n])
		if err != nil {
			continue
		}
		switch body := m.Body.(type) {
		case *icmp.Echo:
			if body.Seq == seq {
				return Reply{OK: true, RTT: time.Since(start)}
			}
		case *icmp.DstUnreach:
			return Reply{Status: "Host nicht erreichbar"}
		case *icmp.TimeExceeded:
			return Reply{Status: "TTL abgelaufen"}
		}
	}
}
