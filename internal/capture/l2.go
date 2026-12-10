package capture

import (
	"fmt"
	"strings"
)

// Neighbor is a device announcing itself on the port (LLDP or CDP).
type Neighbor struct {
	Proto      string `json:"proto"`
	Device     string `json:"device"`
	Port       string `json:"port"`
	PortDesc   string `json:"portDesc,omitempty"`
	Platform   string `json:"platform,omitempty"`
	Software   string `json:"software,omitempty"`
	MgmtIP     string `json:"mgmtIp,omitempty"`
	NativeVLAN int    `json:"nativeVlan,omitempty"`
	VoiceVLAN  int    `json:"voiceVlan,omitempty"`
	Caps       string `json:"caps,omitempty"`
	VTPDomain  string `json:"vtpDomain,omitempty"`
	Duplex     string `json:"duplex,omitempty"`
	MAC        string `json:"mac"`
	Seen       int    `json:"seen"`
}

var lldpCaps = []string{"Sonstiges", "Repeater", "Bridge", "WLAN-AP", "Router", "Telefon", "Kabelmodem", "Endgerät"}
var cdpCaps = []string{"Router", "Bridge", "Source-Route-Bridge", "Switch", "Host", "IGMP", "Repeater", "Telefon"}

func capsText(bits uint32, names []string) string {
	var out []string
	for i, n := range names {
		if bits&(1<<i) != 0 {
			out = append(out, n)
		}
	}
	return strings.Join(out, ", ")
}

// firstLine keeps long software strings to their first line.
func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	return clip(s, 160)
}

// clip makes text from the wire safe to show: no control characters, valid
// UTF-8, bounded length.
func clip(s string, n int) string {
	s = strings.ToValidUTF8(strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s), "?")
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// --- LLDP ---

func (d *dec) lldp(b []byte) {
	d.protos |= pLLDP
	n := &Neighbor{Proto: "LLDP", MAC: macStr(d.srcMAC)}
	var chassis string
	for len(b) >= 2 {
		h := be16(b)
		t, l := int(h>>9), int(h&0x1ff)
		if t == 0 || 2+l > len(b) {
			break
		}
		v := b[2 : 2+l]
		b = b[2+l:]
		switch t {
		case 1:
			chassis = lldpID(v, 4)
		case 3:
			d.lldpBye = len(v) == 2 && be16(v) == 0
		case 2:
			n.Port = lldpID(v, 3)
		case 4:
			n.PortDesc = clip(string(v), 120)
		case 5:
			n.Device = clip(string(v), 120)
		case 6:
			n.Software = firstLine(string(v))
		case 7:
			if len(v) >= 4 {
				n.Caps = capsText(uint32(be16(v[2:])), lldpCaps)
			}
		case 8:
			if len(v) >= 6 && v[1] == 1 && int(v[0]) >= 5 {
				n.MgmtIP = ip4(v[2:]).String()
			}
		case 127:
			lldpOrg(n, v)
		}
	}
	if n.Device == "" {
		n.Device = chassis
	}
	d.neighbor = n
	d.set("LLDP", fmt.Sprintf("%s, Port %s", n.Device, n.Port))
	d.add("LLDP: Gerät %q, Port %q, Beschreibung %q, Mgmt %s, VLAN %d, Voice-VLAN %d", n.Device, n.Port, n.PortDesc, n.MgmtIP, n.NativeVLAN, n.VoiceVLAN)
}

// lldpID reads a chassis or port ID: a MAC address for subtype macSub,
// an IPv4 address for subtype 5, text otherwise.
func lldpID(v []byte, macSub byte) string {
	if len(v) < 2 {
		return ""
	}
	if v[0] == macSub && len(v) == 7 {
		return macStr(mac6(v[1:]))
	}
	if v[0] == 5 && len(v) >= 6 && v[1] == 1 {
		return ip4(v[2:]).String()
	}
	return clip(string(v[1:]), 120)
}

func lldpOrg(n *Neighbor, v []byte) {
	if len(v) < 4 {
		return
	}
	oui, sub := uint32(v[0])<<16|uint32(v[1])<<8|uint32(v[2]), v[3]
	switch {
	case oui == 0x0080c2 && sub == 1 && len(v) >= 6: // 802.1 port VLAN ID
		n.NativeVLAN = int(be16(v[4:]))
	case oui == 0x0012bb && sub == 2 && len(v) >= 8 && v[4] == 1: // LLDP-MED network policy, voice
		p := uint32(v[5])<<16 | uint32(v[6])<<8 | uint32(v[7])
		n.VoiceVLAN = int(p >> 9 & 0x0fff)
	}
}

