package main

import (
	"encoding/xml"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAlternate(t *testing.T) {
	c, e := parse(strings.NewReader(`<rss xmlns:podcast="https://podcastindex.org/namespace/1.0"><channel><title>Test</title><language>sv-SE</language><item><title>Episode</title><enclosure type="audio/mpeg" url="https://example.org/a"/><podcast:alternateEnclosure type="video/mp4" length="543"><podcast:source uri="https://example.org/v"/></podcast:alternateEnclosure></item></channel></rss>`), "https://example.org/feed", "Video")
	if e != nil || c.Language != "sv-SE" || len(c.Episodes) != 1 || c.Episodes[0].Size != 543 {
		t.Fatal(c, e)
	}
}
func TestProviderLinks(t *testing.T) {
	for link, want := range map[string]string{"https://youtu.be/123456789ab": "YouTube", "https://www.youtube.com/playlist?list=PL9876543210": "YouTube", "https://vimeo.com/1234": "Vimeo", "https://youtube.com.example.org/watch?v=123456789ab": ""} {
		if got, _ := videoSource(link); got != want {
			t.Fatal(link)
		}
	}
	hits := unique([][]podcastHit{{{Source: "Apple", FeedURL: "https://example.org/a"}}, {{Source: "SR", FeedURL: "https://example.org/a#x"}}})
	if len(hits) != 1 || !strings.Contains(hits[0].Source, "SR") {
		t.Fatal(hits)
	}
}
func TestRetentionAndExport(t *testing.T) {
	d := t.TempDir()
	root, e := os.OpenRoot(d)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	c := Channel{Title: "A & B", Source: "https://example.org/?a=1&b=2", Kind: "Audio", Folder: "test", Keep: 1}
	if e = root.Mkdir("test", 0755); e != nil {
		t.Fatal(e)
	}
	for _, id := range []string{"a", "b", "c"} {
		v := Episode{Title: id, ID: id, Date: "2020-01-0" + map[string]string{"a": "1", "b": "2", "c": "3"}[id], Ext: "mp3", Status: "Downloaded", Size: 1}
		v.File = dest(&c, v)
		if e = os.WriteFile(filepath.Join(d, v.File), []byte("x"), 0600); e != nil {
			t.Fatal(e)
		}
		info, _ := root.Stat(v.File)
		v.Managed = info.ModTime().UnixNano()
		if id == "a" {
			v.Managed--
		}
		c.Episodes = append(c.Episodes, v)
	}
	a := App{media: root, channels: []Channel{c}}
	a.prune(&c)
	if c.Episodes[0].Status != "Downloaded" || c.Episodes[1].Status != "Expired" || c.Episodes[2].Status != "Downloaded" {
		t.Fatal(c)
	}
	w := httptest.NewRecorder()
	a.exportOPML(w, "Audio")
	var doc struct {
		Feeds []struct {
			URL string `xml:"xmlUrl,attr"`
		} `xml:"body>outline"`
	}
	if xml.Unmarshal(w.Body.Bytes(), &doc) != nil || len(doc.Feeds) != 1 || doc.Feeds[0].URL != c.Source {
		t.Fatal(w.Body.String())
	}
}

func TestDirectVideo(t *testing.T) {
	raw := "https://player.vimeo.com/progressive_redirect/playback/123/video.mp4?token=sample"
	c, ok := publicLink(raw, "Video")
	if !ok || c.Episodes[0].URL != raw || c.Episodes[0].Ext != "mp4" {
		t.Fatal(c)
	}
	if _, ok = publicLink(raw, "Audio"); ok {
		t.Fatal("video in audio library")
	}
	if _, ok = publicLink("https://vimeo.com.example.org/video.mp4", "Video"); ok {
		t.Fatal("wrong origin")
	}
}

func TestDiscoverVideoWithoutProviders(t *testing.T) {
	q := command{Directory: "Featured", Kind: "Video"}
	q.prefs.NoYouTube = true
	q.prefs.NoApple = true
	hits, err := discover(t.Context(), q)
	if err != nil || len(hits) < 2 {
		t.Fatal(hits, err)
	}
	for _, h := range hits {
		if !strings.Contains(h.FeedURL, "_video_hd.xml") {
			t.Fatal(h)
		}
	}
}
