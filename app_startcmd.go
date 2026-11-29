package main

import (
	"context"
	"strings"
	"time"

	"easytty/internal/automation"
	"easytty/internal/store"
)

const (
	promptNudge     = 1500 * time.Millisecond // no prompt seen yet: one Enter makes the device show it
	promptWaitLogin = 60 * time.Second        // console or telnet: time for a manual login
	promptWaitSSH   = 5 * time.Second         // SSH is logged in already
)

// runStartCommand types the session's start command (e.g. "terminal length 0")
// once the device shows its CLI prompt. strict (console, telnet): only after a
// real prompt, so nothing ends up in a "Username:" prompt; SSH also sends when
// no prompt was recognised, since the login is done by then.
func (a *App) runStartCommand(tabID string, s store.Session, strict bool) {
	text := strings.TrimSpace(s.StartCommand)
	if text == "" {
		return
	}
	wait := promptWaitSSH
	if strict {
		wait = promptWaitLogin
	}
	if !a.awaitPrompt(tabID, wait) && strict {
		return // nobody logged in within the minute: leave the console alone
	}
	_ = a.Paste(tabID, text+"\n", -1, true) // paced, stops at a rejected line; progress shows in the tab
}

// awaitPrompt watches the tab's output for a CLI prompt; after a quiet start
// it sends one Enter, since the prompt may have come before the watch began.
func (a *App) awaitPrompt(tabID string, wait time.Duration) bool {
	stream, err := a.terms.Tap(tabID)
	if err != nil {
		return false // an automation or login drives the tab right now
	}
	defer stream.Close()
	ctx, cancel := context.WithTimeout(a.ctx, wait)
	defer cancel()
	rw := newChanConn(stream)
	nudge := time.NewTimer(promptNudge)
	defer nudge.Stop()
	var seen []byte
	for {
		select {
		case <-ctx.Done():
			return false
		case <-nudge.C:
			if len(seen) == 0 {
				_ = a.terms.Write(tabID, []byte("\r"))
			}
		case p, ok := <-rw.ch:
			if !ok {
				return false
			}
			seen = append(seen, p...)
			if len(seen) > 4096 {
				seen = seen[len(seen)-4096:]
			}
			if atPrompt(automation.CleanText(seen)) {
				return true
			}
		}
	}
}

// atPrompt: the last line of the output is a CLI prompt (not a login question).
func atPrompt(text string) bool {
	last := strings.TrimRight(text[strings.LastIndexByte(text, '\n')+1:], " ")
	return cliPrompt.MatchString(last) && !userPrompt.MatchString(last) && !passPrompt.MatchString(last)
}
