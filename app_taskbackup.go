package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"easytty/internal/automation"
	"easytty/internal/textdiff"
)

// backupStamp is the date part outputFileName adds ("_2026-12-06_020000",
// maybe " (1)" when two came in the same second).
var backupStamp = regexp.MustCompile(`^_\d{4}-\d{2}-\d{2}_\d{6}( \(\d+\))?\.cfg$`)

// saveTaskBackup keeps a task's output on one device as a config backup in
// the config folder (named like "Running-Config sichern" does) and counts
// the lines that changed against that device's backup before; -1 when it is
// the first. Lines that differ in every backup (timestamps) do not count.
func (a *App) saveTaskBackup(session string, res automation.Result, at time.Time) (string, int, error) {
	dir, err := a.ConfigDir()
	if err != nil {
		return "", 0, err
	}
	text := taskOutputText(res)
	if strings.TrimSpace(text) == "" {
		return "", 0, errors.New("nicht gesichert: das Gerät hat nichts ausgegeben")
	}
	prev := latestBackup(dir, session)
	path := uniqueFile(dir, outputFileName(session, "", at, ".cfg"))
	if err := os.WriteFile(path, []byte(text+"\n"), 0o600); err != nil {
		return "", 0, err
	}
	if prev == "" {
		return path, -1, nil
	}
	oldLines, err := readConfigLines(dir, prev, true)
	if err != nil {
		return path, -1, nil // the old one is unreadable: treat the new one as the first
	}
	newLines, err := readConfigLines(dir, path, true)
	if err != nil {
		return path, -1, nil
	}
	removed, added := textdiff.Changed(textdiff.Diff(oldLines, newLines))
	return path, removed + added, nil
}

// taskOutputText is what a task run keeps: the output of a single command as
// it is (a running-config), several commands each under a "! command" line.
func taskOutputText(res automation.Result) string {
	if len(res.Steps) == 1 {
		return strings.TrimSpace(res.Steps[0].Output)
	}
	var b strings.Builder
	for _, st := range res.Steps {
		b.WriteString("! " + st.Command + "\n")
		b.WriteString(strings.TrimSpace(st.Output) + "\n!\n")
	}
	return strings.TrimSpace(b.String())
}

// latestBackup is the newest backup of session in dir ("" = none): files
// named <session>_<date>.cfg – not those of a session whose name only starts
// the same way ("sw1" must not find "sw1_halle3_…").
func latestBackup(dir, session string) string {
	prefix := safeName(session, "config")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var names []string
	for _, e := range entries {
		n := e.Name()
		if e.Type().IsRegular() && strings.HasPrefix(n, prefix) && backupStamp.MatchString(n[len(prefix):]) {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return ""
	}
	// The date sorts as text; "… (1).cfg" came later in the same second than "….cfg".
	key := func(n string) string {
		stem := strings.TrimSuffix(n, ".cfg")
		num := 0
		if i := strings.LastIndex(stem, " ("); i >= 0 {
			fmt.Sscanf(stem[i:], " (%d)", &num)
			stem = stem[:i]
		}
		return fmt.Sprintf("%s|%06d", stem, num)
	}
	sort.Slice(names, func(i, j int) bool { return key(names[i]) < key(names[j]) })
	return filepath.Join(dir, names[len(names)-1])
}
