package capture

import (
	"fmt"
	"net/netip"
	"strings"
)

// --- DHCP ---

type dhcpMsg struct {
	typ          byte
	server       netip.Addr // option 54, else the sender
	yiaddr       netip.Addr
	client       [6]byte
	mask         netip.Addr
	routers, dns []netip.Addr
	domain       string
	lease        uint32
	tftp         string
}

var dhcpTypes = map[byte]string{1: "Discover", 2: "Offer", 3: "Request", 4: "Decline", 5: "ACK", 6: "NAK", 7: "Release", 8: "Inform"}

func ipList(v []byte) []netip.Addr {
	var out []netip.Addr
	for ; len(v) >= 4 && len(out) < 8; v = v[4:] {
		out = append(out, ip4(v))
	}
	return out
}

func (d *dec) dhcpPacket(b []byte) {
	d.protos |= pDHCP
	d.name = "DHCP"
	if len(b) < 240 || be32(b[236:]) != 0x63825363 {
		return
	}
	m := &dhcpMsg{yiaddr: ip4(b[16:]), client: mac6(b[28:]), server: d.srcIP}
	for o := b[240:]; len(o) >= 1; {
		code := o[0]
		if code == 255 {
			break
		}
		if code == 0 {
			o = o[1:]
			continue
		}
		if len(o) < 2 || 2+int(o[1]) > len(o) {
			break
		}
		v := o[2 : 2+int(o[1])]
		o = o[2+int(o[1]):]
		m.option(code, v)
	}
	d.dhcp = m
	if m.typ == 6 {
		d.protos |= pNAK
	}
	t := dhcpTypes[m.typ]
	if t == "" {
		t = fmt.Sprintf("Typ %d", m.typ)
	}
	switch m.typ {
	case 2, 5:
		d.info = fmt.Sprintf("%s: %s für %s von %s", t, m.yiaddr, macStr(m.client), m.server)
	case 6:
		d.info = fmt.Sprintf("NAK von %s für %s", m.server, macStr(m.client))
	default:
		d.info = fmt.Sprintf("%s von %s", t, macStr(m.client))
	}
	d.add("DHCP: %s, Router %v, Maske %v, DNS %v, Domäne %q, Lease %ds", d.info, m.routers, m.mask, m.dns, m.domain, m.lease)
}

func (m *dhcpMsg) option(code byte, v []byte) {
	switch code {
	case 53:
		if len(v) == 1 {
			m.typ = v[0]
		}
	case 54:
		if len(v) == 4 {
			m.server = ip4(v)
		}
	case 1:
		if len(v) == 4 {
			m.mask = ip4(v)
		}
	case 3:
		m.routers = ipList(v)
	case 6:
		m.dns = ipList(v)
	case 15:
		m.domain = clip(string(v), 80)
	case 51:
		if len(v) == 4 {
			m.lease = be32(v)
		}
	case 66:
		m.tftp = clip(string(v), 80)
	case 150:
		if l := ipList(v); len(l) > 0 {
			m.tftp = l[0].String()
		}
	}
}

// --- first-hop redundancy ---

// Gateway is an HSRP or VRRP speaker: who holds the virtual gateway address.
type Gateway struct {
	Proto     string `json:"proto"`
	Group     int    `json:"group"`
	VirtualIP string `json:"virtualIp"`
	Priority  int    `json:"priority"`
	State     string `json:"state"`
	Source    string `json:"source"`
	Seen      int    `json:"seen"`
}

var hsrpStates = map[byte]string{0: "Initial", 1: "Learn", 2: "Listen", 4: "Speak", 8: "Standby", 16: "Active"}

func (d *dec) hsrp(b []byte) {
	d.protos |= pHSRP
	d.name = "HSRP"
	g := &Gateway{Proto: "HSRP", Source: d.srcIP.String()}
	switch {
	case len(b) >= 20 && b[0] == 0: // version 1
		g.State, g.Priority, g.Group = hsrpStates[b[2]], int(b[5]), int(b[6])
		g.VirtualIP = ip4(b[16:]).String()
	case len(b) >= 42 && b[0] == 1 && b[1] >= 40 && b[2] == 2: // version 2: group state TLV
		v := b[2:]
		g.Proto = "HSRPv2"
		g.State, g.Group, g.Priority = hsrpStates[v[2]], int(be16(v[4:])), int(be32(v[12:]))
		if v[3] == 4 {
			g.VirtualIP = ip4(v[24:]).String()
		} else {
			g.VirtualIP = netip.AddrFrom16([16]byte(v[24:40])).String()
		}
	default:
		return
	}
	d.gateway = g
	d.name = g.Proto
	d.info = fmt.Sprintf("Gruppe %d, %s, Priorität %d, virtuelle IP %s", g.Group, g.State, g.Priority, g.VirtualIP)
	d.add("%s: %s", g.Proto, d.info)
}

func (d *dec) vrrp(b []byte) {
	d.protos |= pVRRP
	d.name = "VRRP"
	if len(b) < 12 || b[0]&0x0f != 1 {
		return
	}
	g := &Gateway{Proto: fmt.Sprintf("VRRPv%d", b[0]>>4), Group: int(b[1]), Priority: int(b[2]), State: "Master", Source: d.srcIP.String()}
	var ips []string
	if d.srcIP.Is4() {
		for i, v := 0, b[8:]; i < int(b[3]) && len(v) >= 4; i, v = i+1, v[4:] {
			ips = append(ips, ip4(v).String())
		}
	} else if len(b) >= 24 {
		ips = append(ips, netip.AddrFrom16([16]byte(b[8:24])).String())
	}
	g.VirtualIP = strings.Join(ips, ", ")
	d.gateway = g
	d.info = fmt.Sprintf("Gruppe %d, Priorität %d, virtuelle IP %s", g.Group, g.Priority, g.VirtualIP)
	d.add("%s: %s", g.Proto, d.info)
}
