package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"
	"time"
)

type podcastHit struct {
	Rank                                               int
	CollectionID                                       int64
	Source, Language, PrimaryGenreName                 string
	CollectionName, ArtistName, FeedURL, ArtworkURL100 string
	TrackCount                                         int
}

func searchApple(ctx context.Context, term, country string) ([]podcastHit, error) {
	term = strings.TrimSpace(term)
	if len([]rune(term)) < 2 || len([]rune(term)) > 150 || strings.Contains(term, "://") {
		return nil, errors.New("Enter a podcast name of 2–150 characters")
	}
	if country == "" {
		country = "SE"
	}
	if len(country) != 2 || strings.Trim(country, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		return nil, errors.New("Invalid country")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	params := url.Values{"media": {"podcast"}, "entity": {"podcast"}, "limit": {"20"}, "term": {term}, "country": {country}}
	r, e := get(ctx, "https://itunes.apple.com/search?"+params.Encode())
	if e != nil {
		return nil, errors.New("Apple Podcasts search is unavailable. Try again or paste a feed URL.")
	}
	defer r.Body.Close()
	var response struct{ Results []podcastHit }
	if json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&response) != nil || response.Results == nil {
		return nil, errors.New("Could not read Apple Podcasts results")
	}
	hits := []podcastHit{}
	seen := map[string]bool{}
	for _, h := range response.Results {
		u, e := url.Parse(h.FeedURL)
		if e != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || seen[h.FeedURL] || h.CollectionName == "" {
			continue
		}
		seen[h.FeedURL] = true
		if !strings.HasPrefix(h.ArtworkURL100, "https://") {
			h.ArtworkURL100 = ""
		}
		hits = append(hits, h)
	}
	return hits, nil
}

func searchSR(ctx context.Context, term string) ([]podcastHit, error) {
	term = strings.TrimSpace(term)
	if len([]rune(term)) < 2 || len([]rune(term)) > 150 {
		return nil, errors.New("Enter a show name of 2–150 characters")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	r, e := get(ctx, "https://api.sr.se/api/v2/programs?format=json&pagination=false")
	if e != nil {
		return nil, errors.New("Sveriges Radio search is unavailable. Try again or paste an RSS link.")
	}
	defer r.Body.Close()
	var data struct {
		Programs []struct {
			Name, ProgramSlug, ProgramImage string
			HasPod                          bool
			Channel                         struct{ Name string }
		}
	}
	if json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&data) != nil || data.Programs == nil {
		return nil, errors.New("Could not read Sveriges Radio programmes")
	}
	norm := func(s string) string {
		return strings.NewReplacer("å", "a", "ä", "a", "ö", "o", "é", "e", "-", " ").Replace(strings.ToLower(s))
	}
	needle := norm(term)
	hits := []podcastHit{}
	for _, p := range data.Programs {
		if !p.HasPod || p.ProgramSlug == "" || strings.ContainsAny(p.ProgramSlug, "./?#") {
			continue
		}
		text := norm(p.Name + " " + p.ProgramSlug + " " + p.Channel.Name)
		match := true
		for _, word := range strings.Fields(needle) {
			if !strings.Contains(text, word) {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		h := podcastHit{CollectionName: p.Name, ArtistName: "Sveriges Radio · " + p.Channel.Name, FeedURL: "https://public-api.sr.se/rss/" + url.PathEscape(p.ProgramSlug)}
		if strings.HasPrefix(p.ProgramImage, "https://") {
			h.ArtworkURL100 = p.ProgramImage
		}
		if norm(p.Name) == needle {
			hits = append([]podcastHit{h}, hits...)
		} else {
			hits = append(hits, h)
		}
	}
	return hits, nil
}
