package main

import (
	"strings"
	"testing"
)

func TestAutomaticMediaType(t *testing.T) {
	for _, test := range []struct{ suggestion, mime, want string }{
		{"Audio", "video/mp4", "Video"}, {"Video", "audio/mpeg", "Audio"},
	} {
		rss := "<rss><channel><title>Test</title><item><title>Episode</title><enclosure type=\"" + test.mime + "\" url=\"https://example.org/media\"/></item></channel></rss>"
		c, err := parseWithDetection(strings.NewReader(rss), "https://example.org/rss", test.suggestion, true)
		if err != nil || c.Kind != test.want || len(c.Episodes) != 1 {
			t.Fatalf("%+v %v", c, err)
		}
	}
}
