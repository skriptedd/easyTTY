package store

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// IdentityLogin finds saved login data by name (case ignored) for a quick
// connect like "ops@sw1": its user, key file and decrypted password.
// ok=false when no identity has that name.
func (s *Store) IdentityLogin(name string) (n Identity, password string, ok bool, err error) {
	s.mu.Lock()
	enc := ""
	for _, x := range s.data.Identities {
		if strings.EqualFold(strings.TrimSpace(x.Name), strings.TrimSpace(name)) {
			n, ok = x, true
			enc = s.data.Secrets[identitySecret(x.ID)]
			break
		}
	}
	s.mu.Unlock()
	if !ok || enc == "" {
		return n, "", ok, nil
	}
	if s.protector == nil {
		return n, "", ok, errors.New("keine Verschlüsselung verfügbar")
	}
	c, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return n, "", ok, fmt.Errorf("Passwort beschädigt: %w", err)
	}
	p, err := s.protector.Unprotect(c)
	if err != nil {
		return n, "", ok, fmt.Errorf("Passwort entschlüsseln: %w", err)
	}
	n.HasPassword = true
	return n, string(p), ok, nil
}
