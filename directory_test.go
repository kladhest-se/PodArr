package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestAppleSearch(t *testing.T) {
	old := client
	defer func() { client = old }()
	client = &http.Client{Transport: fake(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if r.URL.Host != "itunes.apple.com" || q.Get("term") != "P3 & Ä" || q.Get("country") != "SE" {
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"results":[{"collectionName":"Show","feedUrl":"https://example.org/rss"},{"collectionName":"Duplicate","feedUrl":"https://example.org/rss"},{"collectionName":"No feed"}]}`))}, nil
	})}
	hits, e := searchApple(context.Background(), "P3 & Ä", "SE")
	if e != nil || len(hits) != 1 || hits[0].CollectionName != "Show" {
		t.Fatal(hits, e)
	}
}

func TestSRSearch(t *testing.T) {
	old := client
	defer func() { client = old }()
	client = &http.Client{Transport: fake(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.sr.se" {
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"programs":[{"name":"P3 Dokumentär","programslug":"p3-dokumentar","haspod":true},{"name":"P3 Dokumentär Live","programslug":"live","haspod":false}]}`))}, nil
	})}
	hits, e := searchSR(context.Background(), "p3 dokumentar")
	if e != nil || len(hits) != 1 || hits[0].FeedURL != "https://public-api.sr.se/rss/p3-dokumentar" {
		t.Fatal(hits, e)
	}
}
