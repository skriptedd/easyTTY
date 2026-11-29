package store

import (
	"regexp"
	"strings"
)

// DeviceGroup is either a device type (switch, router …), shown as an icon,
// or a protocol (SSH, serial, RDP, local), which alone gives the colour.
// A session's device type is the one set on it; without one, the first type
// whose Match fits its name or host; else none (the protocol's icon shows).
type DeviceGroup struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color,omitempty"` // #rrggbb, protocol groups only
	Icon  string `json:"icon,omitempty"`  // one of DeviceIcons, device types only
	// Match lists name beginnings, comma separated ("sw, is"): a session whose
	// name or host, or a word in it, starts with one of them has this type.
	Match string `json:"match,omitempty"`
}

// DeviceIcons are the icons a device type may use (drawn by the UI).
var DeviceIcons = []string{"switch", "router", "firewall", "console", "ap", "server", "pc", "printer", "device"}

// Protocol groups: the colour of every session comes from its protocol.
// No grey or green: grey reads as "inactive", green as the online dot.
var protocolGroups = []DeviceGroup{
	{ID: ProtocolSSH, Name: "SSH", Color: "#4fb3ff"},
	{ID: ProtocolSerial, Name: "Seriell", Color: "#ff9f43"},
	{ID: ProtocolRDP, Name: "Remotedesktop", Color: "#a68bff"},
	{ID: ProtocolLocal, Name: "Lokale Shell", Color: "#ff8ad8"},
	{ID: ProtocolTelnet, Name: "Telnet", Color: "#ffd166"},
}

// oldProtocolColors were the defaults of 0.3.12; still stored, they move to
// the new defaults (a colour changed by hand stays).
var oldProtocolColors = map[string]string{
	ProtocolSSH: "#8a94a6", ProtocolSerial: "#e8915a", ProtocolRDP: "#6fd3e0", ProtocolLocal: "#b0b8c4",
}

// IsProtocolGroup reports whether id names a protocol group (not deletable).
func IsProtocolGroup(id string) bool {
	for _, g := range protocolGroups {
		if g.ID == id {
			return true
		}
	}
	return false
}

// DefaultDeviceGroups are the device types and protocols of a fresh install.
func DefaultDeviceGroups() []DeviceGroup {
	dev := []DeviceGroup{
		{ID: "switch", Name: "Switch", Icon: "switch", Match: "sw, switch, is"},
		{ID: "router", Name: "Router", Icon: "router", Match: "rt, rtr, router, gw"},
		{ID: "firewall", Name: "Firewall", Icon: "firewall", Match: "fw, firewall, asa, fgt"},
		{ID: "console", Name: "Konsolenserver", Icon: "console", Match: "con, cs, oob"},
		{ID: "ap", Name: "Access Point / WLAN", Icon: "ap", Match: "ap, wlc"},
		{ID: "server", Name: "Server", Icon: "server", Match: "srv, server, esx, vm"},
	}
	return append(dev, protocolGroups...)
}

// defaultIcon: the icon of a type stored before icons existed.
func defaultIcon(id string) string {
	for _, ic := range DeviceIcons {
		if ic == id {
			return ic
		}
	}
	return "device"
}

func validIcon(ic string) bool {
	for _, x := range DeviceIcons {
		if x == ic {
			return true
		}
	}
	return false
}

const (
	maxDeviceGroups = 50
	maxGroupName    = 40  // runes
	maxGroupMatch   = 200 // bytes
)

var (
	hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	groupID  = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)
)

// cleanDeviceGroups drops broken and duplicate entries and makes sure every
// protocol group exists (appended with its default colour if missing).
// nil means "never set": the defaults.
func cleanDeviceGroups(in []DeviceGroup) []DeviceGroup {
	if in == nil {
		return DefaultDeviceGroups()
	}
	seen := map[string]bool{}
	out := make([]DeviceGroup, 0, len(in)+len(protocolGroups))
	for _, g := range in {
		g.ID = strings.ToLower(strings.TrimSpace(g.ID))
		if !groupID.MatchString(g.ID) || seen[g.ID] || len(out) >= maxDeviceGroups {
			continue
		}
		g.Name = clip(strings.TrimSpace(g.Name), maxGroupName)
		if g.Name == "" {
			continue
		}
		g.Color = strings.ToLower(g.Color)
		if IsProtocolGroup(g.ID) {
			if !hexColor.MatchString(g.Color) || g.Color == oldProtocolColors[g.ID] {
				g.Color = protocolColor(g.ID)
			}
			g.Icon, g.Match = "", "" // the protocol decides, not the name
		} else {
			if !validIcon(g.Icon) {
				g.Icon = defaultIcon(g.ID)
			}
			g.Color = "" // device types have no colour of their own
			g.Match = cleanMatch(g.Match)
		}
		seen[g.ID] = true
		out = append(out, g)
	}
	for _, p := range protocolGroups {
		if !seen[p.ID] {
			out = append(out, p)
		}
	}
	return out
}

func protocolColor(id string) string {
	for _, p := range protocolGroups {
		if p.ID == id {
			return p.Color
		}
	}
	return protocolGroups[0].Color
}

// cleanMatch normalises "SW,  is ,," to "sw, is".
func cleanMatch(m string) string {
	var parts []string
	seen := map[string]bool{}
	for _, p := range strings.Split(m, ",") {
		p = strings.ToLower(strings.TrimSpace(p))
		if p != "" && !seen[p] {
			seen[p] = true
			parts = append(parts, p)
		}
	}
	out := strings.Join(parts, ", ")
	if len(out) > maxGroupMatch {
		out = out[:strings.LastIndex(out[:maxGroupMatch], ",")+1]
		out = strings.TrimSuffix(out, ",")
	}
	return out
}

// clip shortens s to at most n runes.
func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

var wordSplit = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// matchesGroup reports whether a name or host belongs to a group by its Match list.
func matchesGroup(g DeviceGroup, texts ...string) bool {
	if g.Match == "" {
		return false
	}
	for _, t := range texts {
		t = strings.ToLower(t)
		if t == "" {
			continue
		}
		words := append([]string{t}, wordSplit.Split(t, -1)...)
		for _, m := range strings.Split(g.Match, ",") {
			m = strings.TrimSpace(m)
			for _, w := range words {
				if m != "" && strings.HasPrefix(w, m) {
					return true
				}
			}
		}
	}
	return false
}

// GroupOf returns the device type of a session, or its protocol group when
// it has none (see DeviceGroup).
func GroupOf(s Session, groups []DeviceGroup) DeviceGroup {
	byID := func(id string) (DeviceGroup, bool) {
		for _, g := range groups {
			if g.ID == id {
				return g, true
			}
		}
		return DeviceGroup{}, false
	}
	if g, ok := byID(s.Group); ok && s.Group != "" {
		return g
	}
	for _, g := range groups {
		if !IsProtocolGroup(g.ID) && matchesGroup(g, s.Name, s.Host) {
			return g
		}
	}
	proto := s.Protocol
	if proto == "" {
		proto = ProtocolSSH
	}
	if g, ok := byID(proto); ok {
		return g
	}
	return protocolGroups[0]
}
