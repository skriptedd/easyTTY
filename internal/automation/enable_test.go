package automation

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// userModeDevice starts at "sw1>"; "enable" asks for a password (not echoed).
type userModeDevice struct {
	in      *io.PipeReader
	toDev   *io.PipeWriter
	fromDev *io.PipeReader
	out     *io.PipeWriter
	secret  string

	mu  sync.Mutex
	got []string
}

func newUserModeDevice(secret string) *userModeDevice {
	d := &userModeDevice{secret: secret}
	d.in, d.toDev = io.Pipe()
	d.fromDev, d.out = io.Pipe()
	go d.serve()
	return d
}

func (d *userModeDevice) Read(p []byte) (int, error)  { return d.fromDev.Read(p) }
func (d *userModeDevice) Write(p []byte) (int, error) { return d.toDev.Write(p) }
func (d *userModeDevice) print(s string)              { _, _ = io.WriteString(d.out, s) }

func (d *userModeDevice) serve() {
	priv, askPw := false, false
	var line []byte
	b := make([]byte, 1)
	for {
		if _, err := io.ReadFull(d.in, b); err != nil {
			return
		}
		if b[0] != '\r' {
			line = append(line, b[0])
			if !askPw {
				d.print(string(b)) // passwords are not echoed
			}
			continue
		}
		cmd := string(line)
		line = line[:0]
		d.mu.Lock()
		d.got = append(d.got, cmd)
		d.mu.Unlock()
		d.print("\r\n")
		switch {
		case askPw:
			askPw = false
			if cmd == d.secret {
				priv = true
			} else {
				d.print("% Access denied\r\n\r\n")
			}
		case cmd == "enable" && !priv:
			d.print("Password: ")
			askPw = true
			continue
		case cmd == "show privilege":
			if priv {
				d.print("Current privilege level is 15\r\n")
			} else {
				d.print("Current privilege level is 1\r\n")
			}
		}
		if priv {
			d.print("sw1#")
		} else {
			d.print("sw1>")
		}
	}
}

func runEnable(t *testing.T, d *userModeDevice, enable string) Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return RunCommands(ctx, d, []string{"show privilege"}, Options{Device: DeviceOther, Enable: enable}, nil)
}

func TestEnableBeforeCommands(t *testing.T) {
	d := newUserModeDevice("s3cret")
	res := runEnable(t, d, "s3cret")
	if res.Error != "" || res.Prompt != "sw1#" || len(res.Steps) != 1 || !strings.Contains(res.Steps[0].Output, "level is 15") {
		t.Fatalf("result: %+v", res)
	}
}

func TestEnableRefused(t *testing.T) {
	res := runEnable(t, newUserModeDevice("s3cret"), "falsch")
	if !strings.Contains(res.Error, "abgelehnt") || len(res.Steps) != 0 {
		t.Fatalf("a refused enable must stop the run before any command: %+v", res)
	}
}

func TestNoEnableWithoutPassword(t *testing.T) {
	d := newUserModeDevice("s3cret")
	res := runEnable(t, d, "")
	if res.Error != "" || res.Prompt != "sw1>" || !strings.Contains(res.Steps[0].Output, "level is 1") {
		t.Fatalf("without an enable password nothing changes: %+v", res)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range d.got {
		if c == "enable" {
			t.Error("enable sent without a stored password")
		}
	}
}
