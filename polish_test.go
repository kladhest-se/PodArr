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
