package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUnavailableClipFallback(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	script := `#!/bin/sh
for url do :; done
case "$url" in
 *FTqi5wW62z4) echo "$FAILURE" >&2; exit 1;;
 *jNQXAC9IVRw) exit 0;;
 *) exit 2;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "yt-dlp"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		msg      string
		fallback bool
	}{
		{"ERROR: This video is unavailable", true},
		{"Video unavailable. Sign in to confirm your age", false},
		{"HTTP Error 429: Too Many Requests", false},
		{"Private video", false},
	} {
		t.Setenv("FAILURE", test.msg)
		y := ytAccess{Until: time.Now().Add(time.Hour), Video: "FTqi5wW62z4"}
		x := y.status(context.Background(), dir, true)
		want := "FTqi5wW62z4"
		if test.fallback {
			want += " → jNQXAC9IVRw"
		}
		if x["Tested"] != want || y.paused() == test.fallback {
			t.Fatal(x)
		}
	}
}
