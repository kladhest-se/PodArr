package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Separate key-only endpoints from the browser login and its POST commands.
func (a *App) externalAPI(w http.ResponseWriter, r *http.Request) bool {
	path := r.URL.Path
	if !strings.HasPrefix(path, "/api/v1/") && !(path == "/api" && r.Header.Get("X-Api-Key") != "") {
		return false
	}
	w.Header().Set("Cache-Control", "no-store")
	if !a.authorized("api", r.Header.Get("X-Api-Key")) {
		http.Error(w, "API key required", 401)
		return true
	}
	if path == "/api" {
		a.serve(w, r)
		return true
	}
	if r.Method != "GET" {
		w.Header().Set("Allow", "GET")
		http.Error(w, "GET required", 405)
		return true
	}
	w.Header().Set("Content-Type", "application/json")
	a.Lock()

	var result any
	switch strings.TrimPrefix(path, "/api/v1/") {
	case "system/status":
		result = map[string]any{"appName": "PodArr", "version": "0.1-0045", "channels": len(a.channels), "ready": a.media != nil}
	case "library":
		result = append([]Channel{}, a.channels...)
	case "queue", "history":
		items := []any{}
		for _, c := range a.channels {
			for _, v := range c.Episodes {
				if strings.HasSuffix(path, "/queue") && (v.Status == "Queued" || v.Status == "Downloading" || v.Status == "Paused") || strings.HasSuffix(path, "/history") && (v.Status == "Downloaded" || v.Status == "Failed") {
					items = append(items, struct {
						Channel string
						Episode
					}{c.ID, v})
				}
			}
		}
		result = items
	default:
		a.Unlock()
		http.NotFound(w, r)
		return true
	}
	data, err := json.Marshal(result)
	a.Unlock()
	if err != nil {
		http.Error(w, "encoding failed", 500)
	} else {
		w.Write(data)
	}
	return true
}

// Accept a server plus a section ID, or an existing explicit refresh URL.
func plexEndpoint(raw, section string, check bool) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	path := strings.TrimRight(u.Path, "/")
	if prefix, rest, found := strings.Cut(path, "/library/sections/"); found && strings.HasSuffix(rest, "/refresh") {
		if !check {
			return raw
		}
		section = strings.TrimSuffix(rest, "/refresh")
		path = prefix
	}
	if section == "" {
		if check {
			u.Path = "/identity"
			u.RawPath = ""
			u.RawQuery = ""
			return u.String()
		}
		if strings.HasSuffix(path, "/refresh") {
			return raw
		}
		return ""
	}
	if _, err := strconv.ParseUint(section, 10, 64); err != nil {
		return ""
	}
	u.RawPath = ""
	u.Path = path + "/library/sections/" + section
	if !check {
		u.Path += "/refresh"
	}
	return u.String()
}

type connectionConfig struct {
	Webhooks                                                         map[string]string
	Discord, TelegramToken, ChatID, Ntfy, Webhook                    string
	Plex, PlexSection, PlexAudioSection, PlexVideoSection, PlexToken string
	Jellyfin, JellyfinToken                                          string
}

type serverChange struct {
	HookID                                                 string
	Session                                                string
	Name, Operation, Address, Token, Section, Audio, Video string
}

// Do not expose credentials embedded in a legacy connection URL.
func publicAddress(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return strings.TrimRight(raw, "/")
}

