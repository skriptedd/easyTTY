//go:build !windows

package main

// The taskbar only blinks on Windows.
func flashTaskbar() {}
