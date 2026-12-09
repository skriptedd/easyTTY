package ping

import (
	"context"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A name is looked up every round: a device with a new address is pinged there.
func TestNameIsResolvedEveryRound(t *testing.T) {
	f := &fakePinger{up: map[string]bool{"10.0.0.9": true, "10.0.0.10": true}}
	u := &updates{}
	m := testMonitor(f, u)
	var moved atomic.Bool
	m.LookupHost = func(_ context.Context, host string) (netip.Addr, error) {
		if moved.Load() {
			return netip.MustParseAddr("10.0.0.10"), nil
		}
		return netip.MustParseAddr("10.0.0.9"), nil
	}
	if _, err := m.Start(Config{Spec: "core-sw1", IntervalSec: minIntervalSec}); err != nil {
		t.Fatal(err)
	}
	defer m.Stop()
	waitFor(t, func() bool { return m.State().Round >= 1 && m.State().Hosts[0].IP == "10.0.0.9" })
	moved.Store(true)
	waitFor(t, func() bool { return m.State().Hosts[0].IP == "10.0.0.10" })
}

// The round's start sets the pace: a round that took long is not waited for again.
func TestRepeatCountsFromRoundStart(t *testing.T) {
	f := &fakePinger{up: map[string]bool{}}
	m := testMonitor(f, &updates{})
	var rounds atomic.Int32
	m.NewPinger = func() (Pinger, error) { return slowPinger{f, &rounds}, nil }
	if _, err := m.Start(Config{Spec: "10.0.0.1", IntervalSec: minIntervalSec}); err != nil {
		t.Fatal(err)
	}
	defer m.Stop()
	start := time.Now()
	waitFor(t, func() bool { return rounds.Load() >= 2 })
	// Each ping takes 1.5 s; the interval 2 s: round two starts 2 s after round one, not 3.5 s.
	if d := time.Since(start); d > 3500*time.Millisecond {
		t.Errorf("second round after %v: the ping time was added to the interval", d)
	}
}

type slowPinger struct {
	*fakePinger
	rounds *atomic.Int32
}

func (s slowPinger) Ping(a netip.Addr, d time.Duration) Reply {
	s.rounds.Add(1)
	time.Sleep(1500 * time.Millisecond)
	return s.fakePinger.Ping(a, d)
}

// The totals of an update count every change, also beyond the 50 listed ones.
func TestChangeTotalsAreComplete(t *testing.T) {
	f := &fakePinger{up: map[string]bool{}}
	u := &updates{}
	m := testMonitor(f, u)
	if _, err := m.Start(Config{Spec: "10.0.0.1-80", IntervalSec: minIntervalSec, TimeoutMs: minTimeoutMs}); err != nil {
		t.Fatal(err)
	}
	defer m.Stop()
	waitFor(t, func() bool { return m.State().Round >= 1 && !anyUnpinged(m.State()) })
	for i := 1; i <= 80; i++ {
		f.set(netip.AddrFrom4([4]byte{10, 0, 0, byte(i)}).String(), true)
	}
	waitFor(t, func() bool {
		up := 0
		for _, x := range u.all() {
			up += x.CameUp
		}
		return up == 80
	})
}

func anyUnpinged(st State) bool {
	for _, h := range st.Hosts {
		if !h.Pinged {
			return true
		}
	}
	return false
}

func TestZonedIPv6IsRefused(t *testing.T) {
	if _, err := Parse("fe80::1%12"); err == nil || !strings.Contains(err.Error(), "Zone") {
		t.Errorf("zoned address: %v", err)
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not reached")
}
