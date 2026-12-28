package main

import "testing"

func TestProgressTotal(t *testing.T) {
	for line, want := range map[string]int64{"podarr:2326:NA": 2326, "podarr:NA:8000": 8000, "podarr:NA:NA": 0, "[download] Destination: -": 0, "podarr:123:456": 123} {
		if got := progressTotal(line); got != want {
			t.Errorf("%q got %d want %d", line, got, want)
		}
	}
}
func TestExistingYouTubeCover(t *testing.T) {
	v := Episode{Provider: "YouTube", URL: "https://www.youtube.com/watch?v=abcDEF123_-"}
	if episodeArt(v) != "https://i.ytimg.com/vi/abcDEF123_-/hqdefault.jpg" {
		t.Fatal("missing fallback")
	}
	v.URL += "&other=value"
	if episodeArt(v) != "" {
		t.Fatal("invalid id accepted")
	}
}
