package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlexExport(t *testing.T) {
	const id = "UCBHGZpDF2fsqPIPi0pNyuTg"
	const art = "https://yt3.ggpht.com/avatar"
	const file = "private/S01E570 [qCLEHeEVpFY].mp4"
	a := &App{channels: []Channel{{Title: "Prof G Markets", Kind: "Video", Source: "https://www.youtube.com/channel/" + id + "/videos", Art: art + "?private", Episodes: []Episode{{URL: ytPrefix + "qCLEHeEVpFY", Title: "Test", File: file, Provider: "YouTube", Status: "Downloaded"}, {Title: "private", URL: ytPrefix + "12345678901", Provider: "YouTube"}}}}}
	out := a.plexSnapshot()
	if len(out) != 1 || out[0].ID != id || out[0].Poster != art || len(out[0].Episodes) != 1 || out[0].Episodes[0].Index != 570 || out[0].Episodes[0].ID != "qCLEHeEVpFY" {
		t.Fatal(out)
	}
	raw, err := json.Marshal(out)
	if err != nil || strings.Contains(string(raw), "private") {
		t.Fatal(string(raw), err)
	}
	path := filepath.Join(t.TempDir(), "export.json")
	if err = writePlexSnapshot(path, raw); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != string(raw) {
		t.Fatal(err)
	}
}
