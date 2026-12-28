package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSavedPlexLibraries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/library/sections" || r.Header.Get("X-Plex-Token") != "saved" {
			t.Error("unexpected request")
			return
		}
		io.WriteString(w, `{"MediaContainer":{"Directory":[{"key":"7","title":"TV","type":"show"}]}}`)
	}))
	defer srv.Close()
	a := new(App)
	a.data = t.TempDir()
	if err := os.WriteFile(filepath.Join(a.data, "connect.json"), []byte(`{"Plex":"`+srv.URL+`","PlexToken":"saved"}`), 0600); err != nil {
		t.Fatal(err)
	}
	list, err := a.plexChoices(context.Background(), "", srv.URL)
	if err != nil || len(list) != 1 || list[0].Key != "7" {
		t.Fatal(list, err)
	}
	if _, err = a.plexChoices(context.Background(), "", srv.URL+"/other"); err == nil {
		t.Fatal("untrusted address accepted")
	}
}
