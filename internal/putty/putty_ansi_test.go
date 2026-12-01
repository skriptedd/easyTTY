package putty

import "testing"

func TestDecodeNameAnsi(t *testing.T) {
	for raw, want := range map[string]string{
		"B%FCro":       "Büro",     // PuTTY: ANSI code page bytes
		"Stra%DFe%201": "Straße 1", // ß and a space
		"B%C3%BCro":    "Büro",     // already UTF-8 stays as it is
		"sw01":         "sw01",     // nothing escaped
		"%80%20Kosten": "€ Kosten", // 0x80 is € in Windows-1252, not a control code
	} {
		if got := DecodeName(raw); got != want {
			t.Errorf("DecodeName(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestNetworkKeyIsNotTaken(t *testing.T) {
	s, ok := Convert("sw", Values{"Protocol": "ssh", "HostName": "10.0.0.1", "PublicKeyFile": `\\server\share\id_ed25519`})
	if !ok || s.KeyPath != "" || s.Notes == "" {
		t.Errorf("a key on a share must not be used: key %q notes %q", s.KeyPath, s.Notes)
	}
}
