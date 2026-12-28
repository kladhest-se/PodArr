package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type enclosure struct {
	URL    string `xml:"url,attr"`
	Length int64  `xml:"length,attr"`
	Type   string `xml:"type,attr"`
}
type rssItem struct {
	Title       string    `xml:"title"`
	Description string    `xml:"description"`
	Date        string    `xml:"pubDate,omitempty"`
	File        enclosure `xml:"enclosure"`
}
type localRSS struct {
	XMLName     xml.Name  `xml:"rss"`
	Version     string    `xml:"version,attr"`
	Title       string    `xml:"channel>title"`
	Link        string    `xml:"channel>link"`
	Description string    `xml:"channel>description"`
	Items       []rssItem `xml:"channel>item"`
}

func (a *App) authorized(scope, token string) bool {
	var saved string
	return token != "" && a.db.QueryRow("SELECT token FROM access_keys WHERE scope=?", scope).Scan(&saved) == nil && subtle.ConstantTimeCompare([]byte(token), []byte(saved)) == 1
}
func (a *App) local(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	q := r.URL.Query()
	id := q.Get("id")
	if (r.Method != "GET" && r.Method != "HEAD") || id == "" || !a.authorized("feed:"+id, q.Get("key")) {
		http.NotFound(w, r)
		return
	}
	if r.URL.Path == "/local/media" {
		r.URL.Path = "/play"
		a.serve(w, r)
		return
	}
	a.Lock()
	c := a.find(id)
	if c == nil {
		a.Unlock()
		http.NotFound(w, r)
		return
	}
	scheme := "https"
	if r.TLS == nil {
		scheme = "http"
	}
	base := scheme + "://" + r.Host
	doc := localRSS{Version: "2.0", Title: c.Title, Link: base, Description: c.Description}
	if doc.Description == "" {
		doc.Description = c.Title
	}
	for _, v := range c.Episodes {
		if v.Status != "Downloaded" {
			continue
		}
		q.Set("episode", v.ID)
		typ := mime.TypeByExtension(filepath.Ext(v.File))
		if typ == "" {
			typ = strings.ToLower(c.Kind) + "/" + strings.TrimPrefix(filepath.Ext(v.File), ".")
		}
		d := ""
		if t, e := time.Parse("2006-01-02", v.Date); e == nil {
			d = t.Format(time.RFC1123Z)
		}
		doc.Items = append(doc.Items, rssItem{v.Title, v.Description, d, enclosure{base + "/local/media?" + q.Encode(), v.Size, typ}})
	}
	a.Unlock()
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	xml.NewEncoder(w).Encode(doc)
}

var backupName = regexp.MustCompile(`^backup-[0-9]{8}-[0-9]{6}\.db$`)

