package ping

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"syscall"
	"time"
)

// MaxPorts keeps one row readable and a sweep fast.
const MaxPorts = 8

// maxDials caps open TCP attempts across all hosts of a round.
const maxDials = 256

// Port states as the UI shows them.
const (
	PortOpen   = "offen"
	PortClosed = "zu"            // the host answered with a reset: it is there, the service is not
	PortSilent = "keine Antwort" // filtered or nobody home
)

// PortState is the result of one TCP port on one host.
type PortState struct {
	Port  int    `json:"port"`
	State string `json:"state"`
}

// Prober tries one TCP port and returns its state and the connect time.
type Prober func(ctx context.Context, ap netip.AddrPort, timeout time.Duration) (string, time.Duration)

// checkPorts validates and de-duplicates the TCP ports of a config.
func checkPorts(ports []int) ([]int, error) {
	var out []int
	seen := map[int]bool{}
	for _, p := range ports {
		if p < 1 || p > 65535 {
			return nil, fmt.Errorf("Port %d gibt es nicht (1 bis 65535)", p)
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	if len(out) > MaxPorts {
		return nil, fmt.Errorf("höchstens %d Ports auf einmal", MaxPorts)
	}
	return out, nil
}

// probeTCP opens and closes a connection: a handshake is enough, nothing is sent.
func probeTCP(ctx context.Context, ap netip.AddrPort, timeout time.Duration) (string, time.Duration) {
	d := net.Dialer{Timeout: timeout}
	start := time.Now()
	c, err := d.DialContext(ctx, "tcp", ap.String())
	took := time.Since(start)
	if err == nil {
		c.Close()
		return PortOpen, took
	}
	if refused(err) {
		return PortClosed, took
	}
	return PortSilent, took
}

// wsaeConnRefused is WSAECONNREFUSED: Windows' own number for a reset, which
// syscall.ECONNREFUSED does not match there.
const wsaeConnRefused syscall.Errno = 10061

// refused: the host sent a reset. Decided by the error number, not the text:
// a German Windows says "… die Verbindung verweigerte", not "refused".
func refused(err error) bool {
	var errno syscall.Errno
	if errors.As(err, &errno) && (errno == syscall.ECONNREFUSED || errno == wsaeConnRefused) {
		return true
	}
	return errors.Is(err, syscall.ECONNREFUSED) || strings.Contains(strings.ToLower(err.Error()), "refused")
}
