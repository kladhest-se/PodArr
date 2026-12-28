package main

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDailyAndExpiry(t *testing.T) {
	dir := t.TempDir()
	db, e := sql.Open("sqlite", filepath.Join(dir, "podarr.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	a := App{data: dir, db: db}
	if e = a.loadLibrary(); e != nil {
		t.Fatal(e)
	}
	a.prefs.DailyBackup = true
	now := time.Now()
	a.maintenance(now)
	a.maintenance(now.Add(time.Second))
	paths, _ := filepath.Glob(filepath.Join(dir, "backup-*.db"))
	if len(paths) != 1 {
		t.Fatal(paths)
	}
	os.Mkdir(filepath.Join(dir, "show"), 0755)
	path := filepath.Join(dir, "show", "a.mp3")
	os.WriteFile(path, []byte("test"), 0644)
	info, _ := os.Stat(path)
	c := Channel{Base: dir, Folder: "show", Episodes: []Episode{{Status: "Downloaded", File: "show/a.mp3", Ext: "mp3", Played: true, Managed: info.ModTime().UnixNano(), Size: 4}}}
	if a.prune(&c) {
		t.Fatal("cleanup not enabled")
	}
	a.prefs.RemovePlayed = true
	if !a.prune(&c) || c.Episodes[0].Status != "Expired" {
		t.Fatal(c)
	}
}
func TestMediaRefresh(t *testing.T) {
	a := App{data: t.TempDir()}
	calls := make(chan string, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls <- r.Method + r.URL.Path + r.Header.Get("X-Emby-Token") + r.Header.Get("X-Plex-Token")
	}))
	defer srv.Close()
	os.WriteFile(filepath.Join(a.data, "connect.json"), []byte(`{"Plex":"`+srv.URL+`/refresh","PlexToken":"p","Jellyfin":"`+srv.URL+`","JellyfinToken":"j"}`), 0600)
	a.notify("test", "Failed")
	if len(calls) != 0 {
		t.Fatal("refreshed after failure")
	}
	a.notify("test", "Downloaded")
	if len(calls) != 2 || <-calls != "GET/refreshp" || <-calls != "POST/Library/Refreshj" {
		t.Fatal("refresh failed")
	}
}
func TestEmbeddedCover(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, e := exec.LookPath(tool); e != nil {
			t.Skip(tool)
		}
	}
	dir := t.TempDir()
	root, _ := os.OpenRoot(dir)
	defer root.Close()
	if e := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=duration=1", filepath.Join(dir, "in.wav")).Run(); e != nil {
		t.Fatal(e)
	}
	pic, e := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=size=64x64", "-frames:v", "1", "-f", "mjpeg", "pipe:1").Output()
	if e != nil {
		t.Fatal(e)
	}
	os.WriteFile(filepath.Join(dir, "chapters.txt"), []byte(";FFMETADATA1\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=0\nEND=900\ntitle=Intro\n"), 0600)
	if e := exec.Command("ffmpeg", "-v", "error", "-i", filepath.Join(dir, "in.wav"), "-i", filepath.Join(dir, "chapters.txt"), "-map_chapters", "1", filepath.Join(dir, "sample.m4a")).Run(); e != nil {
		t.Fatal(e)
	}
	for _, ext := range []string{"mp3", "m4a"} {
		v := Episode{File: "out." + ext, Episode: 5, Date: "2025-03-20"}
		if e := encodeAudio(context.Background(), root, "sample.m4a", ext, v, "Show", "Author", 0, 128, pic); e != nil {
			t.Fatal(ext, e)
		}
		out, e := exec.Command("ffprobe", "-v", "error", "-show_streams", "-show_chapters", "-show_format", filepath.Join(dir, v.File)).Output()
		if e != nil || !strings.Contains(string(out), "attached_pic=1") || !strings.Contains(string(out), "track=5") || !strings.Contains(string(out), "album_artist=Show") || !strings.Contains(string(out), "album=Show - 2025") || !strings.Contains(string(out), "title=Intro") {
			t.Error(ext, "missing cover or track")
		}
	}
	v := Episode{File: "tagged.mp3", Title: "Avsnitt 239", Episode: 239, Date: "2026-12-25"}
	if e := encodeAudio(context.Background(), root, "out.mp3", "copy-mp3", v, "Fråga Anders och Måns", "Acast", 0, 0, pic); e != nil {
		t.Fatal(e)
	}
	data, e := exec.Command("ffprobe", "-v", "error", "-show_streams", "-show_format", filepath.Join(dir, v.File)).Output()
	for _, tag := range []string{"album_artist=Fråga Anders och Måns", "album=Fråga Anders och Måns - 2026", "track=239", "attached_pic=1"} {
		if e != nil || !strings.Contains(string(data), tag) {
			t.Fatal(tag, e)
		}
	}
	hash := func(name string) string {
		data, e := exec.Command("ffmpeg", "-v", "error", "-i", filepath.Join(dir, name), "-map", "0:a:0", "-c:a", "copy", "-f", "hash", "-").Output()
		if e != nil {
			t.Fatal(e)
		}
		return string(data)
	}
	if hash("out.mp3") != hash(v.File) {
		t.Fatal("audio changed")
	}

}

func TestOfflineCover(t *testing.T) {
	a := App{data: t.TempDir()}
	path := filepath.Join(a.data, "cover-"+key("show"))
	os.WriteFile(path, []byte("existing"), 0600)
	yesterday := time.Now().Add(-48 * time.Hour)
	os.Chtimes(path, yesterday, yesterday)
	if string(a.artwork(context.Background(), "show", []string{"invalid"})) != "existing" {
		t.Fatal("lost cached cover")
	}
}

func TestVerifiedRotation(t *testing.T) {
	dir := t.TempDir()
	db, e := sql.Open("sqlite", filepath.Join(dir, "podarr.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	a := App{data: dir, db: db}
	if e = a.loadLibrary(); e != nil {
		t.Fatal(e)
	}
	a.prefs.DailyBackup = true
	a.prefs.BackupKeep = 1
	manual := filepath.Join(dir, "backup-20250101-010000.db")
	if e = a.snapshot(manual); e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	a.maintenance(now)
	a.maintenance(now.AddDate(0, 0, 1))
	files, _ := filepath.Glob(filepath.Join(dir, "backup-*.db"))
	if len(files) != 2 {
		t.Fatal(files)
	}
	if _, e = os.Stat(manual); e != nil {
		t.Fatal("manual backup removed")
	}
	if e = stageRestore(dir, "backup-"+now.AddDate(0, 0, 1).Format("20060102-150405")+".db"); e != nil {
		t.Fatal(e)
	}
}
