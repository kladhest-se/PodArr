package main

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestBothMediaTransfersAndReopen(t *testing.T) {
	if _, e := exec.LookPath("ffmpeg"); e != nil {
		t.Skip("requires ffmpeg")
	}
	dir := t.TempDir()
	root, e := os.OpenRoot(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	db, e := sql.Open("sqlite", filepath.Join(dir, "podarr.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	a := App{data: dir, db: db, media: root}
	a.prefs = a.defaults()
	if e = a.loadLibrary(); e != nil {
		t.Fatal(e)
	}
	original := client
	defer func() { client = original }()
	for _, kind := range []string{"Audio", "Video"} {
		c := sample(t, kind)
		if e = a.merge(c, true); e != nil {
			t.Fatal(e)
		}
		path := filepath.Join(dir, "test."+c.Episodes[0].Ext)
		args := []string{"-v", "error", "-f", "lavfi", "-i", "anullsrc=d=1"}
		if kind == "Video" {
			args = append(args, "-f", "lavfi", "-i", "color=size=128x72:duration=1", "-c:v", "mpeg4")
		}
		if out, e := exec.Command("ffmpeg", append(args, path)...).CombinedOutput(); e != nil {
			t.Fatal(e, string(out))
		}
		data, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		client = &http.Client{Transport: fake(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data)), ContentLength: int64(len(data)), Header: http.Header{}}, nil
		})}
		a.find(c.ID).Episodes[0].queue()
		id, v := a.next(kind)
		if id != c.ID {
			t.Fatal("not scheduled", kind)
		}
		a.transfer(id, v)
		if ep := a.find(id).episode(v.ID); ep.Status != "Downloaded" {
			t.Fatal(ep.Error)
		}
		b := App{db: db, media: root}
		if e = b.loadLibrary(); e != nil {
			t.Fatal(e)
		}
		b.scan(b.find(id))
		w := httptest.NewRecorder()
		b.serve(w, httptest.NewRequest("GET", "/play?id="+id+"&episode="+v.ID, nil))
		if kind == "Audio" {
			// The container gains podcast tags, but playback must preserve every audio packet.
			ctx := context.Background()
			if err := os.WriteFile(filepath.Join(dir, "played.mp3"), w.Body.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			if hash := packetHash(ctx, root, filepath.Base(path)); hash == "" || hash != packetHash(ctx, root, "played.mp3") {
				t.Fatal("audio packets changed")
			}
			if ok, err := tagCheck(ctx, root, "played.mp3", tagItem{title: c.Title, episode: v}); err != nil || !ok {
				t.Fatal("missing podcast tags", err)
			}
			episode := b.find(id).episode(v.ID)
			data, e = os.ReadFile(filepath.Join(dir, episode.File))
			if e != nil {
				t.Fatal(e)
			}
		}
		if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), data) {
			t.Fatal(kind, "playback mismatch", w.Code)
		}
	}
}
