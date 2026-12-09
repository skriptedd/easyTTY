package main

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

// enableDevice answers "enable" with "Password:" and then "#" for the right
// secret, "% Access denied" otherwise.
func enableDevice(t *testing.T, secret string) *chanConn {
	t.Helper()
	app, dev := net.Pipe()
	go func() {
		r := bufio.NewReader(dev)
		for {
			line, err := r.ReadString('\r')
			if err != nil {
				return
			}
			switch strings.TrimSpace(line) {
			case "enable":
				_, _ = dev.Write([]byte("enable\r\nPassword: "))
			case secret:
				_, _ = dev.Write([]byte("\r\nsw1#"))
			default:
				_, _ = dev.Write([]byte("\r\n% Access denied\r\n\r\nsw1>"))
			}
		}
	}()
	t.Cleanup(func() { app.Close(); dev.Close() })
	return newChanConn(app)
}

func TestEnterEnable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := enterEnable(ctx, enableDevice(t, "s3cret"), "s3cret"); err != nil {
		t.Errorf("right secret: %v", err)
	}
	if err := enterEnable(ctx, enableDevice(t, "s3cret"), "falsch"); err == nil || !strings.Contains(err.Error(), "abgelehnt") {
		t.Errorf("wrong secret: %v", err)
	}
}
