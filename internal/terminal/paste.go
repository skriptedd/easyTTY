package terminal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Paced pasting for devices with small input buffers (Cisco consoles):
// send one line, wait until the device has echoed it and is ready again
// (prompt or a pause), then send the next. At most one line is ever in
// flight, so a full running-config arrives intact.

const (
	defaultEchoTimeout = 3 * time.Second
	shortEchoTimeout   = 300 * time.Millisecond // after repeated misses (device does not echo)
	missesBeforeShort  = 3
	echoTailLen        = 4
	echoBufMax         = 64 * 1024
	pasteReportEvery   = 100 * time.Millisecond

	// After the echo: the device is ready when a prompt has stood still for
	// promptStill, or nothing came for readyQuiet (devices without a prompt).
	promptStill  = 60 * time.Millisecond
	readyQuiet   = 400 * time.Millisecond
	readyTimeout = 30 * time.Second // a long show output still gets its prompt
	readyPoll    = 20 * time.Millisecond
	maxPages     = 5000
)

var (
	// pastePager matches a last line that is a pager: "--More--", " -- More -- ",
	// "---(more)---". Anchored at the line start, so a prompt like "sw-more#"
	// is not answered with spaces.
	pastePager = regexp.MustCompile(`(?i)^\s*-+\s*\(?\s*more\b[^\n]{0,40}$`)
	// pastePrompt matches the end of a prompt or question: "sw1#", "sw1(config)#",
	// "router>", "user@host:~$", "Password:", "Destination filename [x]?".
	pastePrompt = regexp.MustCompile(`[#>$%:?\]]\s*$`)
)

// ErrPasteBusy is returned while another paste runs in the same tab.
var ErrPasteBusy = errors.New("Es läuft schon ein Einfügen in diesem Tab")

// PasteOptions tunes paced pasting.
type PasteOptions struct {
	LineDelay   time.Duration // extra pause after each line
	EchoTimeout time.Duration // max wait for the echo of one line (0 = default)
	StopOnError bool          // stop at the first line the device answers with an error
}

// PasteError is a line the device rejected ("% Invalid input …").
type PasteError struct {
	Line   int      `json:"line"`             // 1-based
	Text   string   `json:"text"`             // the line as sent
	Reply  []string `json:"reply"`            // the device's answer below it
	Column int      `json:"column,omitempty"` // 1-based, from a '^' marker; 0 = unknown
}

// PasteProgress reports a running paste.
type PasteProgress struct {
	ID       string `json:"id"`
	State    string `json:"state"` // running | done | cancelled | error
	Done     int    `json:"done"`
	Total    int    `json:"total"`
	Timeouts int    `json:"timeouts"` // lines sent without a confirmed echo
	Error    string `json:"error,omitempty"`
	// Where it stopped (cancel/error): 1-based line number and its text.
	StopLine int    `json:"stopLine,omitempty"`
	StopText string `json:"stopText,omitempty"`
	// Line numbers (1-based) sent without a confirmed echo, first maxMissList.
	Misses []int `json:"misses,omitempty"`
	// Lines the device answered with an error, first maxErrList.
	Errors     []PasteError `json:"errors,omitempty"`
	ErrorCount int          `json:"errorCount,omitempty"`
}

const (
	maxMissList   = 100
	maxErrList    = 50
	primeTail     = 512 // bytes of earlier output that hold the prompt before the first line
	maxReplyLines = 6
)

