package main

import (
	"strings"
	"testing"
)

func TestCompatiblePodcastFormat(t *testing.T) {
	f := podcastFormat("mp4", 720)
	if !strings.Contains(strings.Split(f, "/")[0], "[vcodec^=avc][acodec^=mp4a]") || strings.Count(f, "[height<=720]") != 3 {
		t.Fatal(f)
	}
	if podcastFormat("m4a", 720) != "bestaudio[ext=m4a][protocol=https]" {
		t.Fatal("audio changed")
	}
}

func TestPreferMP4Enclosure(t *testing.T) {
	rss := `<rss><channel><title>Media</title><item><guid>stable</guid><enclosure type="video/webm" url="https://example.org/a.webm"/><enclosure type="video/mp4" url="https://example.org/a.mp4"/></item></channel></rss>`
	c, err := parse(strings.NewReader(rss), "https://example.org/feed", "Video")
	if err != nil || len(c.Episodes) != 1 || c.Episodes[0].Ext != "mp4" {
		t.Fatal(c, err)
	}
}
