package main

import "testing"

func TestChannelAvatarSearch(t *testing.T) {
	hits, err := channelHits([]byte(`{"entries":[{"channel":"Pivot with Kara Swisher and Scott Galloway","id":"UCBHGZpDF2fsqPIPi0pNyuTg","thumbnail":"//yt3.ggpht.com/small","thumbnails":[{"url":"//yt3.ggpht.com/small","width":88,"height":88},{"url":"//yt3.ggpht.com/large","width":176,"height":176},{"url":"https://example.org/banner","width":1280,"height":720}]}]}`))
	got := unique([][]podcastHit{hits})
	if err != nil || len(got) != 1 || got[0].ArtworkURL100 != "https://yt3.ggpht.com/large" {
		t.Fatal(err, got)
	}
	if mediaArtwork("//yt3.ggpht.com/avatar", nil) != "https://yt3.ggpht.com/avatar" {
		t.Fatal("missing fallback")
	}
	for _, bad := range []string{"http://example.org", "javascript:alert(1)", "///nohost", "//user@example.org/avatar"} {
		if mediaArtwork(bad, nil) != "" {
			t.Fatal(bad)
		}
	}
}
