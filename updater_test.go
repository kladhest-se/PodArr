package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"testing"
)

type mainFixture struct{ sha string }

func (f mainFixture) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.HasSuffix(req.URL.Path, "/commits") && req.URL.Query().Get("sha") != "main" {
		return nil, fmt.Errorf("wrong branch")
	}
	body := fmt.Sprintf(`[{"sha":"%s","commit":{"message":"Change","committer":{"date":"2026-01-02"}}}]`, f.sha)
	if strings.Contains(req.URL.Path, "/releases/tags/") {
		body = fmt.Sprintf(`{"tag_name":"dev-%s","prerelease":true,"assets":[{"name":"podarr-linux-%s","size":12,"digest":"sha256:%s","browser_download_url":"https://github.com/%s/releases/download/dev-%s/podarr-linux-%s"}]}`, f.sha, runtime.GOARCH, strings.Repeat("a", 64), upstream, f.sha, runtime.GOARCH)
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestChannelBuild(t *testing.T) {
	sha := strings.Repeat("b", 40)
	x := channelInfo{CanInstall: true, Target: "branch:main", Options: map[string]string{}}
	x.history(t.Context(), &http.Client{Transport: mainFixture{sha}}, nil)
	if !x.Ready || x.Options[x.Target] != sha || len(x.History) != 1 {
		t.Fatal(x)
	}
	asset := x.asset
	asset.URL = "https://example.org/file"
	y := channelInfo{CanInstall: true, Target: "stable"}
	y.history(t.Context(), nil, []githubRelease{{Tag: "dev-foo", Prerelease: true}, {Tag: "v1", Assets: []releaseAsset{asset}}})
	if y.Ready || len(y.History) != 1 || y.History[0].Ref != "v1" {
		t.Fatal(y)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte("build")))
	for _, s := range []string{"build", "other", "buil", "build!"} {
		if (checkPayload(strings.NewReader(s), io.Discard, 5, digest) == nil) != (s == "build") {
			t.Fatal(s)
		}
	}
}
