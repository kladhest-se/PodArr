package main

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepairAudio(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool)
		}
	}
	dir := t.TempDir()
	a := new(App)
	var err error
	a.db, err = sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	if err = a.loadLibrary(); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(filepath.Join(dir, "Show"), 0755); err != nil {
		t.Fatal(err)
	}
	for i, ext := range []string{"mp3", "m4a"} {
		path := "Show/test." + ext
		file := filepath.Join(dir, path)
		if b, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=duration=1", "-f", "lavfi", "-i", "color=size=64x64", "-map", "0:a", "-map", "1:v", "-frames:v", "1", "-c:v", "mjpeg", "-disposition:v", "attached_pic", "-metadata", "artist=Publisher", file).CombinedOutput(); err != nil {
			t.Fatal(err, string(b))
		}
		st, _ := os.Stat(file)
		v := Episode{ID: ext, File: path, Title: "Avsnitt", Date: "2026-01-03", Status: "Downloaded", Managed: st.ModTime().UnixNano(), Size: st.Size()}
		c := Channel{ID: ext, Kind: "Audio", Folder: "Show", Base: dir, Title: "Röda tråden", Episodes: []Episode{v}}
		a.channels = append(a.channels, c)
		if err = a.save(); err != nil {
			t.Fatal(err)
		}
		item := tagItem{ext, dir, c.Title, "Publisher", "copy-" + ext, v}
		if ok, msg := a.repairAudio(item, 0); !ok {
			t.Fatal(ext, msg)
		}
		out, err := exec.Command("ffprobe", "-v", "error", "-show_streams", "-show_format", file).Output()
		if err != nil || !strings.Contains(string(out), "attached_pic=1") || !strings.Contains(string(out), "album_artist=Röda tråden") {
			t.Fatal(ext, string(out))
		}
		item.episode = a.channels[i].Episodes[0]
		if ok, msg := a.repairAudio(item, 0); ok || msg != "" {
			t.Fatal("already repaired", msg)
		}
		root, _ := os.OpenRoot(dir)
		v.File = "no-art." + ext
		if err = encodeAudio(context.Background(), root, path, item.format, v, "Another show", "", 0, 0, nil); err != nil {
			t.Fatal(err)
		}
		root.Close()
	}
}
