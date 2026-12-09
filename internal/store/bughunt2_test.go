package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

// The enable password is stored encrypted, shown only as a flag, removed
// with its session and makes the file version 2.
func TestEnablePassword(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.json")
	st, err := Open(path, xorProtector{})
	if err != nil {
		t.Fatal(err)
	}
	s, _ := st.SaveSession(Session{Name: "sw1", Host: "10.0.0.1"})
	if err := st.SetEnablePassword(s.ID, "geheim"); err != nil {
		t.Fatal(err)
	}
	if p, _ := st.EnablePassword(s.ID); p != "geheim" {
		t.Errorf("enable = %q", p)
	}
	if got, _ := st.Session(s.ID); !got.HasEnable || got.HasPassword {
		t.Errorf("flags: enable %v password %v", got.HasEnable, got.HasPassword)
	}
	if p, _ := st.Password(s.ID); p != "" {
		t.Errorf("the enable password must not count as login password: %q", p)
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), "geheim") {
		t.Error("enable password stored in clear")
	}
	var v struct{ Version int }
	_ = json.Unmarshal(raw, &v)
	if v.Version != 2 {
		t.Errorf("version %d, want 2", v.Version)
	}
	if err := st.DeleteSession(s.ID); err != nil {
		t.Fatal(err)
	}
	raw, _ = os.ReadFile(path)
	if strings.Contains(string(raw), "enable:") {
		t.Error("enable secret left behind after the session was deleted")
	}
}
