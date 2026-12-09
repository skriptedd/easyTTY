package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"easytty/internal/automation"
)

// watchTimeout bounds one run of a watched command ("show int …").
const watchTimeout = 60 * time.Second

// RunInTab runs one command in the open tab (it scrolls by there, as typed)
// and returns its output – for "Befehl beobachten", which repeats it and
// marks the lines that changed. Only one command, never a line break.
func (a *App) RunInTab(tabID, command string) (string, error) {
	cmd := strings.TrimSpace(command)
	if cmd == "" {
		return "", errors.New("Befehl fehlt")
	}
	if strings.ContainsAny(cmd, "\r\n") || automation.HasHiddenChars(cmd) {
		return "", errors.New("Nur ein Befehl ohne Zeilenumbruch")
	}
	stream, err := a.terms.Tap(tabID)
	if err != nil {
		return "", fmt.Errorf("Tab nicht bereit: %w", err)
	}
	defer stream.Close()
	ctx, cancel := context.WithTimeout(a.ctx, watchTimeout)
	defer cancel()
	res := automation.RunCommands(ctx, stream, []string{cmd}, automation.Options{IdleTimeout: watchTimeout / 2}, nil)
	if res.Error != "" && len(res.Steps) == 0 {
		return "", errors.New(res.Error)
	}
	if len(res.Steps) == 0 {
		return "", errors.New("keine Antwort")
	}
	st := res.Steps[0]
	if st.Error != "" && strings.TrimSpace(st.Output) == "" {
		return "", errors.New(st.Error)
	}
	return st.Output, nil
}
