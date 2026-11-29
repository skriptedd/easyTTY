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
}

func (d FolderDefaults) clean() FolderDefaults {
	return FolderDefaults{User: strings.TrimSpace(d.User), StartCommand: cleanCommand(d.StartCommand),
		KeyPath: strings.TrimSpace(d.KeyPath), JumpID: strings.TrimSpace(d.JumpID)}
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

// inherits reports whether folder defaults apply to s at all.
func inherits(s Session) bool {
	switch s.Protocol {
	case ProtocolSSH, ProtocolSerial, ProtocolTelnet, "":
		return !s.NoInherit
	}
	return false
}

// Inherited says where the values a session takes from its folders come from:
// field ("user", "password", "startCommand", "keyPath", "jumpId") → folder name.
type Inherited map[string]string

// resolve fills the empty login fields of s from the folders above it and
// reports which folder gave which field. Must run under the store lock.
func (d snapshot) resolve(s Session) (Session, Inherited) {
	from := Inherited{}
	if !inherits(s) {
		return s, from
	}
	out := s
	ssh := s.Protocol == ProtocolSSH || s.Protocol == ""
	needPw := d.Secrets[s.ID] == ""
	for id, n := s.FolderID, 0; id != "" && n < 100; n++ {
		i := d.folderIndex(id)
		if i < 0 {
			break
		}
		f := d.Folders[i]
		if f.Defaults != nil {
			def := *f.Defaults
			if out.User == "" && def.User != "" {
				out.User, from["user"] = def.User, f.Name
			}
			if out.StartCommand == "" && def.StartCommand != "" {
				out.StartCommand, from["startCommand"] = def.StartCommand, f.Name
			}
			if ssh && out.KeyPath == "" && def.KeyPath != "" {
				out.KeyPath, from["keyPath"] = def.KeyPath, f.Name
				if out.Auth == AuthAuto || out.Auth == "" {
					out.Auth = AuthKey
				}
			}
			// A jump host never jumps through itself.
			if ssh && out.JumpID == "" && def.JumpID != "" && def.JumpID != s.ID && d.sessionIndex(def.JumpID) >= 0 {
				out.JumpID, from["jumpId"] = def.JumpID, f.Name
			}
		}
		if needPw && d.Secrets[folderSecret(f.ID)] != "" {
			needPw, from["password"] = false, f.Name
		}
		id = f.ParentID
	}
	if from["password"] != "" {
		out.HasPassword = true
	}
	return out, from
}

// passwordSecret is the stored secret a session logs in with: its own, else
// the one of the nearest folder above that has one.
func (d snapshot) passwordSecret(id string) string {
	if enc := d.Secrets[id]; enc != "" {
		return enc
	}
	i := d.sessionIndex(id)
	if i < 0 || !inherits(d.Sessions[i]) {
		return ""
	}
	for fid, n := d.Sessions[i].FolderID, 0; fid != "" && n < 100; n++ {
		if enc := d.Secrets[folderSecret(fid)]; enc != "" {
			return enc
		}
		j := d.folderIndex(fid)
		if j < 0 {
			break
		}
		fid = d.Folders[j].ParentID
	}
	return ""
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
