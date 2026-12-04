package ping

import (
	"net"
	"net/netip"
)

// widestSuggestion keeps suggestions sweepable: a /16 on a NIC becomes the
// /24 around the PC's own address.
const widestSuggestion = 24

// Network is a pool suggestion: a network this PC sits in.
type Network struct {
	CIDR      string `json:"cidr"`
	Interface string `json:"interface"`
	IP        string `json:"ip"` // this PC's address in it
}

// LocalNetworks lists the IPv4 networks of interfaces that are up.
func LocalNetworks() []Network {
	out := []Network{}
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ones, _ := ipn.Mask.Size()
			if n, ok := suggest(ipn.IP, ones); ok {
				out = append(out, Network{CIDR: n.String(), Interface: ifc.Name, IP: ipn.IP.String()})
			}
		}
	}
	return out
}

// suggest turns an interface address into a pool: its network, at most a /24.
func suggest(ip net.IP, ones int) (netip.Prefix, bool) {
	a, ok := netip.AddrFromSlice(ip.To4())
	if !ok || ip.To4() == nil || a.IsLinkLocalUnicast() || a.IsLoopback() || ones >= 31 {
		return netip.Prefix{}, false
	}
	return netip.PrefixFrom(a, max(ones, widestSuggestion)).Masked(), true
}
