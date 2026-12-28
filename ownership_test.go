package main

import (
	"os"
	"strconv"
	"testing"
)

func TestMediaOwnershipAndMode(t *testing.T) {
	p := Settings{SetPermissions: true, FolderMode: "775", FileMode: "640", MediaUser: strconv.Itoa(os.Getuid()), MediaGroup: strconv.Itoa(os.Getgid())}
	f, e := os.CreateTemp(t.TempDir(), "example")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if e = p.setMediaMode(f); e != nil {
		t.Fatal(e)
	}
	if s, _ := f.Stat(); s.Mode().Perm() != 0640 {
		t.Fatal(s.Mode())
	}
	p.FileMode = "999"
	if _, _, e = p.mediaMode(); e == nil {
		t.Fatal("invalid mode accepted")
	}
}
