package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHubAuditAndTimer(t *testing.T) {
	a, c := reliabilityFixture(t)
	base := c.Base
	a.data = t.TempDir()
	for _, file := range []string{"cover-" + key("x"), "cover-custom.jpg"} {
		if e := os.WriteFile(filepath.Join(a.data, file), []byte("test"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	cache, e := a.hub(context.Background(), syncRequest{Op: "clearCache"})
	if e != nil || cache.Cached != 1 {
		t.Fatal(cache, e)
	}
	if _, e := os.Stat(filepath.Join(a.data, "cover-custom.jpg")); e != nil {
		t.Fatal(e)
	}
	a.restoreHold()
	end := time.Now().Add(time.Hour).Unix()
	if _, e := a.hub(context.Background(), syncRequest{Op: "timer", Until: end}); e != nil {
		t.Fatal(e)
	}
	a.syncWorker.until.Store(0)
	a.restoreHold()
	if a.syncWorker.until.Load() != end {
		t.Fatal("timer lost")
	}
	if _, e := a.hub(context.Background(), syncRequest{Op: "timer", Until: 1}); e == nil {
		t.Fatal("accepted past time")
	}
	if _, e := a.hub(context.Background(), syncRequest{Op: "timer"}); e != nil || a.syncWorker.until.Load() != 0 {
		t.Fatal("resume", e)
	}
	path := filepath.Join(base, "old", "extra.mp4")
	if e := os.WriteFile(path, []byte("ok"), 0600); e != nil {
		t.Fatal(e)
	}
	h, e := a.hub(context.Background(), syncRequest{Op: "audit"})
	if e != nil || len(h.Findings) != 1 || h.Free[base] == 0 {
		t.Fatal(h, e)
	}
	if b, e := os.ReadFile(path); e != nil || string(b) != "ok" {
		t.Fatal("modified file")
	}
}
