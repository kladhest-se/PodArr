package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPersistentMediaLinks(t *testing.T) {
	r := syncRecord{syncMapping: syncMapping{Remote: "/media"}}
	f := playbackFile{Show: "show", Item: "file", Path: "episode.mkv"}
	m := remoteItem{ID: "42", Path: "/media/episode.mkv"}
	inspect := func(op string) linkRow {
		t.Helper()
		_, e := matchMedia(&r, []playbackFile{f}, []remoteItem{m}, syncRequest{Op: op, Key: f.linkKey(), Target: m.ID, TargetPath: m.Path})
		if e != nil {
			t.Fatal(e)
		}
		return r.Review.Rows[0]
	}
	if inspect("inspect").ID != "42" {
		t.Fatal("path")
	}
	f.Path = "new.mkv"
	m.Path = "/changed/video.mkv"
	if inspect("inspect").ID != "42" {
		t.Fatal("lost saved link")
	}
	if inspect("unlink").ID != "" || inspect("inspect").ID != "" {
		t.Fatal("excluded")
	}
	if inspect("link").Method != "Manual" {
		t.Fatal("manual")
	}
	f.meta.episode("80454", 1, 1)
	m.meta.episode("80454", 1, 1)
	if inspect("auto").Method != "Metadata" {
		t.Fatal("metadata")
	}
	m.ID = "43"
	m.meta = mediaIdentity{Title: "Pilot", Year: "1994", Seconds: 1200}
	f.meta = m.meta
	if row := inspect("inspect"); row.ID != "" || row.Suggest != "43" {
		t.Fatal(row)
	}
	f.meta.movie("23", "tt1234567")
	m.meta.movie("23", "")
	if inspect("inspect").ID != "43" {
		t.Fatal("movie")
	}
	f.meta = mediaIdentity{}
	m.meta = mediaIdentity{}
	f.meta.podcast("feed", "episode")
	m.meta.podcast("feed", "episode")
	if inspect("auto").ID != "43" {
		t.Fatal("podcast")
	}
	other := m
	other.ID = "44"
	other.Path = "different"
	delete(r.Links, f.linkKey())
	matches, _ := matchMedia(&r, []playbackFile{f}, []remoteItem{m, other}, syncRequest{})
	if len(matches) != 0 {
		t.Fatal("ambiguous")
	}
}
func TestServerIdentifiers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("type") == "2" {
			fmt.Fprint(w, `{"MediaContainer":{"Metadata":[{"ratingKey":"5","guid":"plex://show/5","Guid":[{"id":"tvdb://80454"}]}]}}`)
			return
		}
		if r.URL.Path == "/Users/alex/Items" {
			fmt.Fprint(w, `{"Items":[{"Id":"12","Type":"Movie","ProviderIds":{"Tmdb":"123"},"Path":"/movie","UserData":{}}]}`)
			return
		}
		fmt.Fprint(w, `{"MediaContainer":{"Metadata":[{"type":"episode","guid":"plex://episode/12","grandparentRatingKey":"5","ratingKey":"12","parentIndex":1,"index":1,"Media":[{"Part":[{"file":"/episode"}]}]}]}}`)
	}))
	defer srv.Close()
	for server, want := range map[string]string{"Plex": "tvdb/80454/1/1", "Jellyfin": "tmdb/123"} {
		q := libraryQuery{Server: server, Kind: "show", Library: "1", User: "alex", series: map[string]string{}}
		page, e := q.lookup(context.Background(), srv.URL, "secret")
		if e != nil || len(page.Items) != 1 || len(page.Items[0].meta.Keys) != 1 || page.Items[0].meta.Keys[0] != want {
			t.Fatal(server, page, e)
		}
	}
}
