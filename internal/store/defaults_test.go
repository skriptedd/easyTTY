package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFolderDefaultsAreInherited(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "s.json"), xorProtector{})
	if err != nil {
		t.Fatal(err)
	}
	werk, _ := st.SaveFolder(Folder{Name: "Werk"})
	halle, _ := st.SaveFolder(Folder{Name: "Halle 3", ParentID: werk.ID})
	jump, _ := st.SaveSession(Session{Name: "jump01", Host: "j", FolderID: werk.ID})
	pw := "geheim"
	if _, err := st.SaveFolderDefaults(werk.ID, FolderDefaults{User: "admin", KeyPath: "C:/k", JumpID: jump.ID}, &pw); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveFolderDefaults(halle.ID, FolderDefaults{User: "halle"}, nil); err != nil {
		t.Fatal(err)
	}
	sw, _ := st.SaveSession(Session{Name: "sw1", Host: "10.0.0.1", FolderID: halle.ID})
	own, _ := st.SaveSession(Session{Name: "sw2", Host: "10.0.0.2", FolderID: halle.ID, User: "root"})
	off, _ := st.SaveSession(Session{Name: "sw3", Host: "10.0.0.3", FolderID: halle.ID, NoInherit: true})
	con, _ := st.SaveSession(Session{Name: "con", Protocol: ProtocolSerial, SerialPort: "COM6", FolderID: halle.ID})
	rdp, _ := st.SaveSession(Session{Name: "ts", Protocol: ProtocolRDP, Host: "ts01", FolderID: halle.ID})

	got, _ := st.ConnectSession(sw.ID)
	if got.User != "halle" || got.KeyPath != "C:/k" || got.Auth != AuthKey || got.JumpID != jump.ID || got.HasPassword {
		t.Errorf("nearest folder wins per field, no password of another user: %+v", got)
	}
	// Werk's password belongs to its user "admin", not to "halle" from Halle 3.
	if p, _ := st.Password(sw.ID); p != "" {
		t.Errorf("password of another user taken: %q", p)
	}
	adm, _ := st.SaveSession(Session{Name: "sw4", Host: "10.0.0.4", FolderID: werk.ID})
	if p, _ := st.Password(adm.ID); p != "geheim" {
		t.Errorf("folder password with its own user: %q", p)
	}
	if p, _ := st.Password(own.ID); p != "" {
		t.Errorf("session user root must not get admin's password: %q", p)
	}
	if raw, _ := st.Session(sw.ID); raw.User != "" || raw.JumpID != "" {
		t.Errorf("the stored session must stay as it was: %+v", raw)
	}
	if got, _ := st.ConnectSession(own.ID); got.User != "root" {
		t.Errorf("own value wins: %q", got.User)
	}
	if got, _ := st.ConnectSession(off.ID); got.User != "" || got.JumpID != "" {
		t.Errorf("NoInherit: %+v", got)
	}
	if p, _ := st.Password(off.ID); p != "" {
		t.Error("NoInherit must not take the folder password")
	}
	if got, _ := st.ConnectSession(con.ID); got.User != "halle" || got.KeyPath != "" || got.JumpID != "" {
		t.Errorf("serial takes only the login: %+v", got)
	}
	if got, _ := st.ConnectSession(rdp.ID); got.User != "" {
		t.Errorf("RDP inherits nothing: %+v", got)
	}
	if got, _ := st.ConnectSession(jump.ID); got.JumpID != "" {
		t.Errorf("the jump host must not jump through itself: %q", got.JumpID)
	}
	if from := st.InheritedFrom(adm.ID); from["user"] != "Ordner Werk" || from["password"] != "Ordner Werk" {
		t.Errorf("inherited from: %v", from)
	}
	// a rename keeps the defaults; deleting the jump session drops the inherited jump
	if _, err := st.SaveFolder(Folder{ID: werk.ID, Name: "Werk Nord"}); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteSession(jump.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.ConnectSession(sw.ID); got.JumpID != "" || got.User != "halle" {
		t.Errorf("after rename and jump delete: %+v", got)
	}
	// the folder password goes with the folder
	if err := st.DeleteFolder(werk.ID); err != nil {
		t.Fatal(err)
	}
	if p, _ := st.Password(sw.ID); p != "" {
		t.Errorf("password of a deleted folder still used: %q", p)
	}
}

func TestFolderDefaultsRejectBadJump(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "s.json"), xorProtector{})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := st.SaveFolder(Folder{Name: "F"})
	con, _ := st.SaveSession(Session{Name: "con", Protocol: ProtocolSerial, SerialPort: "COM6"})
	if _, err := st.SaveFolderDefaults(f.ID, FolderDefaults{JumpID: con.ID}, nil); err == nil {
		t.Error("a serial session cannot be a jump host")
	}
	if _, err := st.SaveFolderDefaults(f.ID, FolderDefaults{JumpID: "nope"}, nil); err == nil {
		t.Error("unknown jump host accepted")
	}
	got, err := st.SaveFolderDefaults(f.ID, FolderDefaults{User: "  "}, nil)
	if err != nil || got.Defaults != nil {
		t.Errorf("empty defaults are removed: %+v %v", got, err)
	}
}

