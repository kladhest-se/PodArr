package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestYouTubeSession(t *testing.T) {
	dir := t.TempDir()
	const id = "FTqi5wW62z4"
	const raw = ytPrefix + id
	const cookie = ".youtube.com\tTRUE\t/\tTRUE\t0\tEXAMPLE\tdummy-private-value\n"
	var y ytAccess
	if !ytChallenge("ERROR: Sign in to confirm you’re not a bot.") || ytChallenge("No such format") {
		t.Fatal("challenge detection")
	}
	if b, e := ytSession(dir); e != nil || len(b) != 0 {
		t.Fatal("expected public")
	}
	for _, bad := range []string{"garbage", strings.Replace(cookie, "youtube", "example", 1), strings.Replace(cookie, "\t0\t", "\t123\t", 1)} {
		os.WriteFile(ytFile(dir), []byte(bad), 0600)
		if _, e := ytSession(dir); e == nil {
			t.Fatal("invalid cookie accepted")
		}
	}
	os.WriteFile(ytFile(dir), []byte(cookie), 0600)
	os.Chmod(ytFile(dir), 0644)
	if _, e := ytSession(dir); e == nil {
		t.Fatal("public file accepted")
	}
	os.Chmod(ytFile(dir), 0600)
	cmd := exec.Command("yt-dlp", "--", raw)
	if _, e := ytAttach(cmd, dir, "https://other.invalid/"+id); e != nil || len(cmd.Args) != 3 {
		t.Fatal("leak")
	}
	cleanup, e := ytAttach(cmd, dir, raw)
	if e != nil {
		t.Fatal(e)
	}
	tmp := cmd.Args[2]
	cleanup()
	if _, e = os.Stat(tmp); !os.IsNotExist(e) {
		t.Fatal("session copy retained")
	}
	y.hold(dir, id)
	var next ytAccess
	next.restore(dir)
	if !next.paused() {
		t.Fatal("pause lost")
	}
	status, _ := json.Marshal(next.status(context.Background(), dir, false))
	if strings.Contains(string(status), "dummy-private-value") {
		t.Fatal("secret exposed")
	}
	t.Setenv("PATH", dir)
	stub := filepath.Join(dir, "yt-dlp")
	os.WriteFile(stub, []byte("#!/bin/sh\nexit 1\n"), 0700)
	next.status(context.Background(), dir, true)
	if !next.paused() {
		t.Fatal("failed test resumed")
	}
	os.WriteFile(stub, []byte("#!/bin/sh\n[ \"$1\" = --cookies ] && [ -f \"$2\" ] || exit 1\nfor arg; do last=$arg; done\n[ \"$last\" = '"+raw+"' ]\n"), 0700)
	var restored ytAccess
	restored.restore(dir)
	restored.status(context.Background(), dir, true)
	if restored.paused() {
		t.Fatal("successful test did not resume")
	}
}

func TestYTUpload(t *testing.T) {
	dir := t.TempDir()
	a := &App{data: dir}
	send := func(method, body, header string, protected bool, want int) {
		req := httptest.NewRequest(method, "/api/youtubeSession", strings.NewReader(body))
		req.Header.Set("X-Arr-Session", header)
		w := httptest.NewRecorder()
		a.access.password = "test"
		a.access.open.Store(!protected)
		if a.access.authorize(w, req) {
			a.serve(w, req)
		}
		if w.Code != want || strings.Contains(w.Body.String(), "fake-value") {
			t.Fatal(w.Code, want)
		}
	}
	valid := ".youtube.com\tTRUE\t/\tTRUE\t0\tTEST\tfake-value\n"
	send("POST", valid, "", false, 403)
	send("POST", valid, "1", true, 401)
	send("POST", valid, "1", false, 204)
	for _, bad := range []string{"", valid + "bad", valid + strings.Replace(valid, "youtube.com", "example.org", 1), strings.Repeat("x", 1048577)} {
		send("POST", bad, "1", false, 400)
	}
	if data, err := ytSession(dir); err != nil || !strings.Contains(string(data), valid) {
		t.Fatal("session lost")
	}
	send("DELETE", "", "1", false, 204)
	if _, err := os.Stat(ytFile(dir)); !os.IsNotExist(err) {
		t.Fatal("session remains")
	}
}
