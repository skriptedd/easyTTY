package store

import (
	"regexp"
	"strings"
)

// DeviceGroup gives sessions of one kind of device (switch, router …) one
// colour. A session belongs to the group set on it; without one, to the first
// group whose Match fits its name or host; else to its protocol's group.
type DeviceGroup struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"` // #rrggbb
	// Match lists name beginnings, comma separated ("sw, is"): a session whose
	// name or host, or a word in it, starts with one of them joins the group.
	Match string `json:"match,omitempty"`
}

// Protocol groups: every session falls back to the one of its protocol, so
// each session has a colour. Their IDs are the protocol names.
var protocolGroups = []DeviceGroup{
	{ID: ProtocolSSH, Name: "SSH", Color: "#8a94a6"},
	{ID: ProtocolSerial, Name: "Seriell", Color: "#e8915a"},
	{ID: ProtocolRDP, Name: "Remotedesktop", Color: "#6fd3e0"},
	{ID: ProtocolLocal, Name: "Lokale Shell", Color: "#b0b8c4"},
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

// DefaultDeviceGroups are the groups of a fresh install.
func DefaultDeviceGroups() []DeviceGroup {
	dev := []DeviceGroup{
		{ID: "switch", Name: "Switch", Color: "#4fb3ff", Match: "sw, switch, is"},
		{ID: "router", Name: "Router", Color: "#f2b84b", Match: "rt, rtr, router, gw"},
		{ID: "firewall", Name: "Firewall", Color: "#ff5d6c", Match: "fw, firewall, asa, fgt"},
		{ID: "console", Name: "Konsolenserver", Color: "#a68bff", Match: "con, cs, ts, oob"},
		{ID: "ap", Name: "Access Point / WLAN", Color: "#3ccf91", Match: "ap, wlc"},
		{ID: "server", Name: "Server", Color: "#ff8ad8", Match: "srv, server, esx, vm"},
	}
	return append(dev, protocolGroups...)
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
		if !hexColor.MatchString(g.Color) {
			g.Color = "#8a94a6"
		}
		g.Color = strings.ToLower(g.Color)
		g.Match = cleanMatch(g.Match)
		if IsProtocolGroup(g.ID) {
			g.Match = "" // the protocol decides, not the name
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

// GroupOf returns the group a session belongs to (see DeviceGroup).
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
