//go:build windows

package main

import (
	"unsafe"

	"easytty/internal/rdpview"
)

var procFlashWindowEx = winUser32.NewProc("FlashWindowEx")

const (
	flashwTray       = 0x2 // the taskbar button
	flashwTimerNoFG  = 0xC // until the window comes to the front
	flashwTrayUntilF = flashwTray | flashwTimerNoFG
)

type flashInfo struct {
	Size    uint32
	Hwnd    uintptr
	Flags   uint32
	Count   uint32
	Timeout uint32
}

// flashTaskbar lets easyTTY's taskbar button blink until the window is in
// front again – the Windows way to say "something here is done", without a
// notification registered in the system.
func flashTaskbar() {
	hwnd, err := rdpview.MainWindow()
	if err != nil {
		return
	}
	fi := flashInfo{Hwnd: hwnd, Flags: flashwTrayUntilF}
	fi.Size = uint32(unsafe.Sizeof(fi))
	procFlashWindowEx.Call(uintptr(unsafe.Pointer(&fi)))
}
