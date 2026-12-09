package automation

import (
	"context"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"
)

const enableTimeout = 15 * time.Second

var (
	enablePassword = regexp.MustCompile(`(?i)password\s*:\s*$`)
	enableRefused  = regexp.MustCompile(`(?i)(% ?(access denied|bad secrets|error in authentication|authentication failed)|invalid password)`)
)

// needsEnable: a device prompt that is not privileged yet ("sw1>", not a
// shell like "user@host>").
func needsEnable(prompt string) bool {
	p := strings.TrimSpace(prompt)
	return strings.HasSuffix(p, ">") && !strings.Contains(p, "@")
}

// enable sends "enable" and Options.Enable and waits for the "#" prompt,
// which then is the prompt of all further commands. The password itself is
// never typed character by character into a transcript: devices do not echo it.
func (r *runner) enable(ctx context.Context) (string, error) {
	r.s.reset()
	if _, err := io.WriteString(r.w, "enable\r"); err != nil {
		return "", err
	}
	deadline := time.Now().Add(enableTimeout)
	sent := false
	tick := time.NewTicker(pollEvery)
	defer tick.Stop()
	for {
		text, _, _, rerr := r.s.snapshot()
		ll := strings.TrimSpace(lastLine(text))
		switch {
		case enableRefused.MatchString(text):
			return "", errors.New("Enable-Passwort abgelehnt")
		case enablePassword.MatchString(ll):
			if sent {
				return "", errors.New("Enable-Passwort abgelehnt") // asked again
			}
			// Cleared before writing: the device may answer before the write returns.
			r.s.reset()
			if _, err := io.WriteString(r.w, r.opts.Enable+"\r"); err != nil {
				return "", err
			}
			sent = true
		case strings.HasSuffix(ll, "#") && genericPrompt.MatchString(ll):
			r.prompt = promptFor(ll)
			return ll, nil
		case sent && needsEnable(ll) && genericPrompt.MatchString(ll):
			return "", errors.New("Enable-Passwort abgelehnt") // back at ">" without a message
		}
		if rerr != nil {
			return "", ErrDisconnected
		}
		if time.Now().After(deadline) {
			return "", errors.New("kein „#“-Prompt nach „enable“")
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-r.s.sig:
		case <-tick.C:
		}
	}
}
