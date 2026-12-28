package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExternalAPI(t *testing.T) {
	db, e := sql.Open("sqlite", ":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	a := App{db: db, data: t.TempDir()}
	if e = a.loadLibrary(); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO access_keys VALUES('api','ok')"); e != nil {
		t.Fatal(e)
	}
	a.channels = []Channel{{ID: "c", Episodes: []Episode{{Status: "Queued"}, {Status: "Downloaded"}}}}
	for _, route := range []string{"/api/v1/system/status", "/api/v1/library", "/api/v1/queue", "/api/v1/history", "/api"} {
		for _, key := range []string{"bad", "ok"} {
			method := "GET"
			if route == "/api" {
				method = "POST"
			}
			r := httptest.NewRequest(method, route, strings.NewReader(`{"Action":"list"}`))
			r.Header.Set("Content-Type", "application/json; charset=utf-8")
			r.Header.Set("X-Api-Key", key)
			w := httptest.NewRecorder()
			if !a.externalAPI(w, r) || key == "bad" && w.Code != 401 || key == "ok" && (w.Code != 200 || !json.Valid(w.Body.Bytes())) {
				t.Fatal(route, w.Code, w.Body.String())
			}
		}
	}
}
func TestPlexSectionURLs(t *testing.T) {
	base := "https://example.org/plex"
	if plexEndpoint(base, "3", false) != base+"/library/sections/3/refresh" || plexEndpoint(base, "3", true) != base+"/library/sections/3" || plexEndpoint(base, "", false) != "" {
		t.Fatal("invalid section routing")
	}
}

func TestPlexMediaSections(t *testing.T) {
	a := App{data: t.TempDir()}
	calls := make(chan string, 8)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Plex-Token") != "example" || r.URL.RawQuery != "" || r.Method != "GET" {
			t.Error("wrong credentials or method")
		}
		calls <- r.URL.Path
	}))
	defer server.Close()
	data := fmt.Sprintf(`{"Plex":"%s/proxy","PlexToken":"example","PlexAudioSection":"2","PlexVideoSection":"7"}`, server.URL)
	if err := os.WriteFile(filepath.Join(a.data, "connect.json"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	results := a.testConnections(context.Background())
	if results["Plex audio"] != "200 OK" || results["Plex video"] != "200 OK" {
		t.Fatal(results)
	}
	a.notifyMedia("show", "Downloaded", "Audio")
	a.notifyMedia("show", "Downloaded", "Video")
	for _, path := range []string{"2", "7", "2/refresh", "7/refresh"} {
		if len(calls) == 0 || <-calls != "/proxy/library/sections/"+path {
			t.Fatal(path)
		}
	}
}

func TestMediaServerEditor(t *testing.T) {
	a := App{data: t.TempDir()}
	path := filepath.Join(a.data, "connect.json")
	if err := os.WriteFile(path, []byte(`{"Other":7,"Plex":"http://old","PlexToken":"old","PlexSection":"9"}`), 0600); err != nil {
		t.Fatal(err)
	}
	calls := make(chan string, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Emby-Token") != "secret" || r.URL.RawQuery != "" {
			t.Error("wrong credentials")
		}
		calls <- r.Method + " " + r.URL.Path
	}))
	defer srv.Close()
	edit := serverChange{Name: "Jellyfin", Address: srv.URL + "/jellyfin/", Token: "secret", Operation: "test"}
	cfg, err := a.mediaServer(edit)
	if err != nil || checkConnections(context.Background(), cfg)["Jellyfin"] != "200 OK" {
		t.Fatal(err)
	}
	if len(calls) != 1 || <-calls != "GET /jellyfin/System/Info" {
		t.Fatal("unexpected test request")
	}
	edit.Operation = "save"
	if _, err = a.mediaServer(edit); err != nil {
		t.Fatal(err)
	}
	edit.Token = ""
	edit.Address = "http://new.example"
	if _, err = a.mediaServer(edit); err == nil {
		t.Fatal("reused key for a new address")
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), `"Other":7`) || !strings.Contains(string(raw), `"PlexToken":"old"`) {
		t.Fatal("lost unrelated configuration")
	}
	if _, err = a.mediaServer(serverChange{Name: "Plex", Operation: "remove"}); err != nil {
		t.Fatal(err)
	}
	a.notifyMedia("show", "Downloaded", "Audio")
	if len(calls) != 1 || <-calls != "POST /jellyfin/Library/Refresh" {
		t.Fatal("missing scan")
	}
}

func TestExtraWebhook(t *testing.T) {
	a := App{data: t.TempDir()}
	for _, dest := range []string{"https://example.com/private", "https://example.org/private"} {
		cfg, err := a.mediaServer(serverChange{Name: "Webhook", Operation: "save", Address: dest})
		if err != nil {
			t.Fatal(err)
		}
		if len(cfg.Webhooks) == 2 {
			for id := range cfg.Webhooks {
				updated, err := a.mediaServer(serverChange{Name: "Webhook", Operation: "remove", HookID: id})
				if err != nil || len(updated.Webhooks) != 1 || updated.Webhooks[id] != "" {
					t.Fatal("wrong hook removed", err)
				}
				return
			}
		}
	}
	t.Fatal("missing second hook")
}

func TestAutomaticPodcastSections(t *testing.T) {
	a := App{data: t.TempDir()}
	a.prefs.Audio.Root = "/music/podcasts"
	a.prefs.Video.Root = "/video/podcasts"
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Plex-Token") != "example" {
			t.Error("wrong token")
		}
		if r.URL.Path == "/library/sections" {
			fmt.Fprint(w, `{"MediaContainer":{"Directory":[{"key":"1","title":"Music","type":"artist","Location":[{"path":"/music"}]},{"key":"2","title":"Audio","type":"artist","Location":[{"path":"/music/podcasts"}]},{"key":"3","title":"Video Podcasts","type":"show","Location":[{"path":"/mounted/video"}]}]}}`)
			return
		}
		calls = append(calls, r.URL.Path)
	}))
	defer srv.Close()
	path := filepath.Join(a.data, "connect.json")
	if err := writePrivate(path, connectionConfig{Plex: srv.URL, PlexToken: "example"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.mediaServer(serverChange{Name: "Plex", Address: srv.URL, Operation: "save"}); err != nil {
		t.Fatal(err)
	}
	a.notifyMedia("show", "Downloaded", "Audio")
	a.notifyMedia("show", "Downloaded", "Video")
	if fmt.Sprint(calls) != "[/library/sections/2/refresh /library/sections/3/refresh]" {
		t.Fatal(calls)
	}
	if podcastSection([]libraryChoice{{Key: "1", Title: "Audio Podcasts", Type: "artist"}, {Key: "2", Title: "Audio Podcasts", Type: "artist"}}, "Audio", "/test") != "" {
		t.Fatal("ambiguous")
	}
}
