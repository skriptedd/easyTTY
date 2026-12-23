package conn

import (
	"bytes"
	"io"
	"net"
	"testing"
	"time"
)

// pipeTelnet returns a client on one end of a pipe and the server end, whose
// bytes are collected in got (read in the background).
func pipeTelnet(t *testing.T) (*TelnetConn, net.Conn, func() []byte) {
	t.Helper()
	cli, srv := net.Pipe()
	tc := newTelnet(cli, 80, 24)
	got := make(chan []byte, 64)
	go func() {
		buf := make([]byte, 512)
		for {
			n, err := srv.Read(buf)
			if n > 0 {
				got <- append([]byte(nil), buf[:n]...)
			}
			if err != nil {
				close(got)
				return
			}
		}
	}()
	t.Cleanup(func() { cli.Close(); srv.Close() })
	collect := func() []byte {
		var all []byte
		deadline := time.After(300 * time.Millisecond)
		for {
			select {
			case b, ok := <-got:
				if !ok {
					return all
				}
				all = append(all, b...)
			case <-deadline:
				return all
			}
		}
	}
	return tc, srv, collect
}

func readN(t *testing.T, r io.Reader, n int) []byte {
	t.Helper()
	out := make([]byte, 0, n)
	buf := make([]byte, 64)
	done := make(chan struct{})
	go func() {
		for len(out) < n {
			k, err := r.Read(buf)
			out = append(out, buf[:k]...)
			if err != nil {
				break
			}
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("timeout, got %q", out)
	}
	return out
}

func TestTelnetStripsCommandsAndAnswers(t *testing.T) {
	tc, srv, collect := pipeTelnet(t)
	go srv.Write([]byte{
		tnIAC, tnWILL, optEcho, // server echoes: we say DO
		tnIAC, tnDO, optNAWS, // asks for window size: WILL + size
		tnIAC, tnDO, 39, // unknown option: WONT
		'H', 'i', '\r', 0, // CR NUL is a CR
		tnIAC, tnIAC, // escaped 0xFF
		tnIAC, tnSB, optTType, ttypeSend, tnIAC, tnSE, // asks for the terminal type
		'>',
	})
	data := readN(t, tc, 5)
	if !bytes.Equal(data, []byte{'H', 'i', '\r', 0xFF, '>'}) {
		t.Errorf("data = %q", data)
	}
	sent := collect()
	for _, want := range [][]byte{
		{tnIAC, tnDO, optEcho},
		{tnIAC, tnWILL, optNAWS, tnIAC, tnSB, optNAWS, 0, 80, 0, 24, tnIAC, tnSE},
		{tnIAC, tnWONT, 39},
		append(append([]byte{tnIAC, tnSB, optTType, ttypeIs}, "XTERM"...), tnIAC, tnSE),
	} {
		if !bytes.Contains(sent, want) {
			t.Errorf("answer %v missing in %v", want, sent)
		}
	}
}

func TestTelnetAnswersEachOptionOnce(t *testing.T) {
	tc, srv, collect := pipeTelnet(t)
	go srv.Write([]byte{tnIAC, tnWILL, optSGA, tnIAC, tnWILL, optSGA, tnIAC, tnWILL, optSGA, 'x'})
	readN(t, tc, 1)
	if n := bytes.Count(collect(), []byte{tnIAC, tnDO, optSGA}); n != 1 {
		t.Errorf("DO SGA sent %d times, want once (no negotiation loop)", n)
	}
}

func TestTelnetWriteEscapesAndSendsCRNul(t *testing.T) {
	tc, _, collect := pipeTelnet(t)
	if _, err := tc.Write([]byte("show ver\r")); err != nil {
		t.Fatal(err)
	}
	if _, err := tc.Write([]byte{'a', 0xFF, '\r', '\n'}); err != nil {
		t.Fatal(err)
	}
	want := append([]byte("show ver\r\x00"), 'a', 0xFF, 0xFF, '\r', '\n')
	if got := collect(); !bytes.Equal(got, want) {
		t.Errorf("sent %q, want %q", got, want)
	}
}

func TestTelnetResizeOnlyAfterServerAsked(t *testing.T) {
	tc, srv, collect := pipeTelnet(t)
	if err := tc.Resize(100, 30); err != nil {
		t.Fatal(err)
	}
	if got := collect(); len(got) != 0 {
		t.Errorf("size sent before the server asked: %v", got)
	}
	go srv.Write([]byte{tnIAC, tnDO, optNAWS, 'x'})
	readN(t, tc, 1)
	collect()
	if err := tc.Resize(255, 30); err != nil {
		t.Fatal(err)
	}
	want := []byte{tnIAC, tnSB, optNAWS, 0, 255, 255, 0, 30, tnIAC, tnSE} // 0xFF doubled
	if got := collect(); !bytes.Equal(got, want) {
		t.Errorf("resize sent %v, want %v", got, want)
	}
}

func TestTelnetCRLFSplitOverTwoWrites(t *testing.T) {
	tc, _, collect := pipeTelnet(t)
	if n, err := tc.Write([]byte("a\r")); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if n, err := tc.Write([]byte("\nb")); err != nil || n != 2 {
		t.Fatalf("write must report the full length: %d %v", n, err)
	}
	if got := collect(); !bytes.Equal(got, []byte("a\r\x00b")) {
		t.Errorf("sent %q, want one Enter", got)
	}
}

func TestTelnetReadZeroLenReturnsImmediately(t *testing.T) {
	tc, _, _ := pipeTelnet(t)
	if n, err := tc.Read(nil); n != 0 || err != nil {
		t.Fatalf("Read(nil) = (%d, %v), want (0, nil)", n, err)
	}
}
