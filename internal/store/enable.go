package store

import (
	"encoding/base64"
	"errors"
	"fmt"
)

// The enable password of a session (privileged mode on network devices),
// stored encrypted next to its login password.

func enableSecret(id string) string { return "enable:" + id }

// SetEnablePassword stores (or with "" removes) a session's enable password.
func (s *Store) SetEnablePassword(id, password string) error {
	var enc string
	if password != "" {
		if s.protector == nil {
			return errors.New("keine Verschlüsselung verfügbar")
		}
		c, err := s.protector.Protect([]byte(password))
		if err != nil {
			return fmt.Errorf("Enable-Passwort verschlüsseln: %w", err)
		}
		enc = base64.StdEncoding.EncodeToString(c)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.sessionIndex(id) < 0 {
		return ErrNotFound
	}
	next := s.data.clone()
	if enc == "" {
		delete(next.Secrets, enableSecret(id))
	} else {
		if next.Secrets == nil {
			next.Secrets = map[string]string{}
		}
		next.Secrets[enableSecret(id)] = enc
	}
	return s.commit(next)
}

// EnablePassword returns a session's enable password ("" = none stored).
func (s *Store) EnablePassword(id string) (string, error) {
	s.mu.Lock()
	enc := ""
	if s.data.sessionIndex(id) >= 0 {
		enc = s.data.Secrets[enableSecret(id)]
	}
	s.mu.Unlock()
	if enc == "" {
		return "", nil
	}
	if s.protector == nil {
		return "", errors.New("keine Verschlüsselung verfügbar")
	}
	c, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", fmt.Errorf("Enable-Passwort beschädigt: %w", err)
	}
	p, err := s.protector.Unprotect(c)
	if err != nil {
		return "", fmt.Errorf("Enable-Passwort entschlüsseln: %w", err)
	}
	return string(p), nil
}
