package store

import (
	"path/filepath"
	"testing"
)

func TestGroupOfPrefersSetGroupThenMatchThenProtocol(t *testing.T) {
	groups := DefaultDeviceGroups()
	cases := []struct {
		name string
		s    Session
		want string
	}{
		{"set group wins over match", Session{Name: "sw01", Group: "router"}, "router"},
		{"name prefix", Session{Name: "SW01-Halle3"}, "switch"},
		{"word in name", Session{Name: "core-sw1"}, "switch"},
		{"host matches", Session{Name: "10.0.0.1 Halle", Host: "fw-01.lab"}, "firewall"},
		{"console server prefix", Session{Name: "con1-cda-r12"}, "console"},
		{"switch prefix is", Session{Name: "is02-ntr-000 P3"}, "switch"},
		{"serial falls back to protocol", Session{Name: "Konsole COM6", Protocol: ProtocolSerial}, ProtocolSerial},
		{"empty protocol is ssh", Session{Name: "10.1.2.3"}, ProtocolSSH},
		{"unknown set group falls back", Session{Name: "x", Group: "gone", Protocol: ProtocolRDP}, ProtocolRDP},
		{"local shell", Session{Name: "PowerShell", Protocol: ProtocolLocal}, ProtocolLocal},
	}
	for _, c := range cases {
		if got := GroupOf(c.s, groups).ID; got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestCleanDeviceGroups(t *testing.T) {
	if got := cleanDeviceGroups(nil); len(got) != len(DefaultDeviceGroups()) {
		t.Fatalf("nil should give the defaults, got %d", len(got))
	}
	in := []DeviceGroup{
		{ID: "Lab", Name: " Labor ", Color: "#ABCDEF", Match: " LAB,, lab , x"},
		{ID: "lab", Name: "doppelt", Color: "#000000"},
		{ID: "bad id!", Name: "x", Color: "#000000"},
		{ID: "noname", Name: "  ", Color: "#000000"},
		{ID: "nocolor", Name: "Ohne", Color: "red"},
		{ID: "ssh", Name: "SSH", Color: "#112233", Match: "ssh"},
	}
	got := cleanDeviceGroups(in)
	if got[0] != (DeviceGroup{ID: "lab", Name: "Labor", Color: "#abcdef", Match: "lab, x"}) {
		t.Errorf("first group: %+v", got[0])
	}
	if len(got) != 3+3 { // lab, nocolor, ssh + serial, rdp, local appended
		t.Fatalf("got %d groups: %+v", len(got), got)
	}
	if got[1].Color != "#8a94a6" {
		t.Errorf("invalid colour not replaced: %q", got[1].Color)
	}
	if got[2].Color != "#112233" || got[2].Match != "" {
		t.Errorf("protocol group keeps colour, loses match: %+v", got[2])
	}
	for _, id := range []string{ProtocolSerial, ProtocolRDP, ProtocolLocal} {
		found := false
		for _, g := range got {
			found = found || g.ID == id
		}
		if !found {
			t.Errorf("protocol group %q missing", id)
		}
	}
}

func TestSettingGroupClearsOldColour(t *testing.T) {
	s := Session{Name: "a", Host: "h", Color: "#ff0000", Group: " Switch "}.Normalize()
	if s.Group != "switch" || s.Color != "" {
		t.Errorf("got group %q colour %q", s.Group, s.Color)
	}
	g := "router"
	p := SessionPatch{Group: &g}.apply(Session{Name: "a", Host: "h", Color: "#ff0000"})
	if p.Group != "router" || p.Color != "" {
		t.Errorf("patch: group %q colour %q", p.Group, p.Color)
	}
}

func TestTurningSessionLocalDropsPassword(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "s.json"), xorProtector{})
	if err != nil {
		t.Fatal(err)
	}
	s, err := st.SaveSession(Session{Name: "a", Host: "h"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetPassword(s.ID, "geheim"); err != nil {
		t.Fatal(err)
	}
	s.Protocol = ProtocolLocal
	got, err := st.SaveSession(s)
	if err != nil {
		t.Fatal(err)
	}
	if got.HasPassword {
		t.Error("local session kept the SSH password")
	}
}
