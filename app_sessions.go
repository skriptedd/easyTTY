package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"

	"easytty/internal/conn"
	"easytty/internal/putty"
	"easytty/internal/store"
)

// GetTree returns all folders and sessions.
func (a *App) GetTree() store.Tree { return a.store.Tree() }

// SaveSession creates or updates a session. password: nil = unchanged,
// "" = remove stored password, otherwise store it encrypted.
func (a *App) SaveSession(s store.Session, password *string) (store.Session, error) {
	saved, err := a.store.SaveSession(a.applyNaming(s))
	if err != nil {
		return store.Session{}, err
	}
	if password != nil {
		if err := a.store.SetPassword(saved.ID, *password); err != nil {
			return saved, err
		}
	}
	return a.store.Session(saved.ID)
}

// SaveFolderDefaults sets the login a folder hands down to its SSH and serial
// sessions (see store.FolderDefaults); password nil keeps, "" removes it.
func (a *App) SaveFolderDefaults(folderID string, d store.FolderDefaults, password *string) (store.Folder, error) {
	f, err := a.store.SaveFolderDefaults(folderID, d, password)
	if err == nil {
		a.emit("sessions:changed", nil)
	}
	return f, err
}

// SaveIdentity creates or changes saved credentials (see store.Identity);
// password nil keeps, "" removes the stored one.
func (a *App) SaveIdentity(in store.Identity, password *string) (store.Identity, error) {
	n, err := a.store.SaveIdentity(in, password)
	if err == nil {
		a.emit("sessions:changed", nil)
	}
	return n, err
}

// DeleteIdentity removes saved credentials; their sessions fall back to their folders.
func (a *App) DeleteIdentity(id string) error {
	err := a.store.DeleteIdentity(id)
	if err == nil {
		a.emit("sessions:changed", nil)
	}
	return err
}

// InheritedFrom names, per field, the folder a session takes it from
// ("user", "password", "keyPath", "jumpId" → folder name).
func (a *App) InheritedFrom(sessionID string) store.Inherited {
	return a.store.InheritedFrom(sessionID)
}

// DeleteSession removes a session.
func (a *App) DeleteSession(id string) error { return a.store.DeleteSession(id) }

// DuplicateSession copies a session (the copy's name follows the naming scheme).
func (a *App) DuplicateSession(id string) (store.Session, error) {
	dup, err := a.store.DuplicateSession(id)
	if err != nil {
		return dup, err
	}
	if named := a.applyNaming(dup); named.Name != dup.Name {
		return a.store.SaveSession(named)
	}
	return dup, nil
}

// applyNaming formats the session name with the global naming scheme.
// Normalize first, so a name defaulted from host/COM port is formatted too.
func (a *App) applyNaming(s store.Session) store.Session {
	out := s.Normalize()
	if formatted := a.GetSettings().FormatName(out.Name); formatted != "" {
		out.Name = formatted
	}
	return out
}

// FormatSessionName previews the naming scheme (session editor hint).
func (a *App) FormatSessionName(name string) string { return a.GetSettings().FormatName(name) }

// ApplyNamingToAll renames every saved session to the current scheme.
// Returns how many names changed.
func (a *App) ApplyNamingToAll() (int, error) {
	changed := 0
	var failed []string
	for _, s := range a.store.Tree().Sessions {
		named := a.applyNaming(s)
		if named.Name == s.Name {
			continue
		}
		// One session that cannot be saved must not stop the others.
		if _, err := a.store.SaveSession(named); err != nil {
			failed = append(failed, fmt.Sprintf("„%s“: %v", s.Name, err))
			continue
		}
		changed++
	}
	if len(failed) > 0 {
		return changed, fmt.Errorf("%d umbenannt, nicht möglich bei %s", changed, strings.Join(failed, "; "))
	}
	return changed, nil
}

// MoveSession moves a session to a folder ("" = root).
func (a *App) MoveSession(id, folderID string) error { return a.store.MoveSession(id, folderID) }

// MoveSessions puts several sessions into a folder ("" = root) at once.
func (a *App) MoveSessions(ids []string, folderID string) error {
	return a.store.MoveSessions(ids, folderID)
}

// CopySessions copies sessions (with stored passwords) into a folder.
func (a *App) CopySessions(ids []string, folderID string) ([]store.Session, error) {
	return a.store.CopySessions(ids, folderID)
}

// SaveFolder creates or renames a folder.
func (a *App) SaveFolder(f store.Folder) (store.Folder, error) { return a.store.SaveFolder(f) }

// SaveFolderLayout stores which session opens in which tile (nil = remove).
func (a *App) SaveFolderLayout(id string, l *store.Layout) (store.Folder, error) {
	return a.store.SaveFolderLayout(id, l)
}

// MoveFolder re-parents a folder.
func (a *App) MoveFolder(id, parentID string) error { return a.store.MoveFolder(id, parentID) }

// DeleteFolder removes a folder; contents move up one level.
// DeleteFolder removes a folder; withSessions also deletes every session and
// subfolder inside, otherwise they move one level up.
func (a *App) DeleteFolder(id string, withSessions bool) error {
	if withSessions {
		return a.store.DeleteFolderWithSessions(id)
	}
	return a.store.DeleteFolder(id)
}

// DeleteSessions removes several sessions at once.
func (a *App) DeleteSessions(ids []string) error { return a.store.DeleteSessions(ids) }

