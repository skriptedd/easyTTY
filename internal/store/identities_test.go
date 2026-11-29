package store

import (
	"path/filepath"
	"testing"
)

func TestIdentitiesFillLoginsBeforeFolders(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "s.json"), xorProtector{})
	if err != nil {
		t.Fatal(err)
	}
	pw, pw2 := "netz", "ordner"
	admin, err := st.SaveIdentity(Identity{Name: " Netzwerk-Admin ", User: "netadmin", KeyPath: "C:/k"}, &pw)
	if err != nil || admin.Name != "Netzwerk-Admin" || !admin.HasPassword {
		t.Fatalf("save: %+v %v", admin, err)
	}
	f, _ := st.SaveFolder(Folder{Name: "Werk"})
	if _, err := st.SaveFolderDefaults(f.ID, FolderDefaults{User: "werk"}, &pw2); err != nil {
		t.Fatal(err)
	}
	withID, err := st.SaveSession(Session{Name: "a", Host: "h", FolderID: f.ID, IdentityID: admin.ID})
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := st.SaveSession(Session{Name: "b", Host: "h", FolderID: f.ID})
	own, _ := st.SaveSession(Session{Name: "c", Host: "h", FolderID: f.ID, IdentityID: admin.ID, User: "root"})

	got, _ := st.ConnectSession(withID.ID)
	if got.User != "netadmin" || got.KeyPath != "C:/k" || !got.HasPassword {
		t.Errorf("identity before folder: %+v", got)
	}
	if p, _ := st.Password(withID.ID); p != "netz" {
		t.Errorf("identity password: %q", p)
	}
	if p, _ := st.Password(plain.ID); p != "ordner" {
		t.Errorf("without identity the folder's password: %q", p)
	}
	if got, _ := st.ConnectSession(own.ID); got.User != "root" {
		t.Errorf("own user wins over identity: %q", got.User)
	}
	if from := st.InheritedFrom(withID.ID); from["user"] != "Anmeldedaten Netzwerk-Admin" {
		t.Errorf("from: %v", from)
	}

	// one change, every user of the identity follows
	pw3 := "neu"
	if _, err := st.SaveIdentity(Identity{ID: admin.ID, Name: "Netzwerk-Admin", User: "netadmin"}, &pw3); err != nil {
		t.Fatal(err)
	}
	if p, _ := st.Password(withID.ID); p != "neu" {
		t.Errorf("changed password not used: %q", p)
	}

	// folder default identity
	ops, _ := st.SaveIdentity(Identity{Name: "Ops", User: "ops"}, nil)
	f2, _ := st.SaveFolder(Folder{Name: "RZ"})
	if _, err := st.SaveFolderDefaults(f2.ID, FolderDefaults{IdentityID: ops.ID}, nil); err != nil {
		t.Fatal(err)
	}
	rz, _ := st.SaveSession(Session{Name: "rz", Host: "h", FolderID: f2.ID})
	if got, _ := st.ConnectSession(rz.ID); got.User != "ops" {
		t.Errorf("folder identity: %q", got.User)
	}

	if _, err := st.SaveSession(Session{Name: "x", Host: "h", IdentityID: "nope"}); err == nil {
		t.Error("unknown identity accepted")
	}
	if n := len(st.Tree().Identities); n != 2 {
		t.Errorf("tree lists %d identities", n)
	}

	if err := st.DeleteIdentity(ops.ID); err != nil {
		t.Fatal(err)
	}
	if fd := st.Tree().Folders; fd[1].Defaults != nil {
		t.Errorf("folder defaults with only the deleted identity must go: %+v", fd[1].Defaults)
	}
	if err := st.DeleteIdentity(admin.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.ConnectSession(withID.ID); got.User != "werk" || got.IdentityID != "" {
		t.Errorf("after delete the folder takes over: %+v", got)
	}
	if p, _ := st.Password(withID.ID); p != "ordner" {
		t.Errorf("deleted identity's password still used: %q", p)
	}
}

func TestNoInheritKeepsTheSessionsIdentity(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "s.json"), xorProtector{})
	if err != nil {
		t.Fatal(err)
	}
	n, _ := st.SaveIdentity(Identity{Name: "A", User: "ident"}, nil)
	f, _ := st.SaveFolder(Folder{Name: "F"})
	if _, err := st.SaveFolderDefaults(f.ID, FolderDefaults{StartCommand: "x"}, nil); err != nil {
		t.Fatal(err)
	}
	s, _ := st.SaveSession(Session{Name: "s", Host: "h", FolderID: f.ID, IdentityID: n.ID, NoInherit: true})
	got, _ := st.ConnectSession(s.ID)
	if got.User != "ident" || got.StartCommand != "" {
		t.Errorf("NoInherit: identity yes, folder no: %+v", got)
	}
}

func TestSharingDropsIdentity(t *testing.T) {
	if s := shareable(Session{Name: "a", Host: "h", IdentityID: "x"}); s.IdentityID != "" {
		t.Error("identity exported")
	}
}
