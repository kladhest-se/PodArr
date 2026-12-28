package main

import (
	"context"
	"database/sql"
	"io"
	"net/http"
	"strings"
	"testing"
)

type releaseStub struct{}

func (releaseStub) RoundTrip(req *http.Request) (*http.Response, error) {
	body := `{"tag_name":"v3"}`
	if strings.HasSuffix(req.URL.Path, "/releases") {
		body = `[{"tag_name":"preview","prerelease":true},{"tag_name":"internal","draft":true},{"tag_name":"v2"}]`
	}
	if strings.HasSuffix(req.URL.Path, "/branches") {
		body = `[{"name":"feature/new","commit":{"sha":"abcdef"}}]`
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
}
func TestUpdateSourceSelection(t *testing.T) {
	db, e := sql.Open("sqlite", ":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	a := &App{db: db}
	ctx := context.Background()
	for target, want := range map[string]string{"stable": "v2", "release:preview": "preview", "branch:feature/new": "abcdef"} {
		if _, e := a.releaseFeed(ctx, "saveSource", target); e != nil {
			t.Fatal(e)
		}
		info, e := a.readSource(ctx, &http.Client{Transport: releaseStub{}}, "checkUpdates", "")
		if e != nil || info.Target != target || info.Options[target] != want || info.Options["release:internal"] != "" {
			t.Fatal(info, e)
		}
	}
	if _, e := a.releaseFeed(ctx, "saveSource", "branch:../bad"); e == nil {
		t.Fatal("invalid source saved")
	}
}
