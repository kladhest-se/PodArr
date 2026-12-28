package main

import (
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const mixed = `<rss xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel><title>Both</title>
<itunes:image href="https://example.org/a.jpg"/>
<item><title>First</title><guid>x</guid><itunes:season>1</itunes:season><enclosure type="audio/mpeg" url="https://example.org/file" length="6"/><enclosure type="video/mp4" url="https://example.org/video.mp4"/></item>
<item><title>Repeat</title><guid>x</guid><enclosure url="https://example.org/file.mp3"/></item>
<item><title>Ignored</title><enclosure type="application/pdf" url="https://example.org/file.pdf"/></item>
</channel></rss>`

func sample(t *testing.T, kind string) Channel {
	t.Helper()
	c, e := parse(strings.NewReader(mixed), "https://example.org/rss", kind)
	if e != nil || len(c.Episodes) != 1 || c.Art == "" || c.Episodes[0].Season != 1 {
		t.Fatal(c, e)
	}
	return c
}
func TestLibraries(t *testing.T) {
	a, v := sample(t, "Audio"), sample(t, "Video")
	if a.ID == v.ID || a.Episodes[0].Ext != "mp3" || v.Episodes[0].Ext != "mp4" {
		t.Fatal(a, v)
	}
}

type fake func(*http.Request) (*http.Response, error)

func (f fake) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestQueueAndRecovery(t *testing.T) {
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
	app := &App{db: db, media: root}
	if e = app.loadLibrary(); e != nil {
		t.Fatal(e)
	}
	a, v := sample(t, "Audio"), sample(t, "Video")
	app.merge(a, true)
	app.merge(v, false)
	if app.channels[0].Episodes[0].Status != "Available" {
		t.Fatal("backfill")
	}
	a = sample(t, "Audio")
	x := a.Episodes[0]
	x.ID = "second"
	a.Episodes = append(a.Episodes, x)
	app.merge(a, false)
	app.merge(a, false)
	if len(app.find(a.ID).Episodes) != 2 || app.find(a.ID).episode("second").Status != "Queued" {
		t.Fatal("monitor")
	}
	app.find(v.ID).Episodes[0].queue()
	if e = app.writeLibrary(); e != nil {
		t.Fatal(e)
	}
	app = &App{db: db, media: root}
	if e = app.loadLibrary(); e != nil {
		t.Fatal(e)
	}
	id, ep := app.next("Audio")
	if id != a.ID || ep.ID != "second" {
		t.Fatal(id, ep)
	}
	if vid, _ := app.next("Video"); vid != v.ID {
		t.Fatal(vid)
	}
	old := client
	defer func() { client = old }()
	client = &http.Client{Transport: fake(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("abcdef")), ContentLength: 6, Header: http.Header{"Content-Type": {"audio/mpeg"}}}, nil
	})}
	for i := 0; i < 2; i++ {
		if e = app.download(id, ep); e != nil {
			t.Fatal(e)
		}
		c := app.find(id)
		p := c.episode(ep.ID)
		p.Status = "Downloaded"
		app.scan(c)
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/play?id="+id+"&episode="+ep.ID, nil)
		req.Header.Set("Range", "bytes=1-3")
		app.serve(w, req)
		if w.Code != 206 || w.Body.String() != "bcd" {
			t.Fatal(w.Code, w.Body.String())
		}
		if i == 0 {
			if e = root.RemoveAll(c.Folder); e != nil {
				t.Fatal(e)
			}
			app.scan(c)
			if p.Status != "Missing" {
				t.Fatal(p.Status)
			}
			p.queue()
			id, ep = app.next("Audio")
		}
	}
}
func TestPrivateAddresses(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "::1", "::ffff:192.168.0.1", "169.254.169.254", "10.0.1.1", "fc00::1", "100.64.0.1"} {
		if public(netip.MustParseAddr(s)) {
			t.Fatal(s)
		}
	}
}
