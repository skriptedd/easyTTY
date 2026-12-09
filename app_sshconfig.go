package main

import (
	"errors"
	"os"
	"path/filepath"

	"easytty/internal/sshconfig"
	"easytty/internal/store"
)

// sshConfigFolder is where imported OpenSSH hosts go (like "PuTTY Import").
const sshConfigFolder = "SSH-Config Import"

// maxSSHConfig keeps a stray huge file from being read.
const maxSSHConfig = 4 << 20

// SSHConfigResult summarises an import of ~/.ssh/config.
type SSHConfigResult struct {
	ImportResult
	NotFound bool     `json:"notFound"` // no config at the given place
	Path     string   `json:"path"`
	Linked   int      `json:"linked"` // ProxyJump turned into a jump host
	Notes    []string `json:"notes"`  // hosts and options left out
}

// ImportSSHConfig reads an OpenSSH client config (path "" = ~/.ssh/config)
// into the folder "SSH-Config Import"; ProxyJump to another host of the file
// becomes its jump host.
func (a *App) ImportSSHConfig(path string) (SSHConfigResult, error) {
	if path == "" {
		if a.home == "" {
			return SSHConfigResult{NotFound: true}, nil
		}
		path = filepath.Join(a.home, ".ssh", "config")
	}
	res := SSHConfigResult{Path: path}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		res.NotFound = true
		return res, nil
	}
	if err != nil {
		return res, err
	}
	if info.Size() > maxSSHConfig {
		return res, errors.New("Die SSH-Config ist zu groß (über 4 MB)")
	}
	f, err := os.Open(path)
	if err != nil {
		return res, err
	}
	defer f.Close()
	parsed, err := sshconfig.Parse(f)
	if err != nil {
		return res, err
	}
	res.Notes = parsed.Skipped
	sessions := make([]store.Session, len(parsed.Entries))
	nameOf := map[string]string{} // alias → name after the naming scheme
	for i, e := range parsed.Entries {
		sessions[i] = a.applyNaming(e.Session)
		nameOf[e.Session.Name] = sessions[i].Name
	}
	n, err := a.store.Import(sshConfigFolder, sessions)
	res.Imported, res.Skipped = n, len(sessions)-n
	if err != nil {
		return res, err
	}
	res.Linked = a.linkSSHJumps(parsed.Entries, nameOf)
	return res, nil
}

// linkSSHJumps sets the jump host of imported sessions whose ProxyJump names
// another host of the same file; sessions that have one already keep it.
func (a *App) linkSSHJumps(entries []sshconfig.Entry, nameOf map[string]string) int {
	tree := a.store.Tree()
	folderID := ""
	for _, f := range tree.Folders {
		if f.ParentID == "" && f.Name == sshConfigFolder {
			folderID = f.ID
		}
	}
	byName := map[string]store.Session{}
	for _, s := range tree.Sessions {
		if s.FolderID == folderID {
			byName[s.Name] = s
		}
	}
	linked := 0
	for _, e := range entries {
		if e.Jump == "" {
			continue
		}
		src, ok := byName[nameOf[e.Session.Name]]
		jump, ok2 := byName[nameOf[e.Jump]]
		if !ok || !ok2 || src.JumpID != "" || src.ID == jump.ID {
			continue
		}
		src.JumpID = jump.ID
		if _, err := a.store.SaveSession(src); err == nil {
			linked++
		}
	}
	return linked
}
