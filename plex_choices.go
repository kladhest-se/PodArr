package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type libraryChoice struct {
	Key, Title, Type string
	Location         []struct{ Path string }
}

func (a *App) plexChoices(ctx context.Context, session, address string) ([]libraryChoice, error) {
	a.Lock()
	login := a.plexSessions[session]
	var token string
	// Never forward a stored token to an address chosen by the browser.
	if session == "" {
		var cfg connectionConfig
		raw, err := os.ReadFile(filepath.Join(a.data, "connect.json"))
		if err == nil && json.Unmarshal(raw, &cfg) == nil && address != "" && address == publicAddress(cfg.Plex) {
			token = cfg.PlexToken
		}
	} else if time.Now().Before(login.expires) {
		token = login.servers[address]
	}
	a.Unlock()
	if token == "" {
		return nil, errors.New("Sign in again and select a Plex server")
	}
	return plexLibraries(ctx, address, token)
}
func plexLibraries(ctx context.Context, address, token string) ([]libraryChoice, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", address+"/library/sections", nil)
	if e != nil {
		return nil, errors.New("Invalid Plex server")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Plex-Token", token)
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return nil, errors.New("Cannot reach Plex. Try another server connection.")
	}
	defer res.Body.Close()
	var reply struct {
		MediaContainer struct{ Directory []libraryChoice }
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&reply) != nil {
		return nil, errors.New("Cannot list Plex libraries")
	}
	choices := []libraryChoice{}
	for _, v := range reply.MediaContainer.Directory {
		if n, e := strconv.ParseUint(v.Key, 10, 64); e == nil && n > 0 && (v.Type == "show" || v.Type == "movie" || v.Type == "artist") {
			choices = append(choices, v)
		}
	}
	return choices, nil
}

// Prefer the most specific folder. A unique podcast title also works across different mounts.
func podcastSection(list []libraryChoice, kind, root string) string {
	best, key := 0, ""
	root = filepath.Clean(root)
	for _, lib := range list {
		if !(kind == "Audio" && lib.Type == "artist" || kind == "Video" && (lib.Type == "show" || lib.Type == "movie")) {
			continue
		}
		score := 0
		title := strings.ToLower(strings.TrimSpace(lib.Title))
		if title == strings.ToLower(kind+" Podcasts") || title == strings.ToLower(kind+" Podcast") {
			score = 1
		}
		for _, loc := range lib.Location {
			path := filepath.Clean(loc.Path)
			if filepath.IsAbs(path) && path != "/" && inside(path, root) {
				score = max(score, 2+len(path))
			}
		}
		if score > best {
			best, key = score, lib.Key
		} else if score == best && key != lib.Key {
			key = ""
		}
	}
	return key
}

func (a *App) resolvePodcastSections(ctx context.Context, c *connectionConfig) error {
	if c.Plex == "" || c.PlexSection != "" || strings.Contains(c.Plex, "/library/sections/") || c.PlexAudioSection != "" && c.PlexVideoSection != "" {
		return nil
	}
	list, err := plexLibraries(ctx, c.Plex, c.PlexToken)
	if err != nil {
		return err
	}
	a.Lock()
	prefs := a.prefs
	a.Unlock()
	if c.PlexAudioSection == "" {
		c.PlexAudioSection = podcastSection(list, "Audio", prefs.Audio.Root)
	}
	if c.PlexVideoSection == "" {
		c.PlexVideoSection = podcastSection(list, "Video", prefs.Video.Root)
	}
	return nil
}
