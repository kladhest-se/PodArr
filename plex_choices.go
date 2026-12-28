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
	"time"
)

type libraryChoice struct{ Key, Title, Type string }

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
