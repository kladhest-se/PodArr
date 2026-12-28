package main

import (
	"context"
	"database/sql"
	"encoding/xml"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlaylistDiscovery(t *testing.T) {
	const id = "PLrAXtmErZgOdP_8GztsuKi9nrraNbKKp4"
	const target = "https://www.youtube.com/playlist?list=" + id
	hits, e := playlistHits([]byte(`{"entries":[{"title":"Lex #607","url":"https://www.youtube.com/watch?v=abcdefghijk"},{"title":"Lex Fridman Clips","url":"https://www.youtube.com/playlist?list=PLabcdefghijk"},{"title":"Lex Fridman Podcast","channel":"Lex Fridman","url":"`+target+`"},{"title":"duplicate","url":"`+target+`"},{"title":"Other","url":"https://example.org/playlist?list=PL1234567890"}]}`), "lex fridman")
	if e != nil || len(hits) != 2 || hits[0].FeedURL != target {
		t.Fatal(hits, e)
	}
}
func TestSchedules(t *testing.T) {
	s := Settings{StartHour: 21, EndHour: 6}
	if !s.inWindow(23) || !s.inWindow(0) || s.inWindow(6) || s.inWindow(20) {
		t.Fatal("overnight")
	}
	c := Channel{Monitor: true, Policy: "Seasons", Criterion: "2, 4", Exclude: "trailer,bonus", Episodes: []Episode{{Season: 2, Status: "Available"}, {Season: 4, Type: "bonus", Status: "Available"}, {Season: 1, Status: "Missing"}}}
	applyRules(&c)
	if c.Episodes[0].Status != "Queued" || c.Episodes[1].Status != "Available" || c.Episodes[2].Status != "Missing" {
		t.Fatal(c)
	}
}
func TestLocalAndRestore(t *testing.T) {
	dir := t.TempDir()
	db, e := sql.Open("sqlite", filepath.Join(dir, "podarr.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	root, e := os.OpenRoot(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	a := App{data: dir, db: db, media: root}
	if e = a.loadLibrary(); e != nil {
		t.Fatal(e)
	}
	c := sample(t, "Audio")
	c.Episodes[0].Status = "Downloaded"
	c.Episodes[0].File = "episode.mp3"
	a.channels = []Channel{c}
	a.save()
	if _, e = db.Exec("INSERT INTO access_keys VALUES(?,?)", "feed:"+c.ID, "secret"); e != nil {
		t.Fatal(e)
	}
	for _, k := range []string{"wrong", "secret"} {
		w := httptest.NewRecorder()
		a.local(w, httptest.NewRequest("GET", "https://nas/local/rss?id="+c.ID+"&key="+k, nil))
		if k == "wrong" {
			if w.Code != 404 {
				t.Fatal(w.Code)
			}
			continue
		}
		var doc localRSS
		if e = xml.Unmarshal(w.Body.Bytes(), &doc); e != nil || len(doc.Items) != 1 || !strings.Contains(doc.Items[0].File.URL, "/local/media?") {
			t.Fatal(e, w.Body.String())
		}
	}
	name := "backup-20000101-000000.db"
	if _, e = db.Exec("VACUUM INTO ?", filepath.Join(dir, name)); e != nil {
		t.Fatal(e)
	}
	if e = stageRestore(dir, name); e != nil {
		t.Fatal(e)
	}
	a.channels = nil
	a.save()
	db.Close()
	if e = restore(dir); e != nil {
		t.Fatal(e)
	}
	db, e = sql.Open("sqlite", filepath.Join(dir, "podarr.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	check := App{db: db}
	if e = check.loadLibrary(); e != nil || len(check.channels) != 1 {
		t.Fatal(e)
	}
}
func TestAudioConversion(t *testing.T) {
	if _, e := exec.LookPath("ffmpeg"); e != nil {
		t.Skip("requires ffmpeg")
	}
	dir := t.TempDir()
	r, e := os.OpenRoot(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	if e = exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=1", filepath.Join(dir, "test.wav")).Run(); e != nil {
		t.Fatal(e)
	}
	for _, ext := range []string{"mp3", "aac", "m4a"} {
		if e = convert(context.Background(), r, "test.wav", ext, Episode{Title: "Sample", File: "out." + ext}, "Show", "Author", 0); e != nil {
			t.Fatal(ext, e)
		}
	}
}

func TestYouTubeChannelLookup(t *testing.T) {
	for _, s := range []string{"@pivot", "https://www.youtube.com/@pivot", "https://youtube.com/@pivot/videos"} {
		if service, url := videoSource(s); service != "YouTube" || url != "https://www.youtube.com/@pivot/videos" {
			t.Fatal(service, url)
		}
	}
	hits, err := channelHits([]byte(`{"entries":[{"id":"UCBHGZpDF2fsqPIPi0pNyuTg","title":"Pivot"},{"channel_id":"UCBHGZpDF2fsqPIPi0pNyuTg","title":"Pivot"},{"id":"invalid","title":"Other"}]}`))
	if err != nil || len(hits) != 1 || hits[0].FeedURL != "https://www.youtube.com/channel/UCBHGZpDF2fsqPIPi0pNyuTg/videos" {
		t.Fatal(hits, err)
	}
}
