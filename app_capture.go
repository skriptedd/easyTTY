package main

import (
	"errors"

	"easytty/internal/capture"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

var captureFilter = []runtime.FileFilter{{DisplayName: "Mitschnitte (*.pcap, *.pcapng, *.cap)", Pattern: "*.pcap;*.pcapng;*.cap"}}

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
	a.capture = c
	a.mu.Unlock()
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
	a.capture = nil
	a.mu.Unlock()
}