// ImportResult summarises an import.
type ImportResult struct {
	Imported int `json:"imported"`
	Skipped  int `json:"skipped"`
}

// ImportPutty imports all saved PuTTY sessions into the folder "PuTTY Import".
func (a *App) ImportPutty() (ImportResult, error) {
	sessions, skipped, err := putty.LoadSessions()
	if err != nil {
		return ImportResult{}, err
	}
	for i := range sessions {
		sessions[i] = a.applyNaming(sessions[i])
	}
	n, err := a.store.Import("PuTTY Import", sessions)
	return ImportResult{Imported: n, Skipped: skipped + len(sessions) - n}, err
}

// GetSettings returns the global preferences with the log folder filled in.
// settingsForUpdate loads settings for a read-modify-write; an unreadable or
// damaged settings.json is not overwritten with defaults (that would wipe the
// MCP token, log folder …).
func (a *App) settingsForUpdate() (store.Settings, error) {
	s, err := store.LoadSettings(a.settingsPath)
	if err != nil {
		return s, fmt.Errorf("Einstellungen nicht lesbar, nichts gespeichert: %w", err)
	}
	return s, nil
}

// updateSettings runs one read-modify-write of settings.json under a lock, so
// two writers (dialog, MCP token, import) cannot undo each other's change.
func (a *App) updateSettings(change func(store.Settings) (store.Settings, error)) (store.Settings, error) {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	cur, err := a.settingsForUpdate()
	if err != nil {
		return cur, err
	}
	next, err := change(cur)
	if err != nil {
		return cur, err
	}
	return store.SaveSettings(a.settingsPath, next)
}

func (a *App) GetSettings() store.Settings {
	s, err := store.LoadSettings(a.settingsPath)
	if err == nil {
		keep := s
		a.lastSettings.Store(&keep)
	} else if last := a.lastSettings.Load(); last != nil {
		// Unreadable for a moment (being saved, scanned): not the defaults, they
		// would e.g. switch logging back on.
		s = *last
	}
	return a.withDirs(s)
}

// SaveSettings persists the global preferences.
func (a *App) SaveSettings(s store.Settings) (store.Settings, error) {
	saved, err := a.updateSettings(func(cur store.Settings) (store.Settings, error) {
		if s.McpToken == "" { // the UI never needs to send the token back
			s.McpToken = cur.McpToken
		}
		return a.storableDirs(s), nil
	})
	if err == nil {
		keep := saved
		a.lastSettings.Store(&keep)
		saved = a.withDirs(saved)
		a.applyMCP()
		if h := a.runningRDP(); h != nil {
			h.SetAppKeys(saved.AltShortcuts)
		}
	}
	return saved, err
}

// defaultLogDir is <Dokumente>\easyTTY\Logs, using the real Documents folder
// (which may be redirected, e.g. to OneDrive).
func defaultLogDir(home string) string {
	docs, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0)
	if err != nil || docs == "" {
		docs = filepath.Join(home, "Documents")
	}
	return filepath.Join(docs, appName, "Logs")
}

// PickLogDir opens a folder dialog for the global log folder.
func (a *App) PickLogDir(current string) (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Ordner für Session-Logs", DefaultDirectory: current, CanCreateDirectories: true,
	})
}

// ListSerialPorts returns available COM ports with device names.
func (a *App) ListSerialPorts() ([]conn.SerialPortInfo, error) { return conn.SerialPortInfos() }

// PickKeyFile opens a file dialog for a private key.
func (a *App) PickKeyFile() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Privaten Schlüssel wählen",
		DefaultDirectory: a.home + `\.ssh`,
		ShowHiddenFiles:  true,
	})
}

// PickLogFile opens a save dialog for a session log path.
func (a *App) PickLogFile() (string, error) {
	return runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Log-Datei",
		DefaultFilename: "{session}_{date}_{time}.log",
	})
}

// defaultUserDir returns <Dokumente>\easyTTY\<sub>, or <portable>\<sub> in portable mode.
func (a *App) defaultUserDir(sub string) string {
	if a.portable {
		return filepath.Join(a.dir, sub)
	}
	return filepath.Join(filepath.Dir(defaultLogDir(a.home)), sub)
}

// defaultLogDir is the log folder used when the settings name none:
// next to the exe in portable mode, otherwise in the user's Documents.
func (a *App) defaultLogDir() string { return a.defaultUserDir("Logs") }

// PatchSessions changes the given fields for all sessions of a folder ("" =
// top level; recursive includes subfolders, "" + recursive = every session).
func (a *App) PatchSessions(folderID string, recursive bool, p store.SessionPatch) (int, error) {
	return a.store.PatchSessions(folderID, recursive, p)
}

// DefaultHighlights returns the highlight rules of a fresh installation
// ("Standard wiederherstellen" in the settings).
func (a *App) DefaultHighlights() []store.Highlight { return store.DefaultHighlights() }

// DefaultDeviceGroups returns the device groups of a fresh installation
// ("Standard wiederherstellen" in the settings).
func (a *App) DefaultDeviceGroups() []store.DeviceGroup { return store.DefaultDeviceGroups() }

// SetEnablePassword stores the enable password of a session ("" removes it).
// After the login, tasks, start commands and AI runs send "enable" and this
// password when the device shows a ">" prompt.
func (a *App) SetEnablePassword(id, password string) error {
	return a.store.SetEnablePassword(id, password)
}
