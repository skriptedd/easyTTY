package ping

import (
	"net/netip"
	"time"
)

// Reply is the answer to one echo request.
type Reply struct {
	OK     bool
	RTT    time.Duration
	TTL    int    // 0 if unknown
	Status string // why not OK, in German ("Zeitüberschreitung" …)
}

// Pinger sends one echo request and waits up to timeout. It must be safe for
// concurrent use; Close frees it once the sweep is over.
type Pinger interface {
	Ping(addr netip.Addr, timeout time.Duration) Reply
	Close() error
}

// payload is what every echo carries (32 bytes, like Windows' ping).
var payload = []byte("easyTTY ping abcdefghijklmnopqrs")

const statusTimeout = "Zeitüberschreitung"
