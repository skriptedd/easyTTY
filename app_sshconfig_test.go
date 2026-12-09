package main

import (
	"os"
	"path/filepath"
	"testing"

	"easytty/internal/store"
)

func TestImportSSHConfigLinksJumpHosts(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "sessions.json"), plainProtector{})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{store: st, settingsPath: filepath.Join(dir, "settings.json"), home: dir}
	if r, err := a.ImportSSHConfig(""); err != nil || !r.NotFound {
		t.Fatalf("no config: %+v %v", r, err)
	}
	cfg := "Host bastion\n  HostName jump.example\n  User ops\n\nHost sw1\n  HostName 10.0.0.1\n  ProxyJump bastion\n"
	_ = os.MkdirAll(filepath.Join(dir, ".ssh"), 0o700)
	if err := os.WriteFile(filepath.Join(dir, ".ssh", "config"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := a.ImportSSHConfig("")
	if err != nil || r.Imported != 2 || r.Linked != 1 {
		t.Fatalf("import: %+v %v", r, err)
	}
	ids := map[string]store.Session{}
	for _, s := range st.Tree().Sessions {
		ids[s.Name] = s
	}
	if ids["sw1"].JumpID != ids["bastion"].ID || ids["sw1"].Host != "10.0.0.1" {
		t.Errorf("sw1: %+v", ids["sw1"])
	}
	if r, _ := a.ImportSSHConfig(""); r.Imported != 0 {
		t.Errorf("a second import must not double the sessions: %+v", r)
	}
}
