package main

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMetadataReuse(t *testing.T) {
	var c metadataCache
	var calls atomic.Int32
	fetch := func() ([]byte, error) { calls.Add(1); time.Sleep(time.Millisecond); return []byte("{}"), nil }
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			b, e := c.load(t.Context(), "search", time.Minute, fetch)
			if e != nil || string(b) != "{}" {
				t.Error(b, e)
			}
		})
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatal(calls.Load())
	}
	c.entries["search"].expires = time.Now().Add(-time.Second)
	c.load(t.Context(), "search", time.Minute, fetch)
	if calls.Load() != 2 {
		t.Fatal("expired result reused")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.load(ctx, "x", time.Minute, fetch); err != context.Canceled {
		t.Fatal(err)
	}
	for i := range 160 {
		c.load(t.Context(), strconv.Itoa(i), time.Minute, func() ([]byte, error) { return []byte("{}"), nil })
	}
	if len(c.entries) > 128 {
		t.Fatal("cache exceeded limit")
	}
	for _, err := range []error{errors.New("offline"), nil} {
		c.load(t.Context(), "broken", time.Minute, func() ([]byte, error) { return []byte("invalid"), err })
		if c.entries["broken"] != nil {
			t.Fatal("cached failed lookup")
		}
	}
}
func TestLookupSpacing(t *testing.T) {
	p := lookupPacer{gap: 20 * time.Millisecond}
	start := time.Now()
	if p.wait(t.Context()) != nil || p.wait(t.Context()) != nil || time.Since(start) < p.gap {
		t.Fatal("missing delay")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if p.wait(ctx) != context.Canceled {
		t.Fatal("ignored cancellation")
	}
}

func TestLookupOptions(t *testing.T) {
	var c metadataCache
	calls := 0
	fetch := func() ([]byte, error) { calls++; return []byte("{}"), nil }
	for _, ttl := range []time.Duration{time.Hour, time.Hour, time.Minute, 0, 0} {
		if _, err := c.load(t.Context(), "key", ttl, fetch); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 4 {
		t.Fatal(calls)
	}
	var s Settings
	if s.lookupPolicy().gap != 2*time.Second || s.lookupPolicy().search != 15*time.Minute {
		t.Fatal("defaults")
	}
	n := 11
	s.YouTubeLookupGap = &n
	if s.validLookups() {
		t.Fatal("accepted invalid delay")
	}
	n = 0
	if !s.validLookups() || s.lookupPolicy().gap != 0 {
		t.Fatal("zero delay")
	}
	n = 1441
	s.YouTubeLookupGap = nil
	s.YouTubeCache = &n
	if s.validLookups() {
		t.Fatal("accepted invalid cache duration")
	}
}
