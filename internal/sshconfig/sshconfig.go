// Package sshconfig reads an OpenSSH client config (~/.ssh/config) into
// easyTTY sessions: one per concrete Host alias, with HostName, User, Port,
// IdentityFile and ProxyJump.
package sshconfig

import (
	"bufio"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"easytty/internal/store"
)

// Entry is one importable host.
type Entry struct {
	Session store.Session
	Jump    string // alias of the jump host ("" = none); linked after the import
}

// Result is what a config file gave.
type Result struct {
	Entries []Entry
	Skipped []string // why some hosts or options were left out
}

type block struct {
	patterns []string
	opts     map[string]string // lower-case keyword → first value
}

// Parse reads a config. Wildcard hosts ("Host *", "Host 10.*") only give
// defaults; "Match" blocks and "Include" are not followed.
func Parse(r io.Reader) (Result, error) {
	var res Result
	var blocks []*block
	cur := &block{patterns: []string{"*"}, opts: map[string]string{}} // options before the first Host
	blocks = append(blocks, cur)
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	inMatch := false
	for sc.Scan() {
		key, val := splitLine(sc.Text())
		if key == "" {
			continue
		}
		switch key {
		case "host":
			inMatch = false
			cur = &block{patterns: strings.Fields(val), opts: map[string]string{}}
			blocks = append(blocks, cur)
			continue
		case "match":
			inMatch = true
			res.Skipped = append(res.Skipped, "„Match "+val+"“-Block nicht übernommen")
			continue
		case "include":
			res.Skipped = append(res.Skipped, "„Include "+val+"“ nicht gelesen")
			continue
		}
		if inMatch {
			continue
		}
		if _, ok := cur.opts[key]; !ok { // like ssh: the first value wins
			cur.opts[key] = val
		}
	}
	if err := sc.Err(); err != nil {
		return res, err
	}
	seen := map[string]bool{}
	for _, b := range blocks {
		for _, alias := range b.patterns {
			if strings.ContainsAny(alias, "*?!") || seen[strings.ToLower(alias)] {
				continue
			}
			seen[strings.ToLower(alias)] = true
			if e, why := entryFor(alias, blocks); why != "" {
				res.Skipped = append(res.Skipped, alias+": "+why)
			} else {
				res.Entries = append(res.Entries, e)
			}
		}
	}
	return res, nil
}

// splitLine gives the lower-case keyword and its value ("Key value" or "Key=value").
func splitLine(line string) (string, string) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", ""
	}
	i := strings.IndexAny(line, " \t=")
	if i < 0 {
		return strings.ToLower(line), ""
	}
	key := strings.ToLower(line[:i])
	val := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line[i:]), "="))
	return key, strings.Trim(val, `"`)
}

// matches: alias fits the block's patterns (with !negation), as ssh does.
func (b *block) matches(alias string) bool {
	ok := false
	for _, p := range b.patterns {
		neg := strings.HasPrefix(p, "!")
		m, _ := filepath.Match(strings.ToLower(strings.TrimPrefix(p, "!")), strings.ToLower(alias))
		if m && neg {
			return false
		}
		ok = ok || (m && !neg)
	}
	return ok
}

func entryFor(alias string, blocks []*block) (Entry, string) {
	opt := map[string]string{}
	for _, b := range blocks {
		if !b.matches(alias) {
			continue
		}
		for k, v := range b.opts {
			if _, ok := opt[k]; !ok {
				opt[k] = v
			}
		}
	}
	s := store.Session{Name: alias, Protocol: store.ProtocolSSH, Host: alias, Auth: store.AuthAuto}
	if h := opt["hostname"]; h != "" {
		if strings.Contains(h, "%") {
			return Entry{}, "HostName mit Platzhaltern (" + h + ") geht nicht"
		}
		s.Host = h
	}
	s.User = opt["user"]
	if p := opt["port"]; p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return Entry{}, fmt.Sprintf("Port %q ungültig", p)
		}
		s.Port = n
	}
	if k := opt["identityfile"]; k != "" && !strings.EqualFold(k, "none") {
		switch {
		case strings.HasPrefix(k, `\\`) || strings.HasPrefix(k, "//"):
			s.Notes = "Schlüssel auf einer Netzwerkfreigabe nicht übernommen: " + k
		case strings.Contains(k, "%"):
			s.Notes = "Schlüsselpfad mit Platzhaltern nicht übernommen: " + k
		default:
			s.Auth, s.KeyPath = store.AuthKey, k
		}
	}
	if v := opt["serveraliveinterval"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			s.KeepAlive = n
		}
	}
	e := Entry{Session: s}
	if j := opt["proxyjump"]; j != "" && !strings.EqualFold(j, "none") {
		first := strings.TrimSpace(strings.Split(j, ",")[0])
		if strings.ContainsAny(first, "@:") {
			s.Notes = strings.TrimSpace(s.Notes + "\nProxyJump " + j + " bitte als Sprung-Host-Session anlegen")
			e.Session = s
		} else {
			e.Jump = first
		}
	}
	return e, ""
}
