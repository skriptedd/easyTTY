// Package ping sweeps a pool of addresses with ICMP echo: single IPs, ranges,
// CIDR networks and host names, once or again and again (to watch a reboot).
package ping

import (
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

// MaxTargets caps one pool: a /20 still fits, a typo like /8 does not.
const MaxTargets = 4096

// Target is one address to ping. Host is set for names, which are resolved
// when they are pinged; Addr is set for literal addresses.
type Target struct {
	Host string
	Addr netip.Addr
}

// Label is what the user typed for this target (the name or the address).
func (t Target) Label() string {
	if t.Host != "" {
		return t.Host
	}
	return t.Addr.String()
}

var hostname = regexp.MustCompile(`^[A-Za-z0-9_]([A-Za-z0-9_.-]{0,251}[A-Za-z0-9_])?$`)

// Parse reads a pool: entries separated by spaces, commas, semicolons or
// lines. An entry is an address (10.0.0.1, fe80::1), a range (10.0.0.1-50,
// 10.0.0.1-10.0.1.20), a wildcard (10.0.0.*), a network (10.0.0.0/24, without
// network and broadcast address) or a host name. Duplicates are dropped.
func Parse(spec string) ([]Target, error) {
	var out []Target
	seen := map[string]bool{}
	add := func(t Target) error {
		key := strings.ToLower(t.Label())
		if seen[key] {
			return nil
		}
		if len(out) >= MaxTargets {
			return fmt.Errorf("zu viele Adressen: höchstens %d auf einmal", MaxTargets)
		}
		seen[key] = true
		out = append(out, t)
		return nil
	}
	fields := strings.FieldsFunc(spec, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	})
	for _, f := range fields {
		if err := parseEntry(f, len(out), add); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, errors.New("keine Adressen angegeben")
	}
	return out, nil
}

func parseEntry(f string, have int, add func(Target) error) error {
	bad := fmt.Errorf("„%s“ ist keine Adresse, kein Bereich, kein Netz und kein Name", f)
	// fe80::1%12: the zone names a network card, which the ping cannot pick.
	if strings.Contains(f, "%") {
		return fmt.Errorf("„%s“: IPv6-Adressen mit Zone (%%…) gehen nicht, nimm eine globale Adresse", f)
	}
	switch {
	case strings.Contains(f, "/"):
		p, err := netip.ParsePrefix(f)
		if err != nil {
			return bad
		}
		return addPrefix(p.Masked(), f, have, add)
	case strings.HasSuffix(f, ".*"):
		p, err := netip.ParsePrefix(strings.TrimSuffix(f, "*") + "0/24")
		if err != nil || !p.Addr().Is4() || strings.Count(f, ".") != 3 {
			return bad
		}
		return addPrefix(p, f, have, add)
	}
	if a, err := netip.ParseAddr(f); err == nil {
		return add(Target{Addr: a.Unmap()})
	}
	if from, to, ok := strings.Cut(f, "-"); ok {
		if start, err := netip.ParseAddr(from); err == nil && start.Is4() {
			return addRange(start, to, f, have, add)
		}
	}
	if hostname.MatchString(f) && !allDigitsAndDots(f) {
		return add(Target{Host: f})
	}
	return bad
}

// allDigitsAndDots catches broken addresses like 10.0.0.300, which would
// otherwise pass as a host name.
func allDigitsAndDots(s string) bool {
	return strings.Trim(s, "0123456789.") == ""
}

func addPrefix(p netip.Prefix, f string, have int, add func(Target) error) error {
	if !p.Addr().Is4() {
		if p.Bits() < 120 {
			return fmt.Errorf("„%s“: IPv6-Netze sind zu groß zum Durchpingen, nimm einzelne Adressen oder höchstens /120", f)
		}
	}
	size := 1 << (p.Addr().BitLen() - p.Bits())
	if p.Addr().BitLen()-p.Bits() > 13 || have+size > MaxTargets+2 {
		return fmt.Errorf("„%s“ hat zu viele Adressen: höchstens %d auf einmal", f, MaxTargets)
	}
	first, last := p.Addr(), lastOf(p)
	if p.Addr().Is4() && p.Bits() <= 30 { // network and broadcast address answer nobody useful
		first, last = first.Next(), last.Prev()
	}
	for a := first; a.IsValid() && a.Compare(last) <= 0; a = a.Next() {
		if err := add(Target{Addr: a}); err != nil {
			return err
		}
	}
	return nil
}

func lastOf(p netip.Prefix) netip.Addr {
	b := p.Addr().AsSlice()
	for i := p.Bits(); i < len(b)*8; i++ {
		b[i/8] |= 1 << (7 - i%8)
	}
	a, _ := netip.AddrFromSlice(b)
	return a
}

// addRange expands "10.0.0.1-50" (last octet) and "10.0.0.1-10.0.1.20".
func addRange(start netip.Addr, to, f string, have int, add func(Target) error) error {
	var end netip.Addr
	if n, err := strconv.Atoi(to); err == nil && n >= 0 && n <= 255 {
		b := start.As4()
		b[3] = byte(n)
		end = netip.AddrFrom4(b)
	} else if a, err := netip.ParseAddr(to); err == nil && a.Is4() {
		end = a
	} else {
		return fmt.Errorf("„%s“: das Ende des Bereichs ist keine IPv4-Adresse und keine Zahl bis 255", f)
	}
	if end.Less(start) {
		return fmt.Errorf("„%s“: der Bereich läuft rückwärts", f)
	}
	b1, b2 := start.As4(), end.As4()
	n1 := uint32(b1[0])<<24 | uint32(b1[1])<<16 | uint32(b1[2])<<8 | uint32(b1[3])
	n2 := uint32(b2[0])<<24 | uint32(b2[1])<<16 | uint32(b2[2])<<8 | uint32(b2[3])
	if int(n2-n1)+1+have > MaxTargets {
		return fmt.Errorf("„%s“ hat zu viele Adressen: höchstens %d auf einmal", f, MaxTargets)
	}
	for a := start; a.IsValid() && a.Compare(end) <= 0; a = a.Next() {
		if err := add(Target{Addr: a}); err != nil {
			return err
		}
	}
	return nil
}

// Count is how many addresses spec stands for (the dialog shows it before a start).
func Count(spec string) (int, error) {
	t, err := Parse(spec)
	return len(t), err
}
