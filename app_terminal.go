package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"easytty/internal/conn"
	"easytty/internal/store"
	"easytty/internal/terminal"
)

// Connect opens a saved session in tab tabID (the UI picks the id so it can
// subscribe to output before any data arrives). Progress arrives as term:state.
func (a *App) Connect(tabID, sessionID string, cols, rows int) error {
	s, err := a.store.ConnectSession(sessionID)
	if err != nil {
		return err
	}
	_ = a.store.Touch(sessionID)
	a.startDial(tabID, s, cols, rows)
	return nil
}

// QuickConnect parses "user@host:port" and connects without saving a session.
func (a *App) QuickConnect(tabID, target string, cols, rows int) (conn.Target, error) {
	t, err := conn.ParseTarget(target)
	if err != nil {
		return conn.Target{}, err
	}
	s := store.Session{Name: t.Host, Protocol: store.ProtocolSSH, Host: t.Host, Port: t.Port, User: t.User, Auth: store.AuthAuto}
	// "ops@sw1" with saved login data named "ops": its user, key and password.
	pw := ""
	if t.User != "" {
		if n, p, ok, err := a.store.IdentityLogin(t.User); err == nil && ok {
			t.Identity = n.Name
			s.User, s.KeyPath, pw = n.User, n.KeyPath, p
			t.User = n.User
		}
	}
	a.mu.Lock()
	if pw != "" {
		a.quickPw[tabID] = pw
	} else {
		delete(a.quickPw, tabID)
	}
	a.mu.Unlock()
	a.startDial(tabID, s.Normalize(), cols, rows)
	return t, nil
}

// OpenLocalShell starts an unsaved shell on this PC in tab tabID
// (shell: powershell, pwsh or cmd; "" = PowerShell).
func (a *App) OpenLocalShell(tabID, shell string, cols, rows int) error {
	s := store.Session{Protocol: store.ProtocolLocal, Shell: shell}.Normalize()
	if err := s.Validate(); err != nil {
		return err
	}
	a.startDial(tabID, s, cols, rows)
	return nil
}

// isLocalTab reports a shell on this PC (MCP and automation stay out): by
// the mark set when it was opened, and by the connection itself, so a
// reconnect in the same tab can never expose a shell that is still attached.
func (a *App) isLocalTab(tabID string) bool {
	a.mu.Lock()
	marked := a.localTabs[tabID]
	a.mu.Unlock()
	if marked || a.terms == nil {
		return marked
	}
	c, err := a.terms.Conn(tabID)
	if err != nil {
		return false
	}
	_, local := c.(*conn.LocalConn)
	return local
}

// dial is one pending connection attempt; compared by pointer so a newer
// attempt for the same tab is never cleaned up by an older one.
type dial struct{ cancel context.CancelFunc }

func (a *App) startDial(tabID string, s store.Session, cols, rows int) {
	ctx, cancel := context.WithCancel(a.ctx)
	d := &dial{cancel: cancel}
	a.mu.Lock()
	if prev := a.dials[tabID]; prev != nil {
		prev.cancel()
	}
	a.dials[tabID] = d
	delete(a.statusKind, tabID)
	// Marked before the shell exists, so no MCP call ever sees it unmarked.
	if s.Protocol == store.ProtocolLocal {
		a.localTabs[tabID] = true
	} else {
		delete(a.localTabs, tabID)
		if s.ID != "" {
			delete(a.quickPw, tabID) // the tab now runs a saved session
		}
	}
	a.mu.Unlock()

	a.emit(terminal.EventState, terminal.State{ID: tabID, State: "connecting", Message: describe(s)})
	go func() {
		defer func() {
			a.mu.Lock()
			if a.dials[tabID] == d {
				delete(a.dials, tabID)
			}
			a.mu.Unlock()
			cancel()
		}()
		// Free any previous live connection on this tab (COM ports open only once,
		// and a failed/cancelled reconnect must not leave the old connection running).
		a.terms.Release(tabID)
		c, err := a.open(ctx, tabID, s, cols, rows)
		if err != nil {
			if ctx.Err() == nil {
				a.emit(terminal.EventState, terminal.State{ID: tabID, State: "error", Message: err.Error()})
			}
			return
		}
		if ctx.Err() != nil { // tab closed while connecting
			c.Close()
			return
		}
		log, logPath := a.openLog(s)
		a.rememberLog(logPath)
		a.terms.Attach(tabID, c, log)
		if logPath != "" {
			a.emit("term:log", map[string]string{"id": tabID, "path": logPath})
		}
		if ctx.Err() != nil { // CloseTab or reconnect raced with Attach
			if a.stillOn(tabID, c) {
				_ = a.terms.Close(tabID)
			} else {
				_ = c.Close()
			}
			return
		}
		switch s.Protocol {
		case store.ProtocolSerial, store.ProtocolTelnet:
			select {
			case <-time.After(serialWakeDelay):
			case <-ctx.Done():
				return
			}
			if !a.stillOn(tabID, c) {
				return
			}
			// A console only prints its prompt after a keystroke; telnet servers greet by themselves.
			wake := s.Protocol == store.ProtocolSerial && a.GetSettings().SerialWake
			if pw, _ := a.store.Password(s.ID); s.User != "" || pw != "" {
				// The login watcher sends the wake-up Enter itself, so it sees the prompt.
				go func() {
					// Not after a refused login (it would answer the prompt with an
					// empty Enter), nor when a reconnect replaced this connection.
					if a.serialLogin(tabID, s, wake) != loginRejected {
						a.runStartCommand(tabID, s, true, c)
					}
				}()
			} else {
				if wake && a.stillOn(tabID, c) {
					_ = a.terms.Write(tabID, []byte("\r"))
				}
				go a.runStartCommand(tabID, s, true, c)
			}
		case store.ProtocolSSH:
			if a.GetSettings().SSHWake {
				// Some devices (consoles behind a terminal server, "Press RETURN")
				// stay silent after the login until a key comes.
				select {
				case <-time.After(serialWakeDelay):
				case <-ctx.Done():
					return
				}
				if a.stillOn(tabID, c) {
					_ = a.terms.Write(tabID, []byte("\r"))
				}
			}
			go a.runStartCommand(tabID, s, false, c)
		}
	}()
}

