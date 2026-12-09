package capture

import (
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// The filter is a list of words that must all match:
//
//	arp, dhcp, lldp, cdp, stp, tcp, udp, broadcast …   protocol
//	10.0.0.5, 10.0.0.0/24, aa:bb:cc:dd:ee:ff           address (source or destination)
//	host X, src X, dst X, mac X                         the same, explicit (src/dst: one side)
//	port 22, vlan 10                                    TCP/UDP port, VLAN tag
//	not X, !X, -X                                       anything but X
//	other text                                          appears in source, destination, protocol or info
type filter []term

type term struct {
	neg   bool
	match func(*row) bool
}

func (f filter) match(r *row) bool {
	for _, t := range f {
		if t.match(r) == t.neg {
			return false
		}
	}
	return true
}

// maxFilterTerms keeps a pasted novel from turning into a slow filter.
const maxFilterTerms = 32

var example = map[string]string{"host": "host 10.0.0.5", "src": "src 10.0.0.5", "dst": "dst 10.0.0.0/24",
	"mac": "mac aa:bb:cc:dd:ee:ff", "port": "port 22", "vlan": "vlan 10"}

func parseFilter(s string) (filter, error) {
	words := strings.Fields(strings.ToLower(s))
	var f filter
	neg := false
	for i := 0; i < len(words); i++ {
		w := words[i]
		if w == "not" || w == "!" || w == "nicht" {
			neg = !neg
			continue
		}
		if len(w) > 1 && (w[0] == '!' || w[0] == '-') {
			neg, w = !neg, w[1:]
		}
		var m func(*row) bool
		var err error
		if _, needs := example[w]; needs {
			if i+1 >= len(words) {
				return nil, fmt.Errorf("„%s“ braucht einen Wert, z. B. „%s“", w, example[w])
			}
			i++
			m, err = keyTerm(w, words[i])
		} else {
			m = wordTerm(w)
		}
		if err != nil {
			return nil, err
		}
		f = append(f, term{neg: neg, match: m})
		neg = false
		if len(f) > maxFilterTerms {
			return nil, fmt.Errorf("Höchstens %d Filterwörter", maxFilterTerms)
		}
	}
	return f, nil
}

func keyTerm(key, v string) (func(*row) bool, error) {
	switch key {
	case "port":
		return portTerm(v)
	case "vlan":
		return vlanTerm(v)
	}
	return addrTerm(v, key)
}

func wordTerm(w string) func(*row) bool {
	if p, ok := protoWords[w]; ok {
		return func(r *row) bool { return r.protos&p != 0 }
	}
	if m, err := addrTerm(w, "host"); err == nil {
		return m
	}
	return func(r *row) bool {
		p := &r.pkt
		return containsFold(p.Info, w) || containsFold(p.Proto, w) || containsFold(p.Src, w) || containsFold(p.Dst, w)
	}
}

func containsFold(s, lowerSub string) bool {
	return strings.Contains(strings.ToLower(s), lowerSub)
}

// addrTerm matches an IP, a network or a MAC address. side is host or mac
// (either direction), src or dst.
func addrTerm(v, side string) (func(*row) bool, error) {
	src, dst := side != "dst", side != "src"
	if side != "mac" {
		if ip, err := netip.ParseAddr(v); err == nil {
			return func(r *row) bool { return (src && r.srcIP == ip) || (dst && r.dstIP == ip) }, nil
		}
		if pfx, err := netip.ParsePrefix(v); err == nil {
			pfx = pfx.Masked()
			return func(r *row) bool { return (src && pfx.Contains(r.srcIP)) || (dst && pfx.Contains(r.dstIP)) }, nil
		}
	}
	if hw, err := net.ParseMAC(v); err == nil && len(hw) == 6 {
		m := [6]byte(hw)
		return func(r *row) bool { return r.hasMAC && ((src && r.smac == m) || (dst && r.dmac == m)) }, nil
	}
	return nil, fmt.Errorf("„%s“ ist keine IP-, Netz- oder MAC-Adresse", v)
}

func portTerm(v string) (func(*row) bool, error) {
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 || n > 65535 {
		return nil, fmt.Errorf("„%s“ ist kein Port (0–65535)", v)
	}
	p := uint16(n)
	return func(r *row) bool { return r.protos&(pTCP|pUDP) != 0 && (r.sport == p || r.dport == p) }, nil
}

func vlanTerm(v string) (func(*row) bool, error) {
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 || n > 4095 {
		return nil, fmt.Errorf("„%s“ ist kein VLAN (0–4095)", v)
	}
	return func(r *row) bool { return r.pkt.VLAN == n }, nil
}
