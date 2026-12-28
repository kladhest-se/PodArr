package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
)

func TestTwoWayPlayback(t *testing.T) {
	for _, server := range []string{"Plex", "Jellyfin"} {
		t.Run(server, func(t *testing.T) {
			var mu sync.Mutex
			m := playbackMark{MS: 20000}
			writes := 0
			ignore := false
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/library/sections":
					fmt.Fprint(w, `{"MediaContainer":{}}`)
					return
				case "/identity":
					fmt.Fprint(w, `{"MediaContainer":{"machineIdentifier":"machine"}}`)
					return
				case "/library/sections/1/all":
					n := 0
					if m.Played {
						n = 1
					}
					fmt.Fprintf(w, `{"MediaContainer":{"Metadata":[{"ratingKey":"9","viewOffset":%d,"viewCount":%d,"Media":[{"Part":[{"file":"/remote/old/02.mp3"}]}]}]}}`, m.MS, n)
					return
				case "/Users/alex/Items":
					fmt.Fprintf(w, `{"Items":[{"Id":"9","Path":"/remote/old/02.mp3","UserData":{"Played":%t,"PlaybackPositionTicks":%d}}]}`, m.Played, m.MS*10000)
					return
				}
				writes++
				if ignore {
					return
				}
				switch r.URL.Path {
				case "/:/progress":
					m.MS, _ = strconv.ParseInt(r.URL.Query().Get("time"), 10, 64)
				case "/:/scrobble":
					m = playbackMark{Played: true}
				case "/:/unscrobble":
					m = playbackMark{}
				case "/UserItems/9/UserData":
					if r.Method != "POST" || r.URL.Query().Get("userId") != "alex" {
						t.Error("wrong account")
					}
					var data struct {
						Played                bool
						PlaybackPositionTicks int64
					}
					if e := json.NewDecoder(r.Body).Decode(&data); e != nil {
						t.Error(e)
					}
					m = playbackMark{data.Played, data.PlaybackPositionTicks / 10000}
				default:
					t.Error(r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer srv.Close()
			a, c := reliabilityFixture(t)
			root := c.Base
			a.data = t.TempDir()
			b, _ := json.Marshal(connectionConfig{Plex: srv.URL, PlexToken: "token", Jellyfin: srv.URL, JellyfinToken: "token"})
			if e := os.WriteFile(filepath.Join(a.data, "connect.json"), b, 0600); e != nil {
				t.Fatal(e)
			}

			q := syncRequest{libraryQuery: libraryQuery{Server: server, User: "alex", Library: "1", Kind: "artist"}, Minutes: 5, Local: root, Remote: "/remote"}
			run := func(op string) syncMapping {
				t.Helper()
				q.Op = op
				list, e := a.managePlayback(context.Background(), q)
				if e != nil || len(list) != 1 {
					t.Fatal(e, list)
				}
				return list[0]
			}
			q.Remote = ""
			first := run("enable")
			if first.Remote != root {
				t.Fatal("download folder not inherited")
			}
			q.Op = "remove"
			q.ID = first.ID
			if _, e := a.managePlayback(context.Background(), q); e != nil {
				t.Fatal(e)
			}
			q.Remote = "/remote"
			q.ID = run("enable").ID
			if r := run("run"); r.Imported != 1 || a.syncFiles(root)[0].State.MS != 20000 {
				t.Fatal(r)
			}
			h, e := a.hub(context.Background(), syncRequest{Op: "overview"})
			if e != nil || len(h.Links) != 1 || h.Links[0].Link == "" || h.Links[0].Origin != server {
				t.Fatal(h, e)
			}
			local := func(v playbackMark) {
				if e := a.importPlayback(a.syncFiles(root)[0], v); e != nil {
					t.Fatal(e)
				}
			}
			local(playbackMark{MS: 50000})
			if r := run("run"); r.Exported != 1 {
				t.Fatal(r)
			}
			run("run")
			mu.Lock()
			if writes != 1 {
				t.Error("echo", writes)
			}
			m = playbackMark{Played: true}
			mu.Unlock()
			if r := run("run"); r.Imported != 1 {
				t.Fatal(r)
			}
			if !c.Episodes[0].RemotePlayed {
				t.Fatal("remote completion lost protection")
			}
			local(playbackMark{})
			if r := run("run"); r.Exported != 1 {
				t.Fatal(r)
			}
			local(playbackMark{Played: true})
			if r := run("run"); r.Exported != 1 {
				t.Fatal(r)
			}
			local(playbackMark{MS: 30000})
			mu.Lock()
			m = playbackMark{MS: 40000}
			mu.Unlock()
			r := run("run")
			if len(r.Conflicts) != 1 {
				t.Fatal(r)
			}
			q.Choice = "pull"
			q.Conflict = r.Conflicts[0].ID
			if r = run("resolve"); r.Imported != 1 {
				t.Fatal(r)
			}
			mu.Lock()
			ignore = true
			mu.Unlock()
			local(playbackMark{MS: 60000})
			for range 2 {
				if r = run("run"); len(r.Conflicts) != 1 {
					t.Fatal(r)
				}
			}
			mu.Lock()
			if writes != 4 {
				t.Error(writes)
			}
			mu.Unlock()
			if !run("pause").Paused {
				t.Error("pause")
			}
			r = run("inspect")
			if len(r.History) == 0 || r.Matched != 1 || r.Review == nil {
				t.Fatal(r)
			}
			for _, row := range r.Review.Rows {
				if row.ID == "9" {
					q.Key = row.Key
					q.Target = row.ID
					q.TargetPath = row.Target
				}
			}
			if q.Key == "" {
				t.Fatal("missing link")
			}
			run("unlink")
			if r = run("inspect"); r.Matched != 0 {
				t.Fatal("unlink did not persist")
			}
			run("link")
			records, e := a.syncRecords()
			if e != nil || len(records) != 1 || records[0].Links[q.Key].Method != "Manual" || records[0].Review != nil {
				t.Fatal("invalid stored mapping", e)
			}
			q.Minutes = 15
			if r = run("interval"); r.Minutes != 15 || !r.Paused {
				t.Fatal(r)
			}
			mu.Lock()
			if writes != 4 {
				t.Error("review changed playback")
			}
			mu.Unlock()
		})
	}
}