func stageRestore(dir, name string) error {
	if !backupName.MatchString(name) {
		return errors.New("Select a local backup")
	}
	src := filepath.Join(dir, name)
	f, e := os.Lstat(src)
	if e != nil || !f.Mode().IsRegular() {
		return errors.New("Missing backup")
	}
	u := url.URL{Scheme: "file", Path: src, RawQuery: "mode=ro"}
	db, e := sql.Open("sqlite", u.String())
	if e != nil {
		return e
	}
	defer db.Close()
	if err := validateSnapshot(db); err != nil {
		return err
	}
	tmp := filepath.Join(dir, "restore-"+rand.Text()+".tmp")
	defer os.Remove(tmp)
	if _, e = db.Exec("VACUUM INTO ?", tmp); e != nil {
		return e
	}
	return os.Link(tmp, filepath.Join(dir, "restore.pending"))
}
func restore(dir string) error {
	src := filepath.Join(dir, "restore.pending")
	if _, e := os.Stat(src); os.IsNotExist(e) {
		return nil
	} else if e != nil {
		return e
	}
	if info, err := os.Lstat(src); err != nil || !info.Mode().IsRegular() {
		return errors.New("Invalid restore file")
	}
	u := url.URL{Scheme: "file", Path: src, RawQuery: "mode=ro"}
	pending, err := sql.Open("sqlite", u.String())
	if err != nil {
		return err
	}
	err = validateSnapshot(pending)
	pending.Close()
	if err != nil {
		return err
	}
	target := filepath.Join(dir, "podarr.db")
	db, e := sql.Open("sqlite", target)
	if e != nil {
		return e
	}
	at := time.Now()
	for {
		name := filepath.Join(dir, "backup-"+at.Format("20060102-150405")+".db")
		if _, err := os.Lstat(name); os.IsNotExist(err) {
			_, e = db.Exec("VACUUM INTO ?", name)
			if e == nil {
				_ = os.WriteFile(name+".restore", nil, 0600)
			}
			break
		} else if err != nil {
			e = err
			break
		}
		at = at.Add(time.Second)
	}
	db.Close()
	if e != nil {
		return e
	}
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		if _, e = os.Stat(target + suffix); !os.IsNotExist(e) {
			return errors.New("database still busy")
		}
	}
	return os.Rename(src, target)
}
func toolVersions() map[string]string {
	versions := map[string]string{}
	for _, name := range []string{"yt-dlp", "deno", "ffmpeg"} {
		if status := videoToolStatus(name); status != "" {
			versions[name] = status
			continue
		}
		flag := "--version"
		if name == "ffmpeg" {
			flag = "-version"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		b, e := exec.CommandContext(ctx, name, flag).Output()
		cancel()
		if e == nil {
			versions[name] = strings.Split(string(b), "\n")[0]
		} else {
			versions[name] = "Unavailable"
		}
	}
	return versions
}
func convert(ctx context.Context, r *os.Root, src, format string, v Episode, title, author string, reserve int) error {
	return encodeAudio(ctx, r, src, format, v, title, author, reserve, 0, nil)
}
func encodeAudio(ctx context.Context, r *os.Root, src, format string, v Episode, title, author string, reserve, bitrate int, cover []byte) error {
	if bitrate == 0 {
		bitrate = 160
	}
	in, e := r.Open(src)
	if e != nil {
		return e
	}
	defer in.Close()
	dst := src + ".encoded"
	out, e := r.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0644)
	if e != nil {
		return e
	}
	defer out.Close()
	defer r.Remove(dst)
	codec, mux := "aac", "ipod"
	switch format {
	case "copy-m4a":
		codec = "copy"
	case "copy-mp3":
		codec, mux = "copy", "mp3"
	case "mp3":
		codec = "libmp3lame"
		mux = "mp3"
	case "aac":
		mux = "adts"
	case "m4a":
	default:
		return errors.New("unsupported audio conversion")
	}
	args := []string{"-nostdin", "-v", "error", "-protocol_whitelist", "pipe,fd", "-i", "fd:"}
	if len(cover) > 0 && format != "aac" {
		args = append(args, "-protocol_whitelist", "pipe", "-i", "pipe:3")
	}
	album := audioAlbum(title, v.Date)
	if codec == "copy" && len(cover) == 0 {
		args = append(args, "-map", "0:v?", "-c:v", "copy")
	}
	if author != "" {
		args = append(args, "-metadata", "composer="+author)
	}
	audio := "0:a:0"
	if codec == "copy" {
		audio = "0:a"
	}
	args = append(args, "-map", audio, "-c:a", codec)
	if codec != "copy" {
		args = append(args, "-b:a", strconv.Itoa(bitrate)+"k")
	}
	args = append(args, "-metadata", "title="+v.Title, "-metadata", "album="+album, "-metadata", "artist="+title, "-metadata", "album_artist="+title, "-metadata", "date="+v.Date, "-metadata", "comment="+v.Description, "-metadata", "description="+v.Description, "-map_chapters", "0", "-f", mux)
	if v.Episode > 0 {
		args = append(args, "-metadata", "track="+strconv.Itoa(v.Episode))
	}
	if v.Season > 0 {
		args = append(args, "-metadata", "disc="+strconv.Itoa(v.Season))
	}
	var pic *os.File
	if len(cover) > 0 && format != "aac" {
		pic, e = os.CreateTemp("", "podarr-art-")
		if e != nil {
			return e
		}
		defer os.Remove(pic.Name())
		defer pic.Close()
		if _, e = pic.Write(cover); e != nil {
			return e
		}
		if _, e = pic.Seek(0, 0); e != nil {
			return e
		}
		args = append(args, "-map", "1:v:0", "-c:v", "mjpeg", "-frames:v", "1", "-disposition:v", "attached_pic")
	}

	cmd := exec.CommandContext(ctx, "ffmpeg", append(args, "fd:")...)
	if pic != nil {
		cmd.ExtraFiles = []*os.File{pic}
	}
	cmd.Stdin = in
	cmd.Stdout = out
	if e = cmd.Run(); e != nil {
		return errors.New("audio conversion failed. Check FFmpeg and the source format")
	}
	if info, e := out.Stat(); e != nil || info.Size() == 0 {
		return errors.New("empty converted audio")
	}
	if e = space(r, reserve, 0); e != nil {
		return e
	}
	return r.Link(dst, v.File)
}

