package store

import (
	"path/filepath"
	"strings"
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
		{ID: "Lab", Name: " Labor ", Color: "#ABCDEF", Icon: "printer", Match: " LAB,, lab , x"},
		{ID: "lab", Name: "doppelt"},
		{ID: "bad id!", Name: "x"},
		{ID: "noname", Name: "  "},
		{ID: "switch", Name: "Switch", Color: "#4fb3ff"}, // stored before icons existed
		{ID: "ssh", Name: "SSH", Color: "#8a94a6", Icon: "switch", Match: "ssh"},
		{ID: "serial", Name: "Seriell", Color: "#123456"},
		{ID: "rdp", Name: "RDP", Color: "kaputt"},
	}
	got := cleanDeviceGroups(in)
	if got[0] != (DeviceGroup{ID: "lab", Name: "Labor", Icon: "printer", Match: "lab, x"}) {
		t.Errorf("device type keeps its icon, loses the colour: %+v", got[0])
	}
	if got[1].Icon != "switch" || got[1].Color != "" {
		t.Errorf("old switch group gets its icon: %+v", got[1])
	}
	if got[2] != (DeviceGroup{ID: "ssh", Name: "SSH", Color: "#4fb3ff"}) {
		t.Errorf("old grey SSH default moves to the new colour, no icon or match: %+v", got[2])
	}
	if got[3].Color != "#123456" {
		t.Errorf("a colour chosen by hand stays: %+v", got[3])
	}
	if got[4].Color != "#a68bff" {
		t.Errorf("broken colour falls back to the default: %+v", got[4])
	}
	if len(got) != 7 || got[5].ID != ProtocolLocal || got[6].ID != ProtocolTelnet {
		t.Fatalf("missing protocol group not appended: %+v", got)
	}
}

func TestDefaultsHaveNoGreyOrGreen(t *testing.T) {
	for _, g := range DefaultDeviceGroups() {
		if IsProtocolGroup(g.ID) && (g.Color == "#8a94a6" || g.Color == "#3ccf91" || g.Color == "") {
			t.Errorf("%s: colour %q", g.ID, g.Color)
		}
		if !IsProtocolGroup(g.ID) && (g.Color != "" || !validIcon(g.Icon)) {
			t.Errorf("%s: device type needs an icon and no colour: %+v", g.ID, g)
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

func TestCleanTags(t *testing.T) {
	got := CleanTags([]string{" #prod ", "Prod", "", "halle 3", "a,b", "##x"})
	want := []string{"prod", "halle-3", "a-b", "x"}
	if len(got) != len(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	if CleanTags(nil) != nil || CleanTags([]string{" "}) != nil {
		t.Error("no tags must stay nil")
	}
	many := make([]string, 30)
	for i := range many {
		many[i] = string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	if n := len(CleanTags(many)); n != maxTags {
		t.Errorf("capped at %d, got %d", maxTags, n)
	}
}

func TestPatchAddsAndRemovesTags(t *testing.T) {
	p := SessionPatch{AddTags: []string{"cisco", "PROD"}, RemoveTags: []string{"alt"}}
	got := p.apply(Session{Name: "a", Host: "h", Tags: []string{"prod", "ALT", "halle3"}}).Tags
	want := "prod,halle3,cisco"
	if s := strings.Join(got, ","); s != want {
		t.Errorf("got %q, want %q", s, want)
	}
	if (SessionPatch{AddTags: []string{" "}}).empty() != true {
		t.Error("a patch with only blank tags is empty")
	}
}
