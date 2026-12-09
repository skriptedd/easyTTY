package main

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"easytty/internal/automation"
)

// Privileged mode ("enable"): devices that log in at a ">" prompt get the
// command "enable" and the stored enable password, so tasks, start commands
// and the user land at "#" right away.

const enableWait = 10 * time.Second

var (
	userExecPrompt = regexp.MustCompile(`>\s*$`) // sw1>  (not yet privileged)
	privPrompt     = regexp.MustCompile(`#\s*$`) // sw1#
	enableDenied   = regexp.MustCompile(`(?i)(% ?(access denied|bad secrets|error in authentication|authentication failed)|invalid password)`)
)

// lastLine is the last non-empty line of text.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, " \r\n"), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// enterEnable sends "enable" and the secret on a device that shows a ">"
// prompt and waits for the "#" prompt. The caller saw the prompt already.
func enterEnable(ctx context.Context, rw *chanConn, secret string) error {
	ctx, cancel := context.WithTimeout(ctx, enableWait)
	defer cancel()
	if _, err := rw.Write([]byte("enable\r")); err != nil {
		return err
	}
	var seen []byte
	sentSecret := false
	for {
		b, ok := rw.next(ctx)
		if !ok {
			if ctx.Err() != nil {
				return errors.New("keine Antwort auf „enable“")
			}
			return errors.New("Verbindung getrennt")
		}
		seen = append(seen, b...)
		if len(seen) > 4096 {
			seen = seen[len(seen)-4096:]
		}
		text := automation.CleanText(seen)
		last := lastLine(text)
		switch {
		case enableDenied.MatchString(text):
			return errors.New("Enable-Passwort abgelehnt")
		case passPrompt.MatchString(last):
			if sentSecret {
				return errors.New("Enable-Passwort abgelehnt") // asked again
			}
			if _, err := rw.Write([]byte(secret + "\r")); err != nil {
				return err
			}
			sentSecret, seen = true, nil
		case privPrompt.MatchString(last) && cliPrompt.MatchString(last):
			return nil // "#": privileged (also when no password was asked)
		}
	}
}
