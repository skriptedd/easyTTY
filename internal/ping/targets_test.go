package ping

import (
	"net"
	"strings"
	"testing"
)

func labels(t *testing.T, spec string) []string {
	t.Helper()
	ts, err := Parse(spec)
	if err != nil {
		t.Fatalf("Parse(%q): %v", spec, err)
	}
	out := make([]string, len(ts))
	for i, x := range ts {
		out[i] = x.Label()
	}
	return out
}

func TestParseForms(t *testing.T) {
	cases := map[string][]string{
		"10.0.0.1":                      {"10.0.0.1"},
		"10.0.0.1-3":                    {"10.0.0.1", "10.0.0.2", "10.0.0.3"},
		"10.0.0.254-10.0.1.1":           {"10.0.0.254", "10.0.0.255", "10.0.1.0", "10.0.1.1"},
		"10.0.0.0/30":                   {"10.0.0.1", "10.0.0.2"},
		"10.0.0.5/31":                   {"10.0.0.4", "10.0.0.5"},
		"10.0.0.7/32":                   {"10.0.0.7"},
		"core-sw1, 10.0.0.1;10.0.0.1\n": {"core-sw1", "10.0.0.1"},
		"fe80::1 ::1":                   {"fe80::1", "::1"},
		"CORE-sw1 core-SW1":             {"CORE-sw1"},
		"sw1.lab.example":               {"sw1.lab.example"},
	}
	for spec, want := range cases {
		got := labels(t, spec)
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("Parse(%q) = %v, want %v", spec, got, want)
		}
	}
}

func TestParseNetworks(t *testing.T) {
	if n := len(labels(t, "192.168.1.0/24")); n != 254 {
		t.Fatalf("/24 should give 254 hosts, got %d", n)
	}
	if n := len(labels(t, "192.168.1.*")); n != 254 {
		t.Fatalf("wildcard should give 254 hosts, got %d", n)
	}
	if n := len(labels(t, "192.168.1.77/24")); n != 254 {
		t.Fatalf("a host address with a mask means its network, got %d", n)
	}
	if n := len(labels(t, "10.0.0.0/20")); n != 4094 {
		t.Fatalf("/20 should fit, got %d", n)
	}
	if n := len(labels(t, "2001:db8::/126")); n != 4 {
		t.Fatalf("small IPv6 networks are allowed, got %d", n)
	}
}

func TestParseRejects(t *testing.T) {
	for _, spec := range []string{
		"", " , ;",
		"10.0.0.0/8",             // far too many
		"10.0.0.0/20 10.1.0.1-5", // over the cap together
		"2001:db8::/64",
		"10.0.0.50-10", // backwards
		"10.0.0.1-300", // not an octet
		"10.0.0.300",   // broken address
		"rm -rf",       // "-rf" alone is no name either
		"bad_name!",
		"10.0.*",
		"10.0.0.1/33",
	} {
		if _, err := Parse(spec); err == nil {
			t.Errorf("Parse(%q) should fail", spec)
		}
	}
}

func TestParseErrorNamesTheEntry(t *testing.T) {
	_, err := Parse("10.0.0.1 kaputt! 10.0.0.2")
	if err == nil || !strings.Contains(err.Error(), "kaputt!") {
		t.Fatalf("error should quote the bad entry, got %v", err)
	}
}

func TestSuggestNetwork(t *testing.T) {
	cases := []struct {
		ip   string
		ones int
		want string
	}{
		{"192.168.10.20", 24, "192.168.10.0/24"},
		{"10.20.30.40", 16, "10.20.30.0/24"}, // too wide: the /24 around the PC
		{"10.0.0.9", 28, "10.0.0.0/28"},
	}
	for _, c := range cases {
		p, ok := suggest(net.ParseIP(c.ip), c.ones)
		if !ok || p.String() != c.want {
			t.Errorf("suggest(%s/%d) = %v %v, want %s", c.ip, c.ones, p, ok, c.want)
		}
	}
	for _, ip := range []string{"169.254.1.1", "127.0.0.1", "fe80::1"} {
		if _, ok := suggest(net.ParseIP(ip), 16); ok {
			t.Errorf("%s should not be suggested", ip)
		}
	}
	if _, ok := suggest(net.ParseIP("10.0.0.1"), 32); ok {
		t.Error("a /32 (VPN) is no network to sweep")
	}
	_ = LocalNetworks() // must not panic on this machine
}
