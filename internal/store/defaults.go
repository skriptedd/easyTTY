package store

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// FolderDefaults are the login a folder hands down to its SSH and serial
// sessions, subfolders included: a session that leaves a field empty takes
// it from the nearest folder above that has it (like groups in Termius).
// The folder's password is a secret like a session's (key folderSecret).
type FolderDefaults struct {
	User string `json:"user,omitempty"`
	// StartCommand is typed after connecting (SSH, serial, telnet), see Session.StartCommand.
	StartCommand string `json:"startCommand,omitempty"`
	KeyPath      string `json:"keyPath,omitempty"` // SSH only
	JumpID       string `json:"jumpId,omitempty"`  // SSH only
	// IdentityID: saved credentials for whatever the fields above leave empty.
	IdentityID string `json:"identityId,omitempty"`
}

func (d FolderDefaults) clean() FolderDefaults {
	return FolderDefaults{User: strings.TrimSpace(d.User), StartCommand: cleanCommand(d.StartCommand),
		KeyPath: strings.TrimSpace(d.KeyPath), JumpID: strings.TrimSpace(d.JumpID), IdentityID: strings.TrimSpace(d.IdentityID)}
}

func (d FolderDefaults) empty() bool { return d == FolderDefaults{} }

// cleanCommand trims every line of a start command and drops empty ones.
func cleanCommand(c string) string {
	var lines []string
	for _, l := range strings.Split(strings.ReplaceAll(c, "\r", ""), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}

// folderSecret is the key of a folder's password in Secrets (session IDs never contain ':').
func folderSecret(id string) string { return "folder:" + id }

// inherits reports whether identities and folder defaults can apply to s at all.
func inherits(s Session) bool {
	switch s.Protocol {
	case ProtocolSSH, ProtocolSerial, ProtocolTelnet, ProtocolRDP, "":
		return true
	}
	return false
}

// Inherited says where the values a session takes from its identity and folders
// come from: field ("user", "password", "startCommand", "keyPath", "jumpId") →
// "Ordner Halle 3" or "Anmeldedaten Netzwerk-Admin".
type Inherited map[string]string

// credSource is one place login fields can come from: the session's
// identity, a folder's defaults or a folder's identity.
type credSource struct {
	label                        string // "Ordner Halle 3", "Anmeldedaten Netzwerk-Admin"
	user, keyPath, start, jumpID string
	secretKey                    string // where its password is stored
	own                          bool   // the session's own identity, not one from a folder
}

// sources lists, nearest first, where an empty field of s is filled from.
func (d snapshot) sources(s Session) []credSource {
	var out []credSource
	identity := func(id string) {
		if i := d.identityIndex(id); id != "" && i >= 0 {
			n := d.Identities[i]
			out = append(out, credSource{label: "Anmeldedaten " + n.Name, user: n.User, keyPath: n.KeyPath, secretKey: identitySecret(n.ID)})
		}
	}
	identity(s.IdentityID)
	if len(out) > 0 {
		out[0].own = true
	}
	// RDP: only the identity picked for the session. Folder defaults are
	// device logins (admin on the switches), not the Windows account.
	if s.NoInherit || s.Protocol == ProtocolRDP {
		return out // the session's own identity still counts, its folders do not
	}
	for id, n := s.FolderID, 0; id != "" && n < 100; n++ {
		i := d.folderIndex(id)
		if i < 0 {
			break
		}
		f := d.Folders[i]
		src := credSource{label: "Ordner " + f.Name, secretKey: folderSecret(f.ID)}
		if f.Defaults != nil {
			src.user, src.keyPath, src.start, src.jumpID = f.Defaults.User, f.Defaults.KeyPath, f.Defaults.StartCommand, f.Defaults.JumpID
		}
		out = append(out, src)
		if f.Defaults != nil {
			identity(f.Defaults.IdentityID)
		}
		id = f.ParentID
	}
	return out
}

// resolve fills the empty login fields of s from its identity and the
// folders above it, and reports where each came from. Must run under the lock.
func (d snapshot) resolve(s Session) (Session, Inherited) {
	out, from, _ := d.resolveLogin(s)
	return out, from
}

// resolveLogin is resolve plus the key of the secret the session logs in with
// ("" = none). A password is only taken from a source whose user is the one
// the session ends up with (or that names no user): the folder admin's
// password never goes out as another user's.
func (d snapshot) resolveLogin(s Session) (Session, Inherited, string) {
	from := Inherited{}
	if !inherits(s) {
		if d.Secrets[s.ID] != "" {
			return s, from, s.ID
		}
		return s, from, ""
	}
	out := s
	ssh := s.Protocol == ProtocolSSH || s.Protocol == ""
	srcs := d.sources(s)
	// An inherited key makes "auto" key-only – unless a password applies:
	// then it stays auto (key first, then the password) instead of locking it out.
	promoted := false
	for _, src := range srcs {
		if out.User == "" && src.user != "" {
			out.User, from["user"] = src.user, src.label
		}
		if out.StartCommand == "" && src.start != "" {
			out.StartCommand, from["startCommand"] = src.start, src.label
		}
		if ssh && out.KeyPath == "" && src.keyPath != "" {
			out.KeyPath, from["keyPath"] = src.keyPath, src.label
			if out.Auth == AuthAuto || out.Auth == "" {
				out.Auth, promoted = AuthKey, true
			}
		}
		// A jump host never jumps through itself.
		if ssh && out.JumpID == "" && src.jumpID != "" && src.jumpID != s.ID && d.isSSHSession(src.jumpID) {
			out.JumpID, from["jumpId"] = src.jumpID, src.label
		}
	}
	if d.Secrets[s.ID] != "" {
		if promoted {
			out.Auth = s.Auth
		}
		return out, from, s.ID
	}
	for _, src := range srcs {
		if d.Secrets[src.secretKey] == "" || (src.user != "" && src.user != out.User) {
			continue
		}
		// Telnet sends the password in clear: a folder's (usually the SSH admin's)
		// never goes there, only one picked for this very session.
		if s.Protocol == ProtocolTelnet && !src.own {
			continue
		}
		from["password"] = src.label
		out.HasPassword = true
		if promoted {
			out.Auth = s.Auth
		}
		return out, from, src.secretKey
	}
	return out, from, ""
}

// isSSHSession: id names a saved SSH session (a possible jump host).
func (d snapshot) isSSHSession(id string) bool {
	i := d.sessionIndex(id)
	return i >= 0 && (d.Sessions[i].Protocol == ProtocolSSH || d.Sessions[i].Protocol == "")
}

// passwordSecret is the stored secret a session logs in with (see resolveLogin).
func (d snapshot) passwordSecret(id string) string {
	i := d.sessionIndex(id)
	if i < 0 {
		return "" // not a session: identity and folder secrets are never handed out by id
	}
	_, _, key := d.resolveLogin(d.Sessions[i])
	if key == "" {
		return ""
	}
	return d.Secrets[key]
}

// ConnectSession is a session as it connects: its empty login fields filled
// from its folders (see FolderDefaults). Editors use Session, not this.
func (s *Store) ConnectSession(id string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.data.sessionIndex(id)
	if i < 0 {
		return Session{}, ErrNotFound
	}
	out := s.data.Sessions[i]
	out.HasPassword = s.data.Secrets[id] != ""
	out.HasEnable = s.data.Secrets[enableSecret(id)] != ""
	out, _ = s.data.resolve(out)
	return out, nil
}

// InheritedFrom tells the editor which fields of a session come from which folder.
func (s *Store) InheritedFrom(id string) Inherited {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.data.sessionIndex(id)
	if i < 0 {
		return Inherited{}
	}
	_, from := s.data.resolve(s.data.Sessions[i])
	return from
}

// SaveFolderDefaults sets a folder's defaults. password nil keeps the stored
// one, "" removes it.
func (s *Store) SaveFolderDefaults(id string, d FolderDefaults, password *string) (Folder, error) {
	d = d.clean()
	if strings.ContainsAny(d.User, "\r\n") {
		return Folder{}, errors.New("Benutzer ungültig")
	}
	if len(d.StartCommand) > MaxStartCommand {
		return Folder{}, fmt.Errorf("Startbefehl ist zu lang (höchstens %d Zeichen)", MaxStartCommand)
	}
	var enc string
	if password != nil && *password != "" {
		if s.protector == nil {
			return Folder{}, errors.New("keine Verschlüsselung verfügbar")
		}
		c, err := s.protector.Protect([]byte(*password))
		if err != nil {
			return Folder{}, fmt.Errorf("Passwort verschlüsseln: %w", err)
		}
		enc = base64.StdEncoding.EncodeToString(c)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.data.folderIndex(id)
	if i < 0 {
		return Folder{}, ErrNotFound
	}
	if d.IdentityID != "" && s.data.identityIndex(d.IdentityID) < 0 {
		return Folder{}, fmt.Errorf("Anmeldedaten: %w", ErrNotFound)
	}
	if d.JumpID != "" {
		j := s.data.sessionIndex(d.JumpID)
		if j < 0 || s.data.Sessions[j].Protocol != ProtocolSSH {
			return Folder{}, errors.New("Sprung-Host muss eine gespeicherte SSH-Session sein")
		}
	}
	next := s.data.clone()
	f := next.Folders[i]
	if d.empty() {
		f.Defaults = nil
	} else {
		f.Defaults = &d
	}
	next.Folders[i] = f
	if password != nil {
		if enc == "" {
			delete(next.Secrets, folderSecret(id))
		} else {
			next.Secrets[folderSecret(id)] = enc
		}
	}
	if err := s.commit(next); err != nil {
		return Folder{}, err
	}
	f.HasPassword = next.Secrets[folderSecret(id)] != ""
	return f, nil
}