var (
	// deviceError matches the first line of a CLI's error answer: Cisco/Arista
	// "% Invalid input detected", Comware "% Unrecognized command found",
	// Huawei "Error: …", Juniper "syntax error" / "unknown command.",
	// Aruba "Invalid input: …", Fortinet "Command fail", MikroTik
	// "bad command name". Warnings ("% Warning: …") do not stop a paste.
	deviceError = regexp.MustCompile(`(?i)^\s*(` +
		`%\s*(invalid|incomplete|ambiguous|unrecognized|unknown|bad |error|wrong|cannot|can't|unable|not supported|no such|duplicate)` +
		`|error\s*[:!]` +
		`|invalid (input|command)` +
		`|syntax error` +
		`|unknown command` +
		`|command (fail|parse error)` +
		`|bad command name` +
		`)`)
	// syslogLine is a log message that happens to arrive while pasting
	// ("%LINK-3-UPDOWN: …", usually behind a sequence number or time stamp:
	// "000123: *Nov 30 10:00:01.123: %LINK-3-UPDOWN: …"), not an answer to the line.
	syslogLine = regexp.MustCompile(`%[A-Z][A-Z0-9_]*-\d-[A-Z0-9_]+\s*:`)
	// caretLine is the '^' marker under the rejected part of a line.
	caretLine = regexp.MustCompile(`^ *\^ *$`)
	// ansiSeq is a colour or cursor code: invisible, so it takes no column.
	ansiSeq = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)
)

// Noter receives easyTTY events for the session log (SessionLog implements it).
type Noter interface{ Note(text string) }

// SplitPasteLines normalises CRLF/CR/LF and drops one trailing line break.
func SplitPasteLines(text string) []string {
	t := strings.ReplaceAll(text, "\r\n", "\n")
	t = strings.ReplaceAll(t, "\r", "\n")
	t = strings.TrimSuffix(t, "\n")
	if t == "" {
		return nil
	}
	return strings.Split(t, "\n")
}

// echoTail is the end of a line as the device will echo it ("" = only wait for a newline).
func echoTail(line string) string {
	clean := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, line)
	clean = strings.TrimRight(clean, " ")
	if utf8.RuneCountInString(clean) <= echoTailLen {
		return strings.TrimLeft(clean, " ")
	}
	r := []rune(clean)
	return string(r[len(r)-echoTailLen:])
}

// echoWatch collects device output while a paste runs.
type echoWatch struct {
	mu     sync.Mutex
	buf    []byte
	before string // last output line before the reset: the prompt the next line is typed after
	sig    chan struct{}
	last   time.Time // when the device last sent something
	fed    int       // bytes received so far (pages are answered once per new output)
}

func newEchoWatch() *echoWatch { return &echoWatch{sig: make(chan struct{}, 1)} }

func (w *echoWatch) feed(p []byte) {
	w.mu.Lock()
	for _, b := range p {
		if b != '\r' && b != 0 { // CR placement differs between devices
			w.buf = append(w.buf, b)
		}
	}
	if len(w.buf) > echoBufMax {
		w.buf = append([]byte(nil), w.buf[len(w.buf)-echoBufMax/2:]...)
	}
	w.last = time.Now()
	w.fed += len(p)
	w.mu.Unlock()
	select {
	case w.sig <- struct{}{}:
	default:
	}
}

func (w *echoWatch) reset() {
	w.mu.Lock()
	if i := bytes.LastIndexByte(w.buf, '\n'); i >= 0 {
		w.before = string(w.buf[i+1:])
	} else if len(w.buf) > 0 {
		w.before = string(w.buf)
	}
	w.buf = w.buf[:0]
	w.mu.Unlock()
}

// rejected looks at the output since the last reset for an error answer to
// line (sent as number n). The answer is what came between the echo of the
// line and the final prompt.
func (w *echoWatch) rejected(n int, line, tail string) (PasteError, bool) {
	if strings.TrimSpace(line) == "" {
		return PasteError{}, false // a blank line has no echo to tell its answer from a late one
	}
	w.mu.Lock()
	out := strings.Split(ansiSeq.ReplaceAllString(string(w.buf), ""), "\n")
	before := w.before
	w.mu.Unlock()
	echo, start := "", 0
	for i, l := range out[:len(out)-1] { // the last line is the prompt again
		if tail == "" || strings.Contains(l, tail) {
			echo, start = l, i+1
			break
		}
	}
	if start == 0 {
		// No echo seen: the output may be the line itself, a late answer to
		// the line before or a banner – nothing to pin on this line.
		return PasteError{}, false
	}
	answer := out[start : len(out)-1]
	if !answerIsError(answer) {
		return PasteError{}, false
	}
	e := PasteError{Line: n, Text: line}
	for _, l := range answer {
		l = strings.TrimRight(l, " \t")
		switch {
		case l == "" || syslogLine.MatchString(l):
		case caretLine.MatchString(l):
			if e.Column == 0 {
				e.Column = caretColumn(before, echo, line, utf8.RuneCountInString(l[:strings.IndexByte(l, '^')]))
			}
		case len(e.Reply) < maxReplyLines:
			e.Reply = append(e.Reply, l)
		}
	}
	return e, true
}

