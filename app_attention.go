package main

// Attention makes the taskbar button blink until easyTTY is in front again.
// The frontend calls it when a long job finishes while the window is in the
// background (a paste, a task, a firmware transfer, a device that came back).
func (a *App) Attention() { flashTaskbar() }
