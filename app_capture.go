package main

import (
	"errors"
	"fmt"
	"os"

	"easytty/internal/capture"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

var captureFilter = []runtime.FileFilter{
	{DisplayName: "Mitschnitte (*.pcap, *.pcapng, *.cap, *.snoop, auch .gz)", Pattern: "*.pcap;*.pcapng;*.cap;*.snoop;*.pcap.gz;*.pcapng.gz;*.cap.gz;*.gz"},
	{DisplayName: "Alle Dateien", Pattern: "*.*"},
}

var errNoCapture = errors.New("Kein Mitschnitt geöffnet")

// CaptureOpen lets the user pick a pcap/pcapng file (path "" = dialog),
// reads it and returns the port check. nil when the dialog was cancelled.
func (a *App) CaptureOpen(path string) (*capture.Report, error) {
	if path == "" {
		var err error
		path, err = runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Mitschnitt öffnen", Filters: captureFilter})
		if err != nil || path == "" {
			return nil, err
		}
	}
	c, err := capture.Open(path)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	old := a.capture
	a.capture = c
	a.mu.Unlock()
	if old != nil {
		old.Close()
	}
	return &c.Report, nil
}

func (a *App) openCapture() (*capture.Capture, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.capture == nil {
		return nil, errNoCapture
	}
	return a.capture, nil
}

// CaptureQuery lists the packets of the open capture that match filter.
func (a *App) CaptureQuery(filter string, offset, limit int) (capture.Page, error) {
	c, err := a.openCapture()
	if err != nil {
		return capture.Page{}, err
	}
	return c.Query(filter, offset, limit)
}

// CapturePacket decodes one packet of the open capture in full.
func (a *App) CapturePacket(no int) (capture.Detail, error) {
	c, err := a.openCapture()
	if err != nil {
		return capture.Detail{}, err
	}
	return c.Detail(no)
}

// CaptureClose frees the open capture (its packet list can be large).
func (a *App) CaptureClose() {
	a.mu.Lock()
	c := a.capture
	a.capture = nil
	a.mu.Unlock()
	if c != nil {
		c.Close()
	}
}

var keyFilter = []runtime.FileFilter{
	{DisplayName: "TLS-Schlüssel (Keylog *.log, *.txt, RSA-Schlüssel *.pem, *.key)", Pattern: "*.log;*.txt;*.pem;*.key"},
	{DisplayName: "Alle Dateien", Pattern: "*.*"},
}

// maxKeyFileSize matches what the capture package accepts.
const maxKeyFileSize = 32 << 20

// CaptureKeys loads a TLS key log (SSLKEYLOGFILE) or the server's RSA key
// (PEM) for the open capture (path "" = dialog) and decrypts again. nil when
// the dialog was cancelled. The keys stay in memory and are never written.
func (a *App) CaptureKeys(path string) (*capture.TLSSummary, error) {
	c, err := a.openCapture()
	if err != nil {
		return nil, err
	}
	if path == "" {
		path, err = runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "TLS-Schlüssel laden", Filters: keyFilter})
		if err != nil || path == "" {
			return nil, err
		}
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("Schlüsseldatei: %w", err)
	}
	if !st.Mode().IsRegular() || st.Size() > maxKeyFileSize {
		return nil, errors.New("Schlüsseldatei ist zu groß oder keine normale Datei")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("Schlüsseldatei: %w", err)
	}
	sum, err := c.LoadKeys(data)
	clear(data)
	if err != nil {
		return nil, err
	}
	return &sum, nil
}

// CaptureTLS lists the TLS connections of the open capture.
func (a *App) CaptureTLS() ([]capture.TLSSession, error) {
	c, err := a.openCapture()
	if err != nil {
		return nil, err
	}
	return c.TLSSessions(), nil
}

// CaptureTLSMessages shows what went through one decrypted connection.
func (a *App) CaptureTLSMessages(id int) ([]capture.TLSMessage, error) {
	c, err := a.openCapture()
	if err != nil {
		return nil, err
	}
	return c.TLSMessages(id)
}