// answerIsError: a CLI rejects a line right after its echo, with the
// message as the first line of the answer – or under the '^' marker. Output
// of a pasted show command that merely contains "Error:" further down does
// not count, nor do syslog messages arriving in between.
func answerIsError(answer []string) bool {
	for _, l := range answer {
		switch {
		case strings.TrimSpace(l) == "" || syslogLine.MatchString(l) || caretLine.MatchString(strings.TrimRight(l, " \t")):
			continue
		default:
			return deviceError.MatchString(l)
		}
	}
	return false
}

// caretColumn turns the position of a '^' marker (in characters from the start
// of the prompt line) into a 1-based column of the sent line; 0 if it does not fit.
func caretColumn(prompt, echo, line string, caret int) int {
	prompt, echo = ansiSeq.ReplaceAllString(prompt, ""), ansiSeq.ReplaceAllString(echo, "")
	full := echo // a device that redraws the line prints its prompt again
	if prompt == "" || !strings.HasPrefix(echo, prompt) {
		full = prompt + echo // usually the prompt came before the reset, the echo after it
	}
	sent := strings.TrimRight(line, " ")
	full = strings.TrimRight(full, " ")
	if !strings.HasSuffix(full, sent) {
		return 0 // the device shortened the echo (long lines scroll): no column
	}
	// Columns count characters: a prompt or line with umlauts must not shift the marker.
	nFull, nSent := utf8.RuneCountInString(full), utf8.RuneCountInString(sent)
	col := caret - (nFull - nSent)
	if col < 0 || col > nSent {
		return 0
	}
	return col + 1
}

// echoed reports whether tail and then a newline arrived since the last reset.
func (w *echoWatch) echoed(tail string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	rest := w.buf
	if bytes.IndexByte(rest, 0x1b) >= 0 {
		rest = ansiSeq.ReplaceAll(rest, nil) // devices that colour what is typed (RouterOS, fish)
	}
	if tail != "" {
		i := bytes.Index(rest, []byte(tail))
		if i < 0 {
			return false
		}
		rest = rest[i+len(tail):]
	}
	return bytes.IndexByte(rest, '\n') >= 0
}

// wait blocks until the echo arrived (true) or timeout/cancel (false).
func (w *echoWatch) wait(ctx context.Context, done <-chan struct{}, tail string, timeout time.Duration) bool {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		if w.echoed(tail) {
			return true
		}
		select {
		case <-w.sig:
		case <-timer.C:
			return false
		case <-ctx.Done():
			return false
		case <-done:
			return false
		}
	}
}

// tail returns the last output line (backspace erasing applied, trailing
// spaces cut), how long the device has been silent and the bytes received.
func (w *echoWatch) tail() (line string, quiet time.Duration, fed int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	rest := w.buf
	if i := bytes.LastIndexByte(rest, '\n'); i >= 0 {
		rest = rest[i+1:]
	}
	rest = ansiSeq.ReplaceAll(rest, nil)
	out := make([]byte, 0, len(rest))
	for _, b := range rest {
		if b == '\b' { // pagers erase "--More--" with backspaces
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
			continue
		}
		out = append(out, b)
	}
	return strings.TrimRight(string(out), " "), time.Since(w.last), w.fed
}

// promptHost is the device name in a CLI prompt ("sw1" for "sw1(config-if)#"),
// or "" when line is no prompt.
func promptHost(line string) string {
	if !cliPrompt.MatchString(line) {
		return ""
	}
	if i := strings.IndexAny(line, "(#>$%"); i > 0 {
		return line[:i]
	}
	return ""
}

