package conn

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"
)

// Telnet (RFC 854) for old switches and console servers that speak nothing
// else. Only what a terminal needs is negotiated: the server echoes and
// suppresses go-ahead, we report our window size (NAWS) and terminal type;
// every other option is refused. Everything goes in clear text.

const (
	tnSE   = 240
	tnSB   = 250
	tnWILL = 251
	tnWONT = 252
	tnDO   = 253
	tnDONT = 254
	tnIAC  = 255

	optEcho  = 1
	optSGA   = 3
	optTType = 24
	optNAWS  = 31

	ttypeIs   = 0
	ttypeSend = 1

	telnetDialTimeout  = 10 * time.Second
	telnetWriteTimeout = 10 * time.Second
	telnetSplitCRLF    = 50 * time.Millisecond // an LF this soon after a CR is the rest of a CR LF
	maxSubneg          = 256                   // bytes; longer subnegotiations are dropped
)

// TelnetConfig says where to connect.
type TelnetConfig struct {
	Host       string
	Port       int
	Cols, Rows int
}

// TelnetConn is a telnet session: Read returns only the data, the option
// negotiation is answered on the way.
type TelnetConn struct {
	conn net.Conn
	r    *bufio.Reader
	wmu  sync.Mutex // negotiation answers and typed input share the socket

	mu         sync.Mutex
	cols, rows int
	naws       bool          // the server accepted our window size reports
	weWill     map[byte]bool // options we agreed to perform
	weDo       map[byte]bool // options we asked or allowed the server to perform
	lastCR     bool          // last data byte from the server was a CR (drop the NUL after it)
	sentCR     bool          // last byte we sent was a lone CR (a following LF is part of it)
	swallowLF  bool          // a CR ended the last write and went out as CR NUL: drop an LF right after
	crAt       time.Time     // when that CR went out
	state      int
	cmd        byte
	sub        []byte
}

const (
	stData = iota
	stIAC
	stCmd
	stSub
	stSubIAC
)

// DialTelnet connects and starts the negotiation.
func DialTelnet(ctx context.Context, cfg TelnetConfig) (*TelnetConn, error) {
	if cfg.Port == 0 {
		cfg.Port = 23
	}
	d := net.Dialer{Timeout: telnetDialTimeout}
	c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)))
	if err != nil {
		return nil, fmt.Errorf("Telnet-Verbindung zu %s: %w", cfg.Host, err)
	}
	t := newTelnet(c, cfg.Cols, cfg.Rows)
	// Ask for the usual character-at-a-time mode right away; servers that
	// wait for the client (some console servers) would otherwise stay in line mode.
	if err := t.send([]byte{tnIAC, tnDO, optSGA, tnIAC, tnDO, optEcho, tnIAC, tnWILL, optNAWS}); err != nil {
		c.Close()
		return nil, err
	}
	t.weDo[optSGA], t.weDo[optEcho], t.weWill[optNAWS] = true, true, true
	return t, nil
}

func newTelnet(c net.Conn, cols, rows int) *TelnetConn {
	return &TelnetConn{conn: c, r: bufio.NewReader(c), cols: cols, rows: rows,
		weWill: map[byte]bool{}, weDo: map[byte]bool{}}
}

// Read returns data from the server with all telnet commands removed.
func (t *TelnetConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		n, err := t.readSome(p)
		if n > 0 || err != nil {
			return n, err
		}
	}
}

func (t *TelnetConn) readSome(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	b, err := t.r.ReadByte()
	if err != nil {
		return 0, err
	}
	n := 0
	for {
		if out, ok := t.step(b); ok {
			p[n] = out
			n++
		}
		if n == len(p) || t.r.Buffered() == 0 {
			return n, nil
		}
		if b, err = t.r.ReadByte(); err != nil {
			return n, nil // the error comes again on the next Read
		}
	}
}

// step feeds one byte through the protocol state machine; ok = a data byte.
func (t *TelnetConn) step(b byte) (byte, bool) {
	switch t.state {
	case stData:
		if b == tnIAC {
			t.state = stIAC
			return 0, false
		}
		if t.lastCR && b == 0 { // CR NUL is a plain CR
			t.lastCR = false
			return 0, false
		}
		t.lastCR = b == '\r'
		return b, true
	case stIAC:
		switch b {
		case tnIAC: // escaped 0xFF
			t.state = stData
			return tnIAC, true
		case tnWILL, tnWONT, tnDO, tnDONT:
			t.cmd, t.state = b, stCmd
		case tnSB:
			t.sub, t.state = t.sub[:0], stSub
		default: // NOP, GA, AYT …: nothing for a terminal
			t.state = stData
		}
		return 0, false
	case stCmd:
		t.state = stData
		t.negotiate(t.cmd, b)
		return 0, false
	case stSub:
		if b == tnIAC {
			t.state = stSubIAC
		} else if len(t.sub) < maxSubneg {
			t.sub = append(t.sub, b)
		}
		return 0, false
	case stSubIAC:
		switch b {
		case tnSE:
			t.state = stData
			t.subnegotiation(t.sub)
		case tnIAC:
			t.state = stSub
			if len(t.sub) < maxSubneg {
				t.sub = append(t.sub, tnIAC)
			}
		default:
			t.state = stData
		}
		return 0, false
	}
	t.state = stData
	return 0, false
}