// serialWakeDelay lets the output pump start before the wake-up Enter is sent.
const serialWakeDelay = 200 * time.Millisecond

func describe(s store.Session) string {
	switch s.Protocol {
	case store.ProtocolSerial:
		return s.SerialPort
	case store.ProtocolLocal:
		return conn.ShellName(s.Shell) + " auf diesem PC"
	}
	if s.User != "" {
		return s.User + "@" + s.Host
	}
	return s.Host
}

func (a *App) open(ctx context.Context, tabID string, s store.Session, cols, rows int) (terminal.Conn, error) {
	switch s.Protocol {
	case store.ProtocolRDP:
		return nil, errors.New("RDP-Sessions öffnen im Remotedesktop, nicht im Terminal")
	case store.ProtocolSerial:
		return conn.OpenSerial(conn.SerialConfig{Port: s.SerialPort, Baud: s.Baud, DataBits: s.DataBits, Parity: s.Parity, StopBits: s.StopBits})
	case store.ProtocolLocal:
		return conn.OpenLocal(conn.LocalConfig{Shell: s.Shell, Dir: s.StartDir, Home: a.home, Cols: cols, Rows: rows})
	case store.ProtocolTelnet:
		return conn.DialTelnet(ctx, conn.TelnetConfig{Host: s.Host, Port: s.Port, Cols: cols, Rows: rows})
	case store.ProtocolSSH:
		pw := ""
		if s.ID != "" {
			if p, err := a.store.Password(s.ID); err == nil {
				pw = p
			}
		} else {
			a.mu.Lock()
			pw = a.quickPw[tabID] // a quick connect with saved login data
			a.mu.Unlock()
		}
		typed := "" // password typed at the prompt; saved once the login worked
		c, err := a.dialSSH(ctx, s, pw, cols, rows, a.hostKeyConfirm(ctx, tabID, s.Host), func(r conn.PromptRequest) ([]string, bool) {
			ans := a.ask(ctx, PromptEvent{TabID: tabID, Kind: r.Kind, Title: r.Title, Message: r.Message, Fields: r.Fields})
			// Only the target's own password is remembered, never one typed for a jump host.
			if r.Kind == "password" && !r.Jump && ans.ok && len(ans.values) == 1 {
				typed = ans.values[0]
			}
			return ans.values, ans.ok
		}, 0)
		if err != nil {
			return nil, err
		}
		if s.ID != "" && typed != "" && typed != pw {
			a.rememberPassword(s, typed)
		}
		a.startForwards(c, s)
		return c, nil
	}
	return nil, errors.New("unbekanntes Protokoll")
}