// cliPrompt matches a full prompt line: "sw1#", "sw1(config)#", "user@host:~$".
var cliPrompt = regexp.MustCompile(`^[\w.\-@:~/\[\] ]{1,100}(\([\w.\-/]{1,40}\))?[#>$%]$`)

// settle waits after an echoed line until the device can take the next one:
// the prompt of this device again (known, learned from the lines before),
// another prompt or question that stands still, or a pause in the output.
// "--More--" pages are answered with a space, so a pasted show command cannot
// swallow the first letter of the next line. ctx or done end the wait early.
func (w *echoWatch) settle(ctx context.Context, done <-chan struct{}, known *string, page func() error) {
	deadline := time.Now().Add(readyTimeout)
	tick := time.NewTicker(readyPoll)
	defer tick.Stop()
	pages, pagedAt := 0, -1
	for time.Now().Before(deadline) {
		line, quiet, fed := w.tail()
		host := promptHost(line)
		switch {
		case pastePager.MatchString(line):
			if fed != pagedAt && pages < maxPages {
				pagedAt = fed
				pages++
				if page() != nil {
					return
				}
			}
		case host != "" && host == *known:
			return // the device's own prompt: ready at once
		case pastePrompt.MatchString(line) && quiet >= promptStill:
			if host != "" {
				*known = host
			}
			return
		case quiet >= readyQuiet:
			return
		}
		select {
		case <-w.sig:
		case <-tick.C:
		case <-ctx.Done():
			return
		case <-done:
			return
		}
	}
}

// pasteSummary is the session-log line for the end of a paste.
func pasteSummary(p PasteProgress) string {
	var b strings.Builder
	switch p.State {
	case "done":
		fmt.Fprintf(&b, "Einfügen fertig: %d/%d Zeilen", p.Done, p.Total)
	case "cancelled":
		fmt.Fprintf(&b, "Einfügen ABGEBROCHEN (Esc) nach %d/%d Zeilen", p.Done, p.Total)
	default:
		fmt.Fprintf(&b, "Einfügen FEHLGESCHLAGEN nach %d/%d Zeilen: %s", p.Done, p.Total, p.Error)
	}
	if p.StopLine > 0 {
		fmt.Fprintf(&b, " – nicht mehr gesendet ab Zeile %d: %q", p.StopLine, p.StopText)
	}
	if p.Timeouts > 0 {
		nums := make([]string, len(p.Misses))
		for i, n := range p.Misses {
			nums[i] = fmt.Sprint(n)
		}
		fmt.Fprintf(&b, " – %d Zeile(n) ohne Echo: %s", p.Timeouts, strings.Join(nums, ", "))
	}
	if p.ErrorCount > 0 {
		nums := make([]string, len(p.Errors))
		for i, e := range p.Errors {
			nums[i] = fmt.Sprint(e.Line)
		}
		fmt.Fprintf(&b, " – %d Zeile(n) vom Gerät abgelehnt: %s", p.ErrorCount, strings.Join(nums, ", "))
	}
	return b.String()
}

// echoPace shortens the wait for an echo to what this device needs: a few
// times its slowest recent echo. A line whose echo never comes (rewritten
// by the device, a banner without echo) then costs well under a second
// instead of the full timeout, while a slow serial line keeps its time.
type echoPace struct {
	recent [echoPaceWindow]time.Duration
	n      int
}

const (
	echoPaceWindow = 20
	echoPaceMin    = 5 // echoes measured before the wait adapts
	echoPaceFactor = 8
	echoPaceFloor  = 500 * time.Millisecond
)

func (e *echoPace) observe(d time.Duration) {
	e.recent[e.n%echoPaceWindow] = d
	e.n++
}

// wait is the echo timeout for the next line (never above max).
func (e *echoPace) wait(max time.Duration) time.Duration {
	if e.n < echoPaceMin {
		return max
	}
	slowest := time.Duration(0)
	for _, d := range e.recent[:min(e.n, echoPaceWindow)] {
		slowest = maxDur(slowest, d)
	}
	return min(max, maxDur(echoPaceFloor, slowest*echoPaceFactor))
}

