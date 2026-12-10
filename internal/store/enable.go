package store

// The enable password of a session (privileged mode on network devices),
// stored encrypted next to its login password.

func enableSecret(id string) string { return "enable:" + id }

// SetEnablePassword stores (or with "" removes) a session's enable password.
func (s *Store) SetEnablePassword(id, password string) error {
	enc, err := s.encryptSecret(password, "Enable-Passwort")
	if err != nil {
		return err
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
	return s.decryptSecret(enc, "Enable-Passwort")
}
