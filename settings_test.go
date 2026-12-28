package main

import (
	"database/sql"
	"io"
	"net/http"

	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSettingsAndPlacement(t *testing.T) {
	t.Setenv("PODARR_DSM", "")
	db, e := sql.Open("sqlite", filepath.Join(t.TempDir(), "podarr.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	root, e := os.OpenRoot(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	open := func() *App {
		a := &App{media: root, db: db}
		if err := a.loadSettings(); err != nil {
			t.Fatal(err)
		}
		if err := a.loadLibrary(); err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := open()
	s := a.prefs
	s.Audio.Root = filepath.Join(filepath.Dir(s.Audio.Root), "Music", "Podcasts")
	s.Audio.Folder = "{show}"
	s.Audio.Seasons = true
	s.Audio.Season = "Series {season}"
	s.Audio.File = "{number} - {title}"
	s.Audio.Parallel = 2
	if err := a.saveSettings(s); err != nil {
		t.Fatal(err)
	}
	if a.saveSettings(s) == nil {
		t.Fatal("stale preferences")
	}
	a = open()
	c := sample(t, "Audio")
	c.Episodes[0].Episode = 7
	c.Episodes[0].queue()
	for _, id := range []string{"second", "third"} {
		v := c.Episodes[0]
		v.ID = id
		c.Episodes = append(c.Episodes, v)
	}
	if e = a.merge(c, false); e != nil {
		t.Fatal(e)
	}
	id, v := a.next("Audio")
	if v.File != "Music/Podcasts/Both/Series 01/S01E07 - First.mp3" {
		t.Fatal(v.File)
	}
	_, second := a.next("Audio")
	if second.File == v.File || second.ID == "" {
		t.Fatal("collision")
	}
	if other, _ := a.next("Audio"); other != "" {
		t.Fatal("parallel limit exceeded")
	}
	old := client
	defer func() { client = old }()
	client = &http.Client{Transport: fake(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("abcdef")), ContentLength: 6, Header: http.Header{"Content-Type": {"audio/mpeg"}}}, nil
	})}
	a.transfer(id, v)
	if _, err := root.Stat(v.File); err != nil {
		t.Fatal(err)
	}
	s = a.prefs
	s.Audio.Root = filepath.Join(filepath.Dir(s.Video.Root), "New")
	s.Pause = true
	if a.saveSettings(s) == nil || a.find(id) == nil || a.prefs.Audio.Root == s.Audio.Root {
		t.Fatal("active transfer allowed a reset")
	}
	a.transfer(id, second)
	video := sample(t, "Video")
	if err := a.merge(video, false); err != nil {
		t.Fatal(err)
	}
	if err := a.save(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TRIGGER reject_reset BEFORE DELETE ON shows BEGIN SELECT RAISE(ABORT,'test'); END"); err != nil {
		t.Fatal(err)
	}
	if a.saveSettings(s) == nil {
		t.Fatal("expected rollback")
	}
	if _, err := db.Exec("DROP TRIGGER reject_reset"); err != nil {
		t.Fatal(err)
	}
	a = open()
	if a.find(id) == nil || a.prefs.Audio.Root == s.Audio.Root {
		t.Fatal("failed reset committed")
	}

	if e = a.saveSettings(s); e != nil {
		t.Fatal(e)
	}
	a = open()
	if id, _ := a.next("Audio"); id != "" {
		t.Fatal("paused")
	}
	if a.find(video.ID) == nil {
		t.Fatal("video cleared")
	}
	if a.find(id) != nil {
		t.Fatal("old subscription survived root change")
	}
	if data, err := root.ReadFile(v.File); err != nil || string(data) != "abcdef" {
		t.Fatal("old file changed", err)
	}
	s = a.prefs
	s.Audio.Root = t.TempDir()
	if a.saveSettings(s) == nil {
		t.Fatal("outside media mount")
	}
	if e = os.Symlink(t.TempDir(), filepath.Join(root.Name(), "escape")); e != nil {
		t.Fatal(e)
	}
	s.Audio.Root = filepath.Join(filepath.Dir(s.Video.Root), "escape")
	if a.saveSettings(s) == nil {
		t.Fatal("symlink accepted")
	}
	for _, bad := range []string{"../{title}", "{invalid}", "{title}/test", "{title}{", ""} {
		if checkPattern(bad, false) == nil {
			t.Fatal(bad)
		}
	}
}
