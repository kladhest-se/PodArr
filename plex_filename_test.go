package main

import (
	"strings"
	"testing"
)

func TestPlexYouTubeName(t *testing.T) {
	v := Episode{Provider: "YouTube", ID: "internal", Title: "Pilot", URL: "https://www.youtube.com/watch?v=AbCdEf12345", Ext: "mp4"}
	c := Channel{Kind: "Video", Episodes: []Episode{{ID: "new"}, v}}
	for _, pattern := range []string{"{title} [{id}]", "{title}", "{number} - {title}"} {
		got := namedFile(LibrarySettings{File: pattern}, &c, v)
		if !strings.Contains(got, "S01E01") || !strings.HasSuffix(got, "[AbCdEf12345].mp4") {
			t.Fatal(got)
		}
	}
}