func TestTelnetSessionAndStartCommand(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "s.json"), xorProtector{})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := st.SaveFolder(Folder{Name: "Altbestand"})
	if _, err := st.SaveFolderDefaults(f.ID, FolderDefaults{User: "admin", StartCommand: " terminal length 0 \r\n\n show clock "}, nil); err != nil {
		t.Fatal(err)
	}
	tn, err := st.SaveSession(Session{Name: "c2950", Protocol: ProtocolTelnet, Host: "10.0.0.9", FolderID: f.ID, KeyPath: "x", Auth: AuthKey})
	if err != nil {
		t.Fatal(err)
	}
	if tn.Port != 23 || tn.KeyPath != "" || tn.Auth != "" {
		t.Errorf("telnet defaults: %+v", tn)
	}
	got, _ := st.ConnectSession(tn.ID)
	if got.User != "admin" || got.StartCommand != "terminal length 0\nshow clock" {
		t.Errorf("telnet inherits login and start command: %q %q", got.User, got.StartCommand)
	}
	own, _ := st.SaveSession(Session{Name: "sw", Host: "h", FolderID: f.ID, StartCommand: "enable"})
	if got, _ := st.ConnectSession(own.ID); got.StartCommand != "enable" {
		t.Errorf("own start command wins: %q", got.StartCommand)
	}
	if _, err := st.SaveSession(Session{Name: "x", Host: "h", StartCommand: strings.Repeat("a", MaxStartCommand+1)}); err == nil {
		t.Error("overlong start command accepted")
	}
	if _, err := st.SaveSession(Session{Name: "t", Protocol: ProtocolTelnet}); err == nil {
		t.Error("telnet without host accepted")
	}
	rdp, _ := st.SaveSession(Session{Name: "r", Protocol: ProtocolRDP, Host: "h", StartCommand: "x"})
	if rdp.StartCommand != "" {
		t.Error("RDP keeps no start command")
	}
}

func TestFileVersionRisesOnlyWithNewLogins(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.json")
	st, err := Open(path, xorProtector{})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := st.SaveFolder(Folder{Name: "F"})
	version := func() int {
		raw, _ := os.ReadFile(path)
		var v struct{ Version int }
		_ = json.Unmarshal(raw, &v)
		return v.Version
	}
	if v := version(); v != 1 {
		t.Errorf("plain file: version %d, want 1 (0.3.12 can still read it)", v)
	}
	if _, err := st.SaveFolderDefaults(f.ID, FolderDefaults{User: "admin"}, nil); err != nil {
		t.Fatal(err)
	}
	if v := version(); v != 2 {
		t.Errorf("with folder defaults: version %d, want 2", v)
	}
	if _, err := Open(path, xorProtector{}); err != nil {
		t.Errorf("this build must read version 2: %v", err)
	}
}

func TestInheritedJumpHostMustBeSSH(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "s.json"), xorProtector{})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := st.SaveFolder(Folder{Name: "F"})
	j, _ := st.SaveSession(Session{Name: "j", Host: "j"})
	if _, err := st.SaveFolderDefaults(f.ID, FolderDefaults{JumpID: j.ID}, nil); err != nil {
		t.Fatal(err)
	}
	s, _ := st.SaveSession(Session{Name: "s", Host: "h", FolderID: f.ID})
	// Silently connecting around the bastion is no option: the change is refused.
	j.Protocol, j.SerialPort = ProtocolSerial, "COM1"
	if _, err := st.SaveSession(j); err == nil {
		t.Fatal("a folder's jump host became serial")
	}
	if got, _ := st.ConnectSession(s.ID); got.JumpID != j.ID {
		t.Errorf("jump = %q, want %q", got.JumpID, j.ID)
	}
	// Deleting the jump host clears the folder's default with it.
	if err := st.DeleteSession(j.ID); err != nil {
		t.Fatal(err)
	}
	for _, x := range st.Tree().Folders {
		if x.ID == f.ID && x.Defaults != nil && x.Defaults.JumpID != "" {
			t.Errorf("folder still jumps via a deleted session: %q", x.Defaults.JumpID)
		}
	}
}

func TestTelnetGetsNoFolderPassword(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "s.json"), xorProtector{})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := st.SaveFolder(Folder{Name: "F"})
	pw := "ssh-admin"
	if _, err := st.SaveFolderDefaults(f.ID, FolderDefaults{User: "admin"}, &pw); err != nil {
		t.Fatal(err)
	}
	tn, _ := st.SaveSession(Session{Name: "alt", Protocol: ProtocolTelnet, Host: "old", FolderID: f.ID})
	sh, _ := st.SaveSession(Session{Name: "neu", Host: "new", FolderID: f.ID})
	if got, _ := st.ConnectSession(tn.ID); got.User != "admin" || got.HasPassword {
		t.Errorf("telnet takes the user, not the password: %+v", got)
	}
	if p, _ := st.Password(tn.ID); p != "" {
		t.Errorf("folder password goes out over telnet: %q", p)
	}
	if p, _ := st.Password(sh.ID); p != pw {
		t.Errorf("ssh still inherits it: %q", p)
	}
	// A password picked for the telnet session itself still works.
	tnPw := "tn-pw"
	id, err := st.SaveIdentity(Identity{Name: "Telnet", User: "admin"}, &tnPw)
	if err != nil {
		t.Fatal(err)
	}
	tn.IdentityID = id.ID
	if _, err := st.SaveSession(tn); err != nil {
		t.Fatal(err)
	}
	if p, _ := st.Password(tn.ID); p != tnPw {
		t.Errorf("own identity password: %q", p)
	}
}
