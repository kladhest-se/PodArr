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

func TestDevelopmentMigration(t *testing.T) {
	db, e := sql.Open("sqlite", ":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	a := &App{db: db}
	if _, e = a.releaseFeed(t.Context(), "saveSource", "stable"); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("UPDATE update_source SET target='branch:master'"); e != nil {
		t.Fatal(e)
	}
	sha := strings.Repeat("b", 40)
	x, e := a.readSource(t.Context(), &http.Client{Transport: mainFixture{sha}}, "checkUpdates", "")
	var saved string
	if e != nil || db.QueryRow("SELECT target FROM update_source").Scan(&saved) != nil || saved != "branch:main" || x.Target != saved || x.Options[saved] != sha || x.asset.URL == "" {
		t.Fatal(e, x)
	}
}

func TestDevelopmentGuard(t *testing.T) {
	db, e := sql.Open("sqlite", ":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	a := &App{db: db}
	ctx := t.Context()
	x, e := a.releaseFeed(ctx, "updateSource", "")
	if e != nil || x.Target != "stable" || x.DevelopmentOnly {
		t.Fatal(e, x)
	}
	for _, target := range []string{"branch:main", "stable"} {
		if _, e = a.releaseFeed(ctx, "saveSource", target); e != nil {
			t.Fatal(e)
		}
	}
	if locked, err := developmentGuard(db, strings.Repeat("a", 40)); !locked || err != nil {
		t.Fatal(locked, err)
	}
	x, e = a.releaseFeed(ctx, "updateSource", "")
	if e != nil || x.Target != "branch:main" || !x.DevelopmentOnly {
		t.Fatal(e, x)
	}
	if _, e = a.releaseFeed(ctx, "saveSource", "stable"); e != developmentOnly {
		t.Fatal(e)
	}
	updateStep("Test step")
	x, e = a.releaseFeed(ctx, "updateProgress", "")
	if e != nil || len(x.Steps) == 0 || !strings.HasSuffix(x.Steps[len(x.Steps)-1], "Test step") {
		t.Fatal(e, x)
	}
}
