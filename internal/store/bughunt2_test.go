package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// A folder key must not lock a session out of its own password: with a
// password it stays "auto" (key first, then the password).
func TestInheritedKeyKeepsOwnPassword(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "s.json"), xorProtector{})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := st.SaveFolder(Folder{Name: "Werk"})
	if _, err := st.SaveFolderDefaults(f.ID, FolderDefaults{KeyPath: "C:/k"}, nil); err != nil {
		t.Fatal(err)
	}
	withPw, _ := st.SaveSession(Session{Name: "sw1", Host: "a", User: "admin", FolderID: f.ID})
	if err := st.SetPassword(withPw.ID, "geheim"); err != nil {
		t.Fatal(err)
	}
	keyOnly, _ := st.SaveSession(Session{Name: "sw2", Host: "b", User: "admin", FolderID: f.ID})

	got, _ := st.ConnectSession(withPw.ID)
	if got.KeyPath != "C:/k" || (got.Auth != AuthAuto && got.Auth != "") {
		t.Errorf("own password must stay usable: auth %q key %q", got.Auth, got.KeyPath)
	}
	if p, _ := st.Password(withPw.ID); p != "geheim" {
		t.Errorf("password = %q", p)
	}
	if got, _ := st.ConnectSession(keyOnly.ID); got.Auth != AuthKey {
		t.Errorf("without a password the folder key is used alone: %q", got.Auth)
	}
}

// Fields older versions do not know make the file version 2, so they
// refuse it instead of dropping NoInherit, tags or start commands on save.
func TestNewSessionFieldsNeedVersion2(t *testing.T) {
	version := func(path string) int {
		raw, _ := os.ReadFile(path)
		var v struct{ Version int }
		_ = json.Unmarshal(raw, &v)
		return v.Version
	}
	for name, s := range map[string]Session{
		"noInherit": {Name: "a", Host: "a", NoInherit: true},
		"tags":      {Name: "a", Host: "a", Tags: []string{"lab"}},
		"start":     {Name: "a", Host: "a", StartCommand: "terminal length 0"},
		"telnet":    {Name: "a", Protocol: ProtocolTelnet, Host: "a"},
	} {
		path := filepath.Join(t.TempDir(), "s.json")
		st, err := Open(path, xorProtector{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.SaveSession(s); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if v := version(path); v != 2 {
			t.Errorf("%s: version %d, want 2", name, v)
		}
	}
	path := filepath.Join(t.TempDir(), "s.json")
	st, _ := Open(path, xorProtector{})
	_, _ = st.SaveSession(Session{Name: "plain", Host: "p"})
	if v := version(path); v != 1 {
		t.Errorf("a plain file stays version 1 for older versions: %d", v)
	}
}
