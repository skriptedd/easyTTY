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
func (a *App) runStartCommand(tabID string, s store.Session, strict bool, c terminal.Conn) {
	text := strings.TrimSpace(s.StartCommand)
	enable, _ := a.store.EnablePassword(s.ID)
	if (text == "" && enable == "") || !a.stillOn(tabID, c) {
		return
	}
	wait := promptWaitSSH
	if strict {
		wait = promptWaitLogin
	}
	// Only at a real prompt: never into a menu, a pager, a password question
	// or a tab an automation or login is driving right now. A ">" prompt gets
	// "enable" first when an enable password is stored.
	if !a.awaitPrompt(tabID, wait, c, enable, s.Name) || text == "" {
		return
	}
	// Someone else (an AI run, a task, a reconnect) may have taken the tab meanwhile: then not.
	if stream, err := a.terms.Tap(tabID); err != nil {
		return
	} else {
		stream.Close()
	}
	if !a.stillOn(tabID, c) {
		return
	}
	if err := a.Paste(tabID, text+"\n", -1, true); err != nil { // paced, stops at a rejected line
		a.emit(terminal.EventNotify, terminal.Notice{Kind: "err", Message: s.Name + ": Startbefehl nicht gesendet – " + err.Error()})
	}
}

// awaitPrompt watches the tab's output for a CLI prompt; after a quiet start
// it sends one Enter, since the prompt may have come before the watch began.
func (a *App) awaitPrompt(tabID string, wait time.Duration, c terminal.Conn, enable, name string) bool {
	stream, err := a.terms.Tap(tabID)
	if err != nil {
		return false // an automation or login drives the tab right now
	}
	rw := newChanConn(stream)
	defer rw.Close() // closes the stream, and the reader goroutine with it
	if !a.stillOn(tabID, c) {
		return false // a reconnect replaced the connection: its own watcher runs
	}
	ctx, cancel := context.WithTimeout(a.ctx, wait)
	defer cancel()
	nudge := time.NewTimer(promptNudge)
	defer nudge.Stop()
	var seen []byte
	for {
		select {
		case <-ctx.Done():
			return false
		case <-nudge.C:
			// Never an empty Enter into a login question already on screen: it
			// would count as a failed login, or send a half-typed password.
			if len(seen) == 0 && !a.atLoginPrompt(tabID) {
				_, _ = rw.Write([]byte("\r"))
			}
		case p, ok := <-rw.ch:
			if !ok {
				return false
			}
			seen = append(seen, p...)
			if len(seen) > 4096 {
				seen = seen[len(seen)-4096:]
			}
			text := automation.CleanText(seen)
			if !atPrompt(text) {
				continue
			}
			if enable != "" && userExecPrompt.MatchString(lastLine(text)) {
				if err := enterEnable(ctx, rw, enable); err != nil {
					a.emit(terminal.EventNotify, terminal.Notice{Kind: "err", Message: name + ": " + err.Error()})
					return false // no start command at an unprivileged or unknown prompt
				}
				a.emit(terminal.EventNotify, terminal.Notice{Kind: "ok", Message: name + ": Enable-Modus aktiv"})
			}
			return true
		}
	}
}

// atLoginPrompt: the tab's last output line asks for a user name or password.
func (a *App) atLoginPrompt(tabID string) bool {
	tail, err := a.terms.Tail(tabID)
	if err != nil {
		return false
	}
	text := automation.CleanText(tail)
	last := strings.TrimSpace(text[strings.LastIndexByte(text, '\n')+1:])
	return userPrompt.MatchString(last) || passPrompt.MatchString(last)
}

// stillOn: the tab still runs connection c (no reconnect replaced it).
func (a *App) stillOn(tabID string, c terminal.Conn) bool {
	cur, err := a.terms.Conn(tabID)
	return err == nil && cur == c
}

// atPrompt: the last line of the output is a CLI prompt (not a login question).
func atPrompt(text string) bool {
	last := strings.TrimRight(text[strings.LastIndexByte(text, '\n')+1:], " ")
	return cliPrompt.MatchString(last) && !userPrompt.MatchString(last) && !passPrompt.MatchString(last)
}
