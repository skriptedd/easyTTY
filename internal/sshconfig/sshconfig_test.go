package sshconfig

import (
	"strings"
	"testing"

	"easytty/internal/store"
)

const sample = `
# comment
Host bastion
    HostName jump.example
    User ops
    Port 2222
    IdentityFile ~/.ssh/id_ed25519

Host sw1 sw2
    User admin
    ProxyJump bastion

Host sw1
    HostName 10.0.0.1
    User ignored-later-value

Host web
    HostName=192.0.2.10
    ProxyJump root@other:22

Host share
    HostName 10.0.0.5
    IdentityFile \\server\keys\id

Match host db*
    User dbadmin

Host *.lab *
    User default
    ServerAliveInterval 30
    Port 22

Include ~/.ssh/more
`

func TestParse(t *testing.T) {
	res, err := Parse(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]Entry{}
	for _, e := range res.Entries {
		by[e.Session.Name] = e
	}
	if len(by) != 5 {
		t.Fatalf("entries: %v", by)
	}
	b := by["bastion"].Session
	if b.Host != "jump.example" || b.User != "ops" || b.Port != 2222 || b.Auth != store.AuthKey || b.KeyPath != "~/.ssh/id_ed25519" || b.KeepAlive != 30 {
		t.Errorf("bastion: %+v", b)
	}
	sw1 := by["sw1"]
	if sw1.Session.Host != "10.0.0.1" || sw1.Session.User != "admin" || sw1.Jump != "bastion" || sw1.Session.Port != 22 {
		t.Errorf("sw1 (first value wins, defaults from Host *): %+v jump %q", sw1.Session, sw1.Jump)
	}
	if sw2 := by["sw2"]; sw2.Session.Host != "sw2" || sw2.Jump != "bastion" {
		t.Errorf("sw2: %+v", sw2)
	}
	if web := by["web"]; web.Jump != "" || !strings.Contains(web.Session.Notes, "ProxyJump") || web.Session.Host != "192.0.2.10" {
		t.Errorf("web: %+v", web)
	}
	if sh := by["share"].Session; sh.KeyPath != "" || !strings.Contains(sh.Notes, "Netzwerkfreigabe") {
		t.Errorf("share: %+v", sh)
	}
	if _, ok := by["*.lab"]; ok {
		t.Error("wildcard host imported")
	}
	if len(res.Skipped) != 2 {
		t.Errorf("skipped: %v", res.Skipped)
	}
}
