package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestShowOverridesAndPauseAll(t *testing.T) {
	dir := t.TempDir()
	db, e := sql.Open("sqlite", filepath.Join(dir, "podarr.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	root, e := os.OpenRoot(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	a := App{db: db, data: dir, media: root}
	if e = a.loadLibrary(); e != nil {
		t.Fatal(e)
	}
	c := sample(t, "Audio")
	if e = a.merge(c, false); e != nil {
		t.Fatal(e)
	}
	run := func(q command) {
		t.Helper()
		if !a.extras(q, json.NewEncoder(io.Discard), func(msg string) { t.Fatal(msg) }) {
			t.Fatal(q.Action)
		}
	}
	run(command{Action: "rules", IDs: []string{c.ID}, Policy: "Off", Customize: true, DisplayTitle: "Local", CustomArt: "https://example.org/custom.jpg"})
	if e = a.merge(sample(t, "Audio"), false); e != nil {
		t.Fatal(e)
	}
	a.channels[0].Episodes[0].queue()
	run(command{Action: "pauseAll"})
	if a.channels[0].Episodes[0].Status != "Paused" {
		t.Fatal("not paused")
	}
	run(command{Action: "resumeAll"})
	b := App{db: db}
	if e = b.loadLibrary(); e != nil {
		t.Fatal(e)
	}
	saved := b.find(c.ID)
	if saved == nil || saved.DisplayTitle != "Local" || saved.Title != c.Title || saved.CustomArt != "https://example.org/custom.jpg" || saved.Episodes[0].Status != "Queued" {
		t.Fatal(saved)
	}
}
func TestChecksDoNotTriggerRefresh(t *testing.T) {
	a := App{data: t.TempDir()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/System/Info" && r.URL.Path != "/library/sections/1" {
			t.Errorf("unexpected check %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()
	os.WriteFile(filepath.Join(a.data, "connect.json"), []byte(`{"Plex":"`+srv.URL+`/library/sections/1/refresh","Jellyfin":"`+srv.URL+`"}`), 0600)
	results := a.testConnections(context.Background())
	if results["Plex"] != "200 OK" || results["Jellyfin"] != "200 OK" {
		t.Fatal(results)
	}
}

func TestPodcastVideoProfile(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "podarr.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	a := App{db: db, data: dir, media: root}
	if err = a.loadLibrary(); err != nil {
		t.Fatal(err)
	}
	a.prefs.Height = 720
	if err = a.prefs.applyProfiles(); err != nil {
		t.Fatal(err)
	}
	a.prefs.Profiles = append(a.prefs.Profiles, PodcastProfile{Kind: "Video", Name: "Original", Height: 0})
	if err = a.prefs.applyProfiles(); err != nil {
		t.Fatal(err)
	}
	c := sample(t, "Video")
	if err = a.merge(c, false); err != nil {
		t.Fatal(err)
	}
	id := a.prefs.Profiles[2].ID
	edit := func(value string) string {
		var problem string
		a.extras(command{Action: "rules", IDs: []string{c.ID}, Customize: true, KeepMonitoring: true, VideoProfileID: &value}, json.NewEncoder(io.Discard), func(msg string) { problem = msg })
		return problem
	}
	if msg := edit(id); msg != "" {
		t.Fatal(msg)
	}
	if msg := edit("missing"); msg == "" {
		t.Fatal("accepted invalid profile")
	}
	if err = a.merge(sample(t, "Video"), false); err != nil {
		t.Fatal(err)
	}
	b := App{db: db}
	if err = b.loadLibrary(); err != nil {
		t.Fatal(err)
	}
	saved := b.find(c.ID)
	if saved == nil || saved.VideoProfileID != id || a.prefs.videoHeight(saved, Episode{}) != 0 {
		t.Fatal("override lost")
	}
	a.prefs.Profiles[2].Name = "Full HD"
	a.prefs.Profiles[2].Height = 1080
	if a.prefs.videoHeight(saved, Episode{}) != 1080 || a.prefs.videoHeight(saved, Episode{Quality: 480}) != 480 {
		t.Fatal("wrong resolution precedence")
	}
	if msg := edit(""); msg != "" || a.prefs.videoHeight(a.find(c.ID), Episode{}) != 720 {
		t.Fatal("default not restored", msg)
	}
}