// --- CDP ---

func (d *dec) cdp(b []byte) {
	d.protos |= pCDP
	d.name = "CDP"
	if len(b) < 4 {
		return
	}
	n := &Neighbor{Proto: "CDP", MAC: macStr(d.srcMAC)}
	for b = b[4:]; len(b) >= 4; {
		t, l := be16(b), int(be16(b[2:]))
		if l < 4 || l > len(b) {
			break
		}
		v := b[4:l]
		b = b[l:]
		switch t {
		case 0x01:
			n.Device = clip(string(v), 120)
		case 0x02, 0x16:
			if ip := cdpAddr(v); ip != "" && (n.MgmtIP == "" || t == 0x16) {
				n.MgmtIP = ip
			}
		case 0x03:
			n.Port = clip(string(v), 120)
		case 0x04:
			if len(v) >= 4 {
				n.Caps = capsText(be32(v), cdpCaps)
			}
		case 0x05:
			n.Software = firstLine(string(v))
		case 0x06:
			n.Platform = clip(string(v), 120)
		case 0x09:
			n.VTPDomain = clip(string(v), 64)
		case 0x0a:
			if len(v) >= 2 {
				n.NativeVLAN = int(be16(v))
			}
		case 0x0b:
			if len(v) >= 1 {
				n.Duplex = map[byte]string{0: "halb", 1: "voll"}[v[0]]
			}
		case 0x0e:
			if len(v) >= 3 {
				n.VoiceVLAN = int(be16(v[1:]))
			}
		}
	}
	d.neighbor = n
	d.info = fmt.Sprintf("%s, Port %s", n.Device, n.Port)
	d.add("CDP: Gerät %q, Port %q, Plattform %q, Mgmt %s, Native-VLAN %d, Voice-VLAN %d", n.Device, n.Port, n.Platform, n.MgmtIP, n.NativeVLAN, n.VoiceVLAN)
}

// cdpAddr returns the first IPv4 address of a CDP address list.
func cdpAddr(v []byte) string {
	if len(v) < 4 {
		return ""
	}
	count := int(be32(v))
	v = v[4:]
	for i := 0; i < count && i < 16 && len(v) >= 2; i++ {
		pl := int(v[1])
		if 2+pl+2 > len(v) {
			return ""
		}
		isIP := pl == 1 && v[2] == 0xcc
		al := int(be16(v[2+pl:]))
		a := v[4+pl:]
		if al > len(a) {
			return ""
		}
		if isIP && al == 4 {
			return ip4(a).String()
		}
		v = a[al:]
	}
	return ""
}

// --- spanning tree ---

type bpdu struct {
	tcn, tc          bool
	version          string
	vlan             int
	rootPrio, brPrio int
	root, bridge     string
	cost             uint32
}

var stpVersions = map[byte]string{0: "STP", 2: "RSTP", 3: "MSTP"}

func bridgeID(b []byte) (int, string) { return int(be16(b)), macStr(mac6(b[2:])) }

func (d *dec) stp(b []byte, pvst bool) {
	d.protos |= pSTP
	d.name = "STP"
	if len(b) < 4 || be16(b) != 0 {
		return
	}
	s := &bpdu{version: stpVersions[b[2]]}
	if s.version == "" {
		s.version = fmt.Sprintf("STP Version %d", b[2])
	}
	if pvst {
		s.version = "PVST+ " + s.version
	}
	d.bpdu = s
	d.name = s.version
	if b[3] == 0x80 {
		s.tcn = true
		d.info = "Topologie-Änderung gemeldet (TCN)"
		d.add("STP: %s", d.info)
		return
	}
	if len(b) < 35 {
		return
	}
	s.tc = b[4]&1 != 0
	s.rootPrio, s.root = bridgeID(b[5:])
	s.cost = be32(b[13:])
	s.brPrio, s.bridge = bridgeID(b[17:])
	if pvst {
		s.vlan = s.brPrio & 0x0fff // extended system ID
	}
	d.info = fmt.Sprintf("Root %d/%s, Kosten %d, Bridge %d/%s", s.rootPrio, s.root, s.cost, s.brPrio, s.bridge)
	if s.tc {
		d.info += ", Topologie-Änderung"
	}
	d.add("%s: Root %d %s, Pfadkosten %d, Bridge %d %s, Port 0x%04x", s.version, s.rootPrio, s.root, s.cost, s.brPrio, s.bridge, be16(b[25:]))
}