// negotiate answers WILL/WONT/DO/DONT. Each option is answered only when its
// state changes, so two sides can never ping-pong forever.
func (t *TelnetConn) negotiate(cmd, opt byte) {
	// Sent after the lock is gone: a server that stops reading must not block typing.
	if reply := t.answer(cmd, opt); reply != nil {
		_ = t.send(reply) // a broken socket shows up on the next Read
	}
}

func (t *TelnetConn) answer(cmd, opt byte) []byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	var reply []byte
	switch cmd {
	case tnWILL: // the server offers to do opt
		wanted := opt == optEcho || opt == optSGA
		if wanted && !t.weDo[opt] {
			t.weDo[opt] = true
			reply = []byte{tnIAC, tnDO, opt}
		} else if !wanted {
			reply = []byte{tnIAC, tnDONT, opt}
		}
	case tnWONT:
		if t.weDo[opt] {
			t.weDo[opt] = false
			reply = []byte{tnIAC, tnDONT, opt}
		}
	case tnDO: // the server asks us to do opt
		switch opt {
		case optNAWS, optTType, optSGA:
			if !t.weWill[opt] {
				t.weWill[opt] = true
				reply = []byte{tnIAC, tnWILL, opt}
			}
			if opt == optNAWS {
				t.naws = true
				reply = append(reply, t.nawsMsg()...)
			}
		default:
			reply = []byte{tnIAC, tnWONT, opt}
		}
	case tnDONT:
		if t.weWill[opt] {
			t.weWill[opt] = false
			reply = []byte{tnIAC, tnWONT, opt}
		}
		if opt == optNAWS {
			t.naws = false
		}
	}
	return reply
}

func (t *TelnetConn) subnegotiation(sub []byte) {
	if len(sub) >= 2 && sub[0] == optTType && sub[1] == ttypeSend {
		msg := append([]byte{tnIAC, tnSB, optTType, ttypeIs}, "XTERM"...)
		_ = t.send(append(msg, tnIAC, tnSE))
	}
}

// nawsMsg is the window size report; 0xFF in a size must be doubled.
func (t *TelnetConn) nawsMsg() []byte {
	var size [4]byte
	binary.BigEndian.PutUint16(size[0:], uint16(clampSize(t.cols)))
	binary.BigEndian.PutUint16(size[2:], uint16(clampSize(t.rows)))
	msg := []byte{tnIAC, tnSB, optNAWS}
	for _, b := range size {
		msg = append(msg, b)
		if b == tnIAC {
			msg = append(msg, tnIAC)
		}
	}
	return append(msg, tnIAC, tnSE)
}

func clampSize(n int) int { return min(max(n, 0), 0xFFFF) }

func (t *TelnetConn) send(b []byte) error {
	t.wmu.Lock()
	defer t.wmu.Unlock()
	_ = t.conn.SetWriteDeadline(time.Now().Add(telnetWriteTimeout)) // a stalled server fails the write, not the app
	_, err := t.conn.Write(b)
	return err
}

// Write sends typed input: 0xFF is doubled, and a lone CR (Enter) goes out
// as CR NUL as the protocol wants; CR LF stays as it is.
func (t *TelnetConn) Write(p []byte) (int, error) {
	n := len(p) // reported as written, also when a leading LF is dropped
	out := make([]byte, 0, len(p)+8)
	t.mu.Lock()
	// CR LF split over two writes: the CR NUL already was the Enter. Only right
	// after it, though – a later LF is a key of its own (Strg+J).
	if t.swallowLF && len(p) > 0 && p[0] == '\n' && time.Since(t.crAt) < telnetSplitCRLF {
		p = p[1:]
	}
	t.swallowLF = false
	for _, b := range p {
		if t.sentCR && b != '\n' {
			out = append(out, 0)
		}
		t.sentCR = b == '\r'
		out = append(out, b)
		if b == tnIAC {
			out = append(out, tnIAC)
		}
	}
	if t.sentCR { // Enter at the end of this write: finish it now, do not wait for more input
		out = append(out, 0)
		t.sentCR, t.swallowLF, t.crAt = false, true, time.Now()
	}
	t.mu.Unlock()
	if len(out) == 0 {
		return n, nil
	}
	if err := t.send(out); err != nil {
		return 0, err
	}
	return n, nil
}

// Resize reports the new window size once the server asked for it.
func (t *TelnetConn) Resize(cols, rows int) error {
	t.mu.Lock()
	t.cols, t.rows = cols, rows
	on := t.naws
	msg := t.nawsMsg()
	t.mu.Unlock()
	if !on {
		return nil
	}
	return t.send(msg)
}

// SendBreak sends the telnet BREAK command (IAC BRK), which console servers pass on.
func (t *TelnetConn) SendBreak() error { return t.send([]byte{tnIAC, 243}) }

// Close ends the connection.
func (t *TelnetConn) Close() error {
	err := t.conn.Close()
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}
