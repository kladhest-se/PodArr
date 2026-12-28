package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func reliabilityFixture(t *testing.T) (*App, *Channel) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	a := &App{db: db, media: r}
	a.prefs = a.defaults()
	if err = a.loadLibrary(); err != nil {
		t.Fatal(err)
	}
	if err = r.Mkdir("old", 0755); err != nil {
		t.Fatal(err)
	}
	c := Channel{ID: "pod", Title: "Pod", Base: dir, Kind: "Audio", Folder: "old"}
	for _, id := range []string{"02", "01"} {
		path := "old/" + id + ".mp3"
		if err = r.WriteFile(path, []byte("abc"), 0644); err != nil {
			t.Fatal(err)
		}
		f, err := r.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		c.Episodes = append(c.Episodes, Episode{ID: id, Title: id, File: path, Date: "2026-01-" + id, Size: 3, Managed: f.ModTime().UnixNano(), Status: "Downloaded", Ext: "mp3"})
	}
	a.channels = []Channel{c}
	if err = a.save(); err != nil {
		t.Fatal(err)
	}
	return a, &a.channels[0]
}

func TestScanProtectsReplacedMedia(t *testing.T) {
	a, c := reliabilityFixture(t)
	v := &c.Episodes[0]
	v.Played = true
	a.prefs.RemovePlayed = true
	stamp := time.Unix(0, v.Managed)
	if err := a.media.WriteFile(v.File, []byte("longer"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := a.media.Chtimes(v.File, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	a.scan(c)
	if a.prune(c) || v.Managed != 0 || v.Size != 6 {
		t.Fatal("replacement still managed")
	}
}
func TestCleanupPreviewAndKeepSurvivors(t *testing.T) {
	a, c := reliabilityFixture(t)
	c.Keep = 1
	c.Episodes[0].Played = true
	a.prefs.RemovePlayed = true
	if list := a.cleanup(c, a.prefs, true); len(list) != 1 || c.Episodes[0].Status != "Downloaded" {
		t.Fatal(list)
	}
	if !a.prune(c) || c.Episodes[0].Status != "Expired" || c.Episodes[1].Status != "Downloaded" {
		t.Fatal("wrong survivors")
	}
}
func TestFutureMoveAndSidecars(t *testing.T) {
	a, c := reliabilityFixture(t)
	v := &c.Episodes[0]
	sidecar(a.media, c, v)
	if err := a.move(c, false); err != nil {
		t.Fatal(err)
	}
	c.Episodes[1].Played = true
	a.prefs.RemovePlayed = true
	if !a.prune(c) {
		t.Fatal("old download escaped retention")
	}
	if err := a.move(c, true); err != nil {
		t.Fatal(err)
	}
	v = &c.Episodes[0]
	if _, err := a.media.Stat(v.File + ".json"); err != nil {
		t.Fatal(err)
	}
	path := v.File + ".json"
	if err := a.media.WriteFile(path, []byte("edited"), 0644); err != nil {
		t.Fatal(err)
	}
	v.Played = true
	a.prune(c)
	if _, err := a.media.Stat(path); err != nil {
		t.Fatal("edited sidecar deleted")
	}
}
func TestFailedMoveRollsBack(t *testing.T) {
	a, c := reliabilityFixture(t)
	if _, err := a.db.Exec("PRAGMA query_only=ON"); err != nil {
		t.Fatal(err)
	}
	if a.move(c, true) == nil || c.Folder != "old" || !a.unsaved {
		t.Fatal("expected recoverable failure")
	}
	if _, err := a.media.Stat(c.Episodes[0].File); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec("PRAGMA query_only=OFF"); err != nil {
		t.Fatal(err)
	}
	if err := a.save(); err != nil || a.unsaved {
		t.Fatal(err)
	}
	if err := a.move(c, true); err != nil {
		t.Fatal("retry after failed save:", err)
	}
}
func TestProgressWritesOnlyOneRow(t *testing.T) {
	a, c := reliabilityFixture(t)
	if _, err := a.db.Exec("CREATE TRIGGER forbid_rewrite BEFORE DELETE ON episodes BEGIN SELECT RAISE(ABORT,'rewrote show'); END"); err != nil {
		t.Fatal(err)
	}
	a.extras(command{Action: "progress", ID: c.ID, Episode: "02", Position: 15, PlayLength: 25}, json.NewEncoder(io.Discard), func(msg string) { t.Fatal(msg) })
	var data []byte
	if err := a.db.QueryRow("SELECT data FROM episodes WHERE id='02'").Scan(&data); err != nil {
		t.Fatal(err)
	}
	var v Episode
	if json.Unmarshal(data, &v) != nil || v.Position != 15 {
		t.Fatal("lost progress")
	}
}
func TestResumeDuringCancellation(t *testing.T) {
	a, c := reliabilityFixture(t)
	v := &c.Episodes[0]
	v.Status = "Downloading"
	for _, action := range []string{"pauseAll", "resumeAll"} {
		a.extras(command{Action: action}, json.NewEncoder(io.Discard), func(msg string) { t.Fatal(msg) })
	}
	a.finishTransfer(c.ID, *v, time.Now(), context.Canceled)
	if v.Status != "Queued" || v.Hold || v.Stop || v.ResumePending {
		t.Fatal("stuck after resume")
	}
}

func TestSelectiveFolderRename(t *testing.T) {
	a, c := reliabilityFixture(t)
	a.prefs.Audio.Folder = "{show} archive"
	a.prefs.Audio.File = "Episode {title}"
	var plan renameChoice
	if _, e := a.organize(c, "plan", "", &plan); e != nil || len(plan.Files) != 2 || plan.Folder != "Pod archive" {
		t.Fatal(plan, e)
	}
	if _, e := a.organize(c, "rename", plan.Token, &renameChoice{Folder: "../bad"}); e == nil {
		t.Fatal("accepted invalid folder")
	}
	if _, e := a.organize(c, "rename", plan.Token, &renameChoice{Folder: plan.Folder, Selected: []int{0}}); e != nil {
		t.Fatal(e)
	}
	for i, path := range []string{"Pod archive/Episode 02.mp3", "Pod archive/01.mp3"} {
		if _, e := a.media.Stat(path); e != nil || c.Episodes[i].File != path {
			t.Fatal(e, c.Episodes[i].File)
		}
	}
}

func TestReviewMediaRoot(t *testing.T) {
	a, c := reliabilityFixture(t)
	a.prefs.Audio.Root = filepath.Join(c.Base, "old")
	a.prefs.Audio.File = "{title}"
	for i := range c.Episodes {
		c.Episodes[i].Status = "Available"
		c.Episodes[i].File = ""
	}
	var buf strings.Builder
	q := command{Action: "reviewRoot", Kind: "Audio", Directory: a.prefs.Audio.Root}
	fail := func(msg string) { t.Fatal(msg) }
	a.extras(q, json.NewEncoder(&buf), fail)
	var result struct {
		Files []string
		Token string
	}
	if err := json.Unmarshal([]byte(buf.String()), &result); err != nil || len(result.Files) != 2 || c.Episodes[0].File != "" {
		t.Fatal(buf.String(), err)
	}
	q.Action = "importRoot"
	q.Query = result.Token
	a.extras(q, json.NewEncoder(io.Discard), fail)
	if c.Episodes[0].Status != "Downloaded" {
		t.Fatal(c.Episodes[0])
	}
}

func TestEditPodcastPath(t *testing.T) {
	a, c := reliabilityFixture(t)
	for _, dest := range []string{"", "old", "../outside", "old/nested"} {
		if a.moveEditedPodcast(c, filepath.Join(c.Base, dest)) == nil {
			t.Fatal(dest)
		}
	}
	if err := a.moveEditedPodcast(c, filepath.Join(c.Base, "New folder")); err != nil {
		t.Fatal(err)
	}
	for _, v := range c.Episodes {
		if filepath.Dir(v.File) != "New folder" {
			t.Fatal(v.File)
		}
		if _, err := a.media.Stat(v.File); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLocalScanAction(t *testing.T) {
	a, c := reliabilityFixture(t)
	scan := func() int {
		r := httptest.NewRequest("POST", "/api", strings.NewReader(`{"Action":"scan","ID":"pod"}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.api(w, r)
		return w.Code
	}
	path := c.Episodes[0].File
	if err := a.media.Remove(path); err != nil {
		t.Fatal(err)
	}
	if scan() != 200 || c.Episodes[0].Status != "Missing" {
		t.Fatal(c.Episodes)
	}
	if err := a.media.WriteFile(path, []byte("restored"), 0644); err != nil {
		t.Fatal(err)
	}
	if scan() != 200 || c.Episodes[0].Status != "Downloaded" || c.Episodes[0].Size != 8 {
		t.Fatal(c.Episodes)
	}
	c.Base = filepath.Join(c.Base, "offline")
	if scan() != 400 || c.Episodes[0].Status != "Downloaded" {
		t.Fatal("offline")
	}
}