func (a *App) dialSSH(ctx context.Context, s store.Session, pw string, cols, rows int,
	confirm func(conn.HostKeyPrompt) bool, ask func(conn.PromptRequest) ([]string, bool), hsTimeout time.Duration) (*conn.SSHConn, error) {
	d := conn.Dialer{
		HostKeys:          a.knownHosts.CallbackWith(confirm),
		HostKeyAlgorithms: a.knownHosts.HostKeyAlgorithms,
		AgentDial:         conn.DialAgent,
		HomeDir:           a.home,
		Ask:               ask,
		HandshakeTimeout:  hsTimeout,
	}
	keepAlive := time.Duration(s.KeepAlive) * time.Second
	if hsTimeout > 0 && keepAlive == 0 {
		keepAlive = 30 * time.Second
	}
	cfg, err := withJumps(conn.SSHConfig{
		Host: s.Host, Port: s.Port, User: s.User, Auth: s.Auth, KeyPath: s.KeyPath,
		Password: pw, KeepAlive: keepAlive, Cols: cols, Rows: rows,
	}, s, a.lookupSession)
	if err != nil {
		return nil, err
	}
	return d.Dial(ctx, cfg)
}

// defaultLogPattern lays logs out as <Logordner>\2026-10-30\core-sw1_140509.log.
const defaultLogPattern = `{date}\{session}_{time}.log`

// openLog starts the transcript for a session: its own LogPath if set,
// otherwise the global automatic logging. Returns nil, "" if logging is off.
func (a *App) openLog(s store.Session) (io.WriteCloser, string) {
	settings := a.GetSettings()
	pattern := s.LogPath
	if pattern == "" {
		if !settings.LogEnabled {
			return nil, ""
		}
		pattern = filepath.Join(settings.LogDir, defaultLogPattern)
	}
	host, target := s.Host, fmt.Sprintf("%s:%d", describe(s), s.Port)
	switch s.Protocol {
	case store.ProtocolTelnet:
		target = fmt.Sprintf("telnet://%s:%d", describe(s), s.Port)
	case store.ProtocolSerial:
		host, target = s.SerialPort, fmt.Sprintf("%s @ %d Baud", s.SerialPort, s.Baud)
	case store.ProtocolLocal:
		host, target = "lokal", describe(s)
	}
	path := terminal.ExpandLogPath(pattern, s.Name, host, time.Now())
	f, err := terminal.OpenLog(path)
	if err != nil {
		a.emit(terminal.EventNotify, terminal.Notice{Kind: "err", Message: "Session-Log nicht möglich: " + err.Error()})
		return nil, ""
	}
	l, err := terminal.NewSessionLog(f, terminal.LogInfo{Session: s.Name, Target: target}, settings.LogRaw, nil)
	if err != nil {
		f.Close()
		a.emit(terminal.EventNotify, terminal.Notice{Kind: "err", Message: "Session-Log nicht möglich: " + err.Error()})
		return nil, ""
	}
	return l, path
}

// RevealLog shows a log file selected in Explorer.
func (a *App) RevealLog(path string) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	return exec.Command(explorerExe(), "/select,", path).Start()
}

// OpenLogDir opens the global log folder in Explorer (creating it if needed).
func (a *App) OpenLogDir() error {
	dir := a.GetSettings().LogDir
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return exec.Command(explorerExe(), dir).Start()
}

// Ack tells the backend how many output bytes the UI has rendered (flow control).
func (a *App) Ack(tabID string, n int) { _ = a.terms.Ack(tabID, n) }

// Write sends keyboard input to a tab.
func (a *App) Write(tabID, data string) error { return a.terms.Write(tabID, []byte(data)) }

// Resize informs the remote side about a new terminal size.
func (a *App) Resize(tabID string, cols, rows int) error { return a.terms.Resize(tabID, cols, rows) }

// SendBreak sends a break signal (serial / SSH).
func (a *App) SendBreak(tabID string) error { return a.terms.Break(tabID) }

// CloseTab disconnects a tab or aborts its pending connection attempt.
func (a *App) CloseTab(tabID string) {
	a.mu.Lock()
	if d := a.dials[tabID]; d != nil {
		d.cancel()
	}
	if cancel := a.pastes[tabID]; cancel != nil {
		cancel()
	}
	delete(a.tabMeta, tabID)
	delete(a.localTabs, tabID)
	delete(a.quickPw, tabID)
	delete(a.statusKind, tabID)
	a.mu.Unlock()
	a.cancelFinds(tabID)
	_ = a.terms.Close(tabID)
}

// rememberPassword stores a password typed while connecting a saved session
// (encrypted, like in the editor) so the next connect needs no prompt.
func (a *App) rememberPassword(s store.Session, pw string) {
	if err := a.store.SetPassword(s.ID, pw); err != nil {
		a.emit(terminal.EventNotify, terminal.Notice{Kind: "err", Message: "Passwort speichern: " + err.Error()})
		return
	}
	a.emit(terminal.EventNotify, terminal.Notice{Kind: "ok", Message: "Passwort für " + s.Name + " verschlüsselt gespeichert."})
	a.emit("sessions:changed", nil)
}
