package main

import (
	"os"
	"path/filepath"
	"testing"

	"easytty/internal/automation"
)

func TestLatestBackupOfOneSession(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{
		"sw1_2026-12-01_020000.cfg", "sw1_2026-12-05_020000.cfg", "sw1_2026-12-05_020000 (1).cfg",
		"sw1_halle3_2026-12-09_020000.cfg", // another session whose name starts the same
		"sw1_Ausgabe_2026-12-09_020000.txt", "sw10_2026-12-09_020000.cfg",
	} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := filepath.Base(latestBackup(dir, "sw1")); got != "sw1_2026-12-05_020000 (1).cfg" {
		t.Errorf("latest = %q", got)
	}
	if got := latestBackup(dir, "core"); got != "" {
		t.Errorf("no backup yet: %q", got)
	}
}

func TestTaskOutputText(t *testing.T) {
	one := automation.Result{Steps: []automation.Step{{Command: "show run", Output: "\nhostname sw1\n"}}}
	if got := taskOutputText(one); got != "hostname sw1" {
		t.Errorf("one command: %q", got)
	}
	two := automation.Result{Steps: []automation.Step{{Command: "show ver", Output: "IOS"}, {Command: "show clock", Output: "12:00"}}}
	if got := taskOutputText(two); got != "! show ver\nIOS\n!\n! show clock\n12:00\n!" {
		t.Errorf("two commands: %q", got)
	}
}