// Endpoints and credentials are configured only through a private file on the NAS.
func (a *App) notify(title, status string) { a.notifyMedia(title, status, "") }
func (a *App) notifyMedia(title, status, kind string) {
	var cfg connectionConfig
	b, e := os.ReadFile(filepath.Join(a.data, "connect.json"))
	if e != nil || json.Unmarshal(b, &cfg) != nil {
		return
	}
	send := func(target, method, body, typ string, plex bool) {
		if target == "" {
			return
		}
		u, e := url.Parse(target)
		if e != nil || u.User != nil || u.Hostname() == "" || u.Scheme != "https" && !(plex && u.Scheme == "http") {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		req, e := http.NewRequestWithContext(ctx, method, target, strings.NewReader(body))
		if e != nil {
			return
		}
		req.Header.Set("Content-Type", typ)
		if plex {
			if method == "POST" {
				req.Header.Set("X-Emby-Token", cfg.JellyfinToken)
			} else {
				req.Header.Set("X-Plex-Token", cfg.PlexToken)
			}
		}
		cl := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, e := cl.Do(req)
		if e == nil {
			defer res.Body.Close()
			io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
		}
		if e != nil || res.StatusCode >= 300 {
			a.event(u.Hostname(), "Notification failed")
		}
	}
	msg := fmt.Sprintf("%s · %s", status, title)
	post := func(dst string, payload any) {
		data, _ := json.Marshal(payload)
		send(dst, "POST", string(data), "application/json", false)
	}
	for _, dest := range cfg.hookURLs() {
		post(dest, map[string]string{"title": title, "status": status})
	}
	post(cfg.Discord, map[string]any{"content": msg, "allowed_mentions": map[string]any{"parse": []string{}}})
	if cfg.TelegramToken != "" && cfg.ChatID != "" {
		post("https://api.telegram.org/bot"+cfg.TelegramToken+"/sendMessage", map[string]string{"chat_id": cfg.ChatID, "text": msg})
	}
	send(cfg.Ntfy, "POST", msg, "text/plain", false)
	if status == "Downloaded" {
		if cfg.Plex != "" {
			if kind == "Audio" && cfg.PlexAudioSection == "" || kind == "Video" && cfg.PlexVideoSection == "" {
				if err := a.resolvePodcastSections(context.Background(), &cfg); err != nil {
					a.event("Plex", err.Error())
				}
			}
			section := cfg.PlexSection
			if kind == "Audio" && cfg.PlexAudioSection != "" {
				section = cfg.PlexAudioSection
			}
			if kind == "Video" && cfg.PlexVideoSection != "" {
				section = cfg.PlexVideoSection
			}
			if target := plexEndpoint(cfg.Plex, section, false); target != "" {
				send(target, "GET", "", "", true)
			} else {
				a.event("Plex", "No matching "+kind+" library. Select it in Settings → Connections → Plex.")
			}
		}
		if cfg.Jellyfin != "" && cfg.JellyfinToken != "" {
			send(strings.TrimRight(cfg.Jellyfin, "/")+"/Library/Refresh", "POST", "", "application/json", true)
		}
	}
}
func (a *App) keyAction(q command, out *json.Encoder, fail func(string)) {
	scope := "api"
	if q.ID != "" {
		if a.find(q.ID) == nil {
			fail("No show")
			return
		}
		scope = "feed:" + q.ID
	}
	token := ""
	if q.Monitor {
		token = rand.Text() + rand.Text()
	}
	if _, e := a.db.Exec("INSERT OR REPLACE INTO access_keys VALUES(?,?)", scope, token); e != nil {
		fail(e.Error())
		return
	}
	out.Encode(token)
}

// Keep access changes local to the DSM package account even on a passwordless LAN.
func configureAccount(data string) error {
	var q struct {
		User, Password string
		DisableLogin   bool
	}
	if e := json.NewDecoder(os.Stdin).Decode(&q); e != nil {
		return errors.New("expected account JSON on stdin")
	}
	if q.DisableLogin {
		return writePrivate(filepath.Join(data, "account.json"), &account{DisableLogin: true})
	}
	if q.Password == "" {
		return errors.New("missing password")
	}
	os.Setenv("wizard_user", q.User)
	os.Setenv("wizard_pass", q.Password)
	os.Setenv("wizard_confirm", q.Password)
	return install(data)
}
func (a *App) duplicates() []string {
	seen := map[string]string{}
	type match struct{ provider, title, id string }
	titles := map[string]match{}
	out := []string{}
	for _, c := range a.channels {
		for _, v := range c.Episodes {
			if v.URL == "" {
				continue
			}
			provider := v.Provider
			if provider == "" {
				provider = "RSS"
			}
			name := strings.Join(strings.Fields(strings.ToLower(v.Title)), " ")
			if len(name) >= 18 {
				if prev, ok := titles[name]; ok && prev.id != c.ID && prev.provider != provider {
					out = append(out, "Possible match · "+prev.title+" / "+c.Title+" · "+v.Title)
				} else {
					titles[name] = match{provider, c.Title, c.ID}
				}
			}
			k := c.Kind + "|" + v.URL
			title := c.Title + " · " + v.Title
			if old, ok := seen[k]; ok {
				out = append(out, old+" / "+title)
			} else {
				seen[k] = title
			}
		}
	}
	return out
}

// Reachability checks never post a notification or trigger a library scan.
func (a *App) testConnections(ctx context.Context) map[string]string {
	var cfg connectionConfig
	b, e := os.ReadFile(filepath.Join(a.data, "connect.json"))
	if e != nil || json.Unmarshal(b, &cfg) != nil {
		return map[string]string{"Connections": "Missing or invalid connect.json"}
	}
	return a.checkPodcastConnections(ctx, cfg)
}
func (a *App) checkPodcastConnections(ctx context.Context, cfg connectionConfig) map[string]string {
	err := a.resolvePodcastSections(ctx, &cfg)
	result := checkConnections(ctx, cfg)
	if err != nil {
		result["Plex"] = err.Error()
	} else if cfg.Plex != "" && cfg.PlexSection == "" && !strings.Contains(cfg.Plex, "/library/sections/") {
		delete(result, "Plex")
		if cfg.PlexAudioSection == "" {
			result["Plex audio"] = "No match. Choose an audio library if needed."
		}
		if cfg.PlexVideoSection == "" {
			result["Plex video"] = "No match. Choose a video library if needed."
		}
	}
	return result
}
func checkConnections(ctx context.Context, cfg connectionConfig) map[string]string {
	result := map[string]string{}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	cl := http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	check := func(name, target string) {
		if target == "" {
			return
		}
		result[name] = "Invalid address"
		u, e := url.Parse(target)
		if e != nil || u.Host == "" || u.User != nil || u.Scheme != "https" && (u.Scheme != "http" || name != "Plex" && name != "Jellyfin") {
			return
		}
		method := "HEAD"
		if name == "Plex" {
			endpoint := plexEndpoint(target, cfg.PlexSection, true)
			if endpoint == "" || plexEndpoint(target, cfg.PlexSection, false) == "" {
				result[name] = "Set a valid PlexSection or refresh URL"
				return
			}
			u, _ = url.Parse(endpoint)
			method = "GET"
		}
		if name == "Jellyfin" {
			u.Path = strings.TrimRight(u.Path, "/") + "/System/Info"
			method = "GET"
		}
		if name == "Telegram" {
			method = "GET"
		}
		req, e := http.NewRequestWithContext(ctx, method, u.String(), nil)
		if e != nil {
			return
		}
		if name == "Plex" {
			req.Header.Set("X-Plex-Token", cfg.PlexToken)
		}
		if name == "Jellyfin" {
			req.Header.Set("X-Emby-Token", cfg.JellyfinToken)
		}
		res, e := cl.Do(req)
		if e != nil {
			result[name] = "Unreachable or timed out"
			return
		}
		res.Body.Close()
		result[name] = res.Status
	}
	if cfg.PlexAudioSection == "" && cfg.PlexVideoSection == "" {
		check("Plex", cfg.Plex)
	} else {
		fallback := cfg.PlexSection
		for _, dest := range []struct{ name, id string }{{"Plex audio", cfg.PlexAudioSection}, {"Plex video", cfg.PlexVideoSection}} {
			cfg.PlexSection = dest.id
			if cfg.PlexSection == "" {
				cfg.PlexSection = fallback
			}
			check("Plex", cfg.Plex)
			result[dest.name] = result["Plex"]
			delete(result, "Plex")
		}
	}
	check("Jellyfin", cfg.Jellyfin)
	check("Discord", cfg.Discord)
	check("Webhook", cfg.Webhook)
	for id, dest := range cfg.Webhooks {
		check("Webhook "+id, dest)
	}
	check("ntfy", cfg.Ntfy)
	if cfg.TelegramToken != "" {
		check("Telegram", "https://api.telegram.org/bot"+cfg.TelegramToken+"/getMe")
	}
	return result
}

func validateSnapshot(db *sql.DB) error {
	var check string
	var n int
	if db.QueryRow("PRAGMA integrity_check").Scan(&check) != nil || check != "ok" || db.QueryRow("SELECT count(*) FROM shows JOIN episodes ON shows.id=episodes.show_id").Scan(&n) != nil {
		return errors.New("Invalid library backup")
	}
	return nil
}
