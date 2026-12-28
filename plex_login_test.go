package main

import (
	"testing"
	"time"
)

func TestPlexServerBinding(t *testing.T) {
	server := "https://nas.plex.direct:32400"
	a := &App{data: t.TempDir(), plexSessions: map[string]plexLogin{"flow": {expires: time.Now().Add(time.Minute), servers: map[string]string{server: "private"}}}}
	q := serverChange{Operation: "save", Name: "Plex", Session: "flow", Section: "1", Address: "https://other.plex.direct"}
	if _, e := a.mediaServer(q); e == nil {
		t.Fatal("unapproved server")
	}
	q.Address = server
	if draft, e := a.mediaServer(q); e != nil || draft.PlexToken != "private" {
		t.Fatal("save failed", e)
	}
	if _, e := a.mediaServer(q); e == nil {
		t.Fatal("reused session")
	}
	q.Session = ""
	if draft, e := a.mediaServer(q); e != nil || draft.PlexToken != "private" {
		t.Fatal("lost saved login")
	}
}
