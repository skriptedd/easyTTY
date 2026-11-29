package main

import (
	"context"
	"strings"
	"time"

	"easytty/internal/automation"
	"easytty/internal/store"
	"easytty/internal/terminal"
)

const (
	promptNudge     = 1500 * time.Millisecond // no prompt seen yet: one Enter makes the device show it
	promptWaitLogin = 25 * time.Second        // console or telnet: time for a manual login; below serialLoginWindow, so an AI run waiting for the tab still gets it
	promptWaitSSH   = 15 * time.Second        // SSH is logged in already; banners can be slow
)

// runStartCommand types the session's start command (e.g. "terminal length 0")
// once the device shows its CLI prompt, never without one. strict (console,
// telnet) waits longer, for a manual login.
func (a *App) runStartCommand(tabID string, s store.Session, strict bool) {
	text := strings.TrimSpace(s.StartCommand)
	if text == "" {
		return
	}
	wait := promptWaitSSH
	if strict {
		wait = promptWaitLogin
	}
	// Only at a real prompt: never into a menu, a pager, a password question
	// or a tab an automation or login is driving right now.
	if !a.awaitPrompt(tabID, wait) {
		return
	}
	// Someone else (an AI run, a task) may have taken the tab meanwhile: then not.
	if stream, err := a.terms.Tap(tabID); err != nil {
		return
	} else {
		stream.Close()
	}
	if err := a.Paste(tabID, text+"\n", -1, true); err != nil { // paced, stops at a rejected line
		a.emit(terminal.EventNotify, terminal.Notice{Kind: "err", Message: s.Name + ": Startbefehl nicht gesendet – " + err.Error()})
	}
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