func (a *App) mediaServer(change serverChange) (connectionConfig, error) {
	a.Lock()
	defer a.Unlock()
	var cfg connectionConfig
	if change.Name != "Webhook" && change.Name != "Plex" && change.Name != "Jellyfin" {
		return cfg, errors.New("Unknown media server")
	}
	if change.Operation != "save" && change.Operation != "remove" && change.Operation != "test" {
		return cfg, errors.New("Unknown operation")
	}
	path := filepath.Join(a.data, "connect.json")
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		raw = []byte("{}")
	} else if err != nil {
		return cfg, errors.New("Cannot read connections")
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil || json.Unmarshal(raw, &cfg) != nil {
		return cfg, errors.New("Check connect.json before editing connections")
	}
	if change.Name == "Webhook" {
		id := change.HookID
		if change.Operation == "test" {
			return cfg, errors.New("Use Test saved connections")
		}
		if cfg.Webhooks == nil {
			cfg.Webhooks = map[string]string{}
		}
		if id == "" && change.Operation == "save" {
			id = rand.Text()
		} else if cfg.hookURLs()[id] == "" {
			return cfg, errors.New("Webhook no longer exists")
		}
		address := ""
		if change.Operation == "save" {
			address = strings.TrimSpace(change.Address)
			u, e := url.Parse(address)
			if e != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
				return cfg, errors.New("Enter an HTTP or HTTPS webhook URL")
			}
		}
		key := "Webhooks"
		if id == "legacy" {
			key = "Webhook"
			cfg.Webhook = address
		} else if address == "" {
			delete(cfg.Webhooks, id)
		} else {
			cfg.Webhooks[id] = address
		}
		for k := range fields {
			if strings.EqualFold(k, key) {
				delete(fields, k)
			}
		}
		if id == "legacy" {
			fields[key], _ = json.Marshal(cfg.Webhook)
		} else {
			fields[key], _ = json.Marshal(cfg.Webhooks)
		}
		return cfg, writePrivate(path, fields)
	}
	name := change.Name
	address := strings.TrimSpace(change.Address)
	secret := strings.TrimSpace(change.Token)
	keys := []string{name, name + "Token"}
	previous, token := cfg.Jellyfin, cfg.JellyfinToken
	if name == "Plex" {
		keys = append(keys, "PlexSection", "PlexAudioSection", "PlexVideoSection")
		previous, token = cfg.Plex, cfg.PlexToken
		if change.Operation != "remove" {
			if secret != "" {
				return cfg, errors.New("Use Sign in with Plex")
			}
			if change.Session != "" {
				login := a.plexSessions[change.Session]
				secret = login.servers[address]
				if secret == "" || time.Now().After(login.expires) {
					return cfg, errors.New("Sign in again and select a Plex server")
				}
			}
		}
	}
	// Preserve unrelated integrations, including unrecognized settings.
	for k := range fields {
		for _, field := range keys {
			if strings.EqualFold(k, field) {
				delete(fields, k)
			}
		}
	}
	var draft connectionConfig
	if change.Operation != "remove" {
		address = publicAddress(address)
		if address == "" {
			return draft, errors.New("Enter an HTTP or HTTPS server URL without credentials or query parameters")
		}
		if secret == "" && address == publicAddress(previous) {
			secret = token
		}
		if secret == "" || strings.ContainsAny(secret, "\r\n") {
			return draft, errors.New("Enter a new credential for this server")
		}
		values := []string{address, secret}
		if name == "Plex" {
			if strings.Contains(address, "/library/sections/") {
				return draft, errors.New("Enter the base Plex address and a separate library section ID")
			}
			if change.Section == "" && (change.Audio == "" || change.Video == "") {
				return draft, errors.New("Enter a default section ID or set both audio and video IDs")
			}
			for _, id := range []string{change.Section, change.Audio, change.Video} {
				if id != "" {
					if n, e := strconv.ParseUint(id, 10, 64); e != nil || n == 0 {
						return draft, errors.New("Use positive numeric section IDs")
					}
				}
				values = append(values, id)
			}
			draft.Plex, draft.PlexToken = address, secret
			draft.PlexSection, draft.PlexAudioSection, draft.PlexVideoSection = change.Section, change.Audio, change.Video
		} else {
			draft.Jellyfin, draft.JellyfinToken = address, secret
		}
		for i, key := range keys {
			if values[i] != "" {
				fields[key], _ = json.Marshal(values[i])
			}
		}
	}
	if change.Operation != "test" {
		if err := writePrivate(path, fields); err != nil {
			return connectionConfig{}, errors.New("Cannot save connections")
		}
	}
	if name == "Plex" && change.Operation == "save" {
		delete(a.plexSessions, change.Session)
	}
	return draft, nil
}

func (cfg connectionConfig) hookURLs() map[string]string {
	out := map[string]string{}
	if cfg.Webhook != "" {
		out["legacy"] = cfg.Webhook
	}
	for id, dest := range cfg.Webhooks {
		out[id] = dest
	}
	return out
}
func (cfg connectionConfig) hookLabels() map[string]string {
	labels := map[string]string{}
	for id, dest := range cfg.hookURLs() {
		if u, e := url.Parse(dest); e == nil {
			labels[id] = u.Hostname() + " · " + id[:min(6, len(id))]
		}
	}
	return labels
}
