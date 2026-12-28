package main

import (
	"testing"
	"time"
)

func TestYoutubeGap(t *testing.T) {
	if youtubeDelay(nil) != 2*time.Minute {
		t.Fatal("missing default")
	}
	for s, n := range map[int]int{-1: 120, 3601: 120, 0: 0, 30: 30, 3600: 3600} {
		if youtubeDelay(&s) != time.Duration(n)*time.Second {
			t.Fatal(s)
		}
	}
	now := time.Now()
	if youtubeWait(now, now) != "" || youtubeWait(now.Add(119*time.Second+1), now) != "YouTube cooldown · 2:00" {
		t.Fatal("countdown")
	}
}
func TestYoutubeScheduler(t *testing.T) {
	a, c := reliabilityFixture(t)
	c.Episodes[0].Provider = "YouTube"
	c.Episodes[0].queue()
	c.Episodes[1].queue()
	a.youtubeLast = time.Now().Add(-time.Second)
	if _, ep := a.next(c.Kind); ep.ID != c.Episodes[1].ID || c.Episodes[0].Status != "Queued" {
		t.Fatal("cooldown must only block YouTube")
	}
	c.Episodes[1].Status = "Downloaded"
	a.youtubeLast = time.Now().Add(-3 * time.Minute)
	if _, ep := a.next(c.Kind); ep.ID != c.Episodes[0].ID {
		t.Fatal("YouTube did not resume")
	}
}
func TestDelayPersistence(t *testing.T) {
	a, _ := reliabilityFixture(t)
	if err := a.loadSettings(); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{45, 0} {
		s := a.prefs
		s.YouTubeDelay = &n
		if err := a.saveSettings(s); err != nil {
			t.Fatal(err)
		}
		if err := a.loadSettings(); err != nil || youtubeDelay(a.prefs.YouTubeDelay) != time.Duration(n)*time.Second {
			t.Fatal(n, err)
		}
	}
}
