package store

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"easytty/internal/fsutil"
)

// Identity is a login kept once and used by many sessions and folders
// (Termius calls it so): change the password here and every session that
// uses it logs in with the new one. Its password is a secret (identitySecret).
type Identity struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	User    string `json:"user"`
	KeyPath string `json:"keyPath,omitempty"` // SSH only
	// HasPassword: a password is stored (filled in for the UI, never saved).
	HasPassword bool `json:"hasPassword,omitempty"`
}

const maxIdentities = 200

func identitySecret(id string) string { return "identity:" + id }

func (s snapshot) identityIndex(id string) int {
	for i, x := range s.Identities {
		if x.ID == id {
			return i
		}
	}
	return -1
}

// SaveIdentity creates (empty ID) or changes an identity. password nil keeps
// the stored one, "" removes it.
func (s *Store) SaveIdentity(in Identity, password *string) (Identity, error) {
	n := Identity{ID: in.ID, Name: clip(strings.TrimSpace(in.Name), maxGroupName), User: strings.TrimSpace(in.User), KeyPath: strings.TrimSpace(in.KeyPath)}
	if n.Name == "" {
		return Identity{}, errors.New("Name fehlt")
	}
	if strings.ContainsAny(n.User, "\r\n") {
		return Identity{}, errors.New("Benutzer ungültig")
	}
	var enc string
	if password != nil && *password != "" {
		if s.protector == nil {
			return Identity{}, errors.New("keine Verschlüsselung verfügbar")
		}
		c, err := s.protector.Protect([]byte(*password))
		if err != nil {
			return Identity{}, fmt.Errorf("Passwort verschlüsseln: %w", err)
		}
		enc = base64.StdEncoding.EncodeToString(c)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.data.clone()
	if n.ID == "" {
		if len(next.Identities) >= maxIdentities {
			return Identity{}, fmt.Errorf("höchstens %d Anmeldedaten", maxIdentities)
		}
		n.ID = fsutil.NewID()
		next.Identities = append(next.Identities, n)
	} else {
		i := next.identityIndex(n.ID)
		if i < 0 {
			return Identity{}, ErrNotFound
		}
		next.Identities[i] = n
	}
	if password != nil {
		if enc == "" {
			delete(next.Secrets, identitySecret(n.ID))
		} else {
			next.Secrets[identitySecret(n.ID)] = enc
		}
	}
	if err := s.commit(next); err != nil {
		return Identity{}, err
	}
	n.HasPassword = next.Secrets[identitySecret(n.ID)] != ""
	return n, nil
}

// DeleteIdentity removes an identity; sessions and folders that used it keep
// their own fields and fall back to their folders.
func (s *Store) DeleteIdentity(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.data.identityIndex(id)
	if i < 0 {
		return ErrNotFound
	}
	next := s.data.clone()
	next.Identities = append(next.Identities[:i:i], next.Identities[i+1:]...)
	delete(next.Secrets, identitySecret(id))
	for j := range next.Sessions {
		if next.Sessions[j].IdentityID == id {
			next.Sessions[j].IdentityID = ""
		}
	}
	for j, f := range next.Folders {
		if f.Defaults != nil && f.Defaults.IdentityID == id {
			d := *f.Defaults
			d.IdentityID = ""
			if d.empty() {
				next.Folders[j].Defaults = nil
			} else {
				next.Folders[j].Defaults = &d
			}
		}
	}
	return s.commit(next)
}
