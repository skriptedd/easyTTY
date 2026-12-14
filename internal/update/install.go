package update

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// Installing a new exe: the running program cannot overwrite itself, so it
// downloads the new version next to itself and quits; the new version then
// runs once as a helper (see FinishUpdate in the app) and writes itself into
// the old file. The file easyTTY.exe is never renamed or deleted: a taskbar
// pin or shortcut that points at it keeps working (Windows drops pins whose
// target is renamed away).

const unlockPoll = 200 * time.Millisecond

// unlockWait is how long the helper waits for the old process to release
// easyTTY.exe for an in-place overwrite before falling back to rename-replace.
var unlockWait = 6 * time.Second

// openForWrite is a hook so tests can simulate a locked executable.
var openForWrite = func(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDWR, 0)
}

// OldName is where the previous version is kept for going back.
func OldName(exe string) string {
	return strings.TrimSuffix(exe, ".exe") + ".old.exe"
}

// NewName is where the downloaded version waits until the old one has quit.
func NewName(exe string) string {
	return strings.TrimSuffix(exe, ".exe") + ".new.exe"
}

// OverwriteExe copies the previous exe to OldName(exe), then writes src into
// exe in place. It waits briefly until exe can be opened for writing (the old
// process has quit). If another process (e.g. a second instance, --mcp bridge
// or antivirus scanner) keeps holding a handle on exe, it falls back to
// renaming exe aside and copying src into its place — which Windows permits
// even for a running executable.
func OverwriteExe(exe, src string) error {
	deadline := time.Now().Add(unlockWait)
	var target *os.File
	var lastErr error
	for {
		f, err := openForWrite(exe)
		if err == nil {
			target = f
			break
		}
		lastErr = err
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("easyTTY.exe nicht gefunden: %w", err)
		}
		if time.Now().After(deadline) {
			return replaceByRename(exe, src, lastErr)
		}
		time.Sleep(unlockPoll)
	}
	defer target.Close()
	if err := copyInto(OldName(exe), target); err != nil {
		return fmt.Errorf("alte Version nicht gesichert, nichts geändert: %w", err)
	}
	if err := writeFrom(target, src); err != nil {
		if back := writeFrom(target, OldName(exe)); back != nil {
			return fmt.Errorf("Update fehlgeschlagen (%v), die vorige Version liegt unter %s", err, OldName(exe))
		}
		return fmt.Errorf("Update fehlgeschlagen, vorige Version bleibt: %w", err)
	}
	return nil
}

// replaceByRename moves a locked exe to OldName(exe) and copies src to exe.
// Windows allows renaming a running/mapped executable even when O_RDWR fails
// with ERROR_SHARING_VIOLATION.
func replaceByRename(exe, src string, lockErr error) error {
	old := OldName(exe)
	if err := clearPath(old); err != nil {
		return fmt.Errorf("easyTTY.exe ist noch in Benutzung (%v) und %s ließ sich nicht räumen: %w", lockErr, old, err)
	}
	if err := os.Rename(exe, old); err != nil {
		return fmt.Errorf("easyTTY.exe ist noch in Benutzung: %w", lockErr)
	}
	if err := copyFile(exe, src); err != nil {
		_ = os.Remove(exe)
		if back := os.Rename(old, exe); back != nil {
			return fmt.Errorf("Update fehlgeschlagen (%v), die vorige Version liegt unter %s", err, old)
		}
		return fmt.Errorf("Update fehlgeschlagen, vorige Version bleibt: %w", err)
	}
	return nil
}

// clearPath removes dst, or moves it aside if another process still holds it.
func clearPath(dst string) error {
	err := os.Remove(dst)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	aside := fmt.Sprintf("%s.%d", dst, time.Now().UnixNano())
	if rerr := os.Rename(dst, aside); rerr == nil {
		return nil
	}
	return err
}

func copyFile(dst, src string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

// copyInto writes the content of src (read from the start) to a new file dst.
func copyInto(dst string, src *os.File) error {
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, src)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if err := clearPath(dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// writeFrom replaces the content of the open file f with the file at src.
func writeFrom(f *os.File, src string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := f.Truncate(0); err != nil {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err := io.Copy(f, in); err != nil {
		return err
	}
	return f.Sync()
}