func maxDur(a, b time.Duration) time.Duration {
	if a > b {
		return a
	}
	return b
}

// Paste sends text line by line, each followed by CR, waiting for the echo of
// every line. report is called with progress (throttled) and the final state.
func (m *Manager) Paste(ctx context.Context, id, text string, opts PasteOptions, report func(PasteProgress)) error {
	t, err := m.get(id)
	if err != nil {
		return err
	}
	w := newEchoWatch()
	// The prompt the first line is typed after was printed before this paste:
	// take it from the recent output, or the first '^' column is off by its length.
	t.tailMu.Lock()
	w.feed(t.tail[max(0, len(t.tail)-primeTail):])
	ok := t.watch.CompareAndSwap(nil, w) // under the lock: no chunk is lost or seen twice
	t.tailMu.Unlock()
	if !ok {
		return ErrPasteBusy
	}
	if t.tap.Load() != nil {
		t.watch.CompareAndSwap(w, nil)
		return ErrTapBusy
	}
	defer t.watch.Store(nil)

	timeout := opts.EchoTimeout
	if timeout <= 0 {
		timeout = defaultEchoTimeout
	}
	lines := SplitPasteLines(text)
	p := PasteProgress{ID: id, State: "running", Total: len(lines)}
	report(p)
	t.note(fmt.Sprintf("Einfügen gestartet: %d Zeilen (zeilenweise mit Echo)", len(lines)))
	last := time.Now()
	misses := 0
	var pace echoPace
	prompt := "" // device name from its prompt, learned while pasting
	finish := func(state string, err error) error {
		p.State = state
		if err != nil {
			p.Error = err.Error()
		}
		if state != "done" && p.Done < len(lines) {
			p.StopLine, p.StopText = p.Done+1, lines[p.Done]
		}
		t.note(pasteSummary(p))
		report(p)
		return err
	}

	for i, line := range lines {
		if ctx.Err() != nil {
			return finish("cancelled", nil)
		}
		w.reset()
		sent := time.Now()
		if _, err := t.conn.Write([]byte(line + "\r")); err != nil {
			return finish("error", err)
		}
		wait := pace.wait(timeout)
		if misses >= missesBeforeShort && shortEchoTimeout < wait {
			wait = shortEchoTimeout // device does not echo: degrade to fixed pacing
		}
		tail := echoTail(line)
		page := func() error {
			_, err := t.conn.Write([]byte(" "))
			return err
		}
		if w.wait(ctx, t.done, tail, wait) {
			pace.observe(time.Since(sent))
			misses = 0
			w.settle(ctx, t.done, &prompt, page)
		} else if ctx.Err() == nil {
			select {
			case <-t.done:
				p.Done++ // the line went out; only its answer is missing
				return finish("error", errors.New("Verbindung getrennt"))
			default:
			}
			misses++
			p.Timeouts++
			if len(p.Misses) < maxMissList {
				p.Misses = append(p.Misses, i+1)
			}
			// No echo is no licence to hurry: a device still printing (a slow
			// command, a long show) gets its prompt or a pause first.
			w.settle(ctx, t.done, &prompt, page)
		}
		p.Done++
		if e, bad := w.rejected(i+1, line, tail); bad {
			p.ErrorCount++
			if len(p.Errors) < maxErrList {
				p.Errors = append(p.Errors, e)
			}
			if opts.StopOnError {
				return finish("error", fmt.Errorf("Das Gerät hat Zeile %d abgelehnt", i+1))
			}
		}
		if opts.LineDelay > 0 {
			select {
			case <-time.After(opts.LineDelay):
			case <-ctx.Done():
			case <-t.done:
			}
		}
		if time.Since(last) >= pasteReportEvery {
			last = time.Now()
			report(p)
		}
	}
	if ctx.Err() != nil {
		return finish("cancelled", nil)
	}
	return finish("done", nil)
}
