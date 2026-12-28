package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// One local library profile. Each mapping pins a server, its credentials,
// a library, and (for Jellyfin) a user. Tokens never enter the sync database.
type playbackMark struct {
	Played bool
	MS     int64
}
type syncRequest struct {
	Until                   int64
	Machine                 string
	Key, Target, TargetPath string
	libraryQuery
	Op, Local, Remote, Label, ID, Choice, Conflict string
	Minutes                                        int
}
type syncProblem struct {
	ID, Path      string
	Local, Remote playbackMark
}
type syncMapping struct {
	Host                                 string
	History                              []syncEvent
	Review                               *linkReview `json:",omitempty"`
	ID, Label, Local, Remote             string
	Query                                libraryQuery
	Minutes                              int
	Paused                               bool
	Checked                              int64
	Matched, Imported, Exported, Skipped int
	Error                                string
	Conflicts                            []syncProblem
}
type syncRecord struct {
	Machine string
	Links   map[string]savedLink
	syncMapping
	Account string
	Blocked map[string]bool
	Known   map[string]playbackMark
}
type playbackFile struct {
	meta                       mediaIdentity
	Show, Item, Revision, Path string
	State                      playbackMark
}
type playbackWorker struct {
	until atomic.Int64
	lock  sync.Mutex
	dirty atomic.Bool
}

func (a *App) syncTables() error {
	_, e := a.db.Exec("CREATE TABLE IF NOT EXISTS playback_maps(id TEXT PRIMARY KEY,data BLOB NOT NULL)")
	return e
}
func (a *App) syncRecords() ([]syncRecord, error) {
	rows, e := a.db.Query("SELECT data FROM playback_maps ORDER BY id")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var records []syncRecord
	for rows.Next() {
		var raw []byte
		var r syncRecord
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(raw, &r); e != nil {
			return nil, e
		}
		records = append(records, r)
	}
	return records, rows.Err()
}
func (a *App) storeMapping(r syncRecord) error {
	r.Review = nil
	data, e := json.Marshal(r)
	if e != nil {
		return e
	}
	_, e = a.db.Exec("INSERT OR REPLACE INTO playback_maps VALUES(?,?)", r.ID, data)
	return e
}
func (a *App) playbackLoop() {
	if a.syncTables() != nil {
		return
	}
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for range tick.C {
		if !a.syncWorker.lock.TryLock() {
			continue
		}
		dirty := a.syncWorker.dirty.Swap(false)
		records, e := a.syncRecords()
		if e == nil {
			for i := range records {
				r := &records[i]
				if !r.Paused && (time.Now().Unix()-r.Checked >= int64(r.Minutes*60) || dirty && r.Error == "") {
					a.runPlayback(context.Background(), r, syncRequest{})
				}
			}
		}
		a.syncWorker.lock.Unlock()
	}
}
func playbackID(parts ...string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(parts, "\x00"))))
}
func (a *App) managePlayback(ctx context.Context, q syncRequest) ([]syncMapping, error) {
	if q.Op != "status" {
		if !a.syncWorker.lock.TryLock() {
			return nil, errors.New("Sync already running. Try again shortly.")
		}
		defer a.syncWorker.lock.Unlock()
	}
	if err := a.syncTables(); err != nil {
		return nil, err
	}
	records, e := a.syncRecords()
	if e != nil {
		return nil, e
	}
	if q.Op == "enable" {
		switch q.Minutes {
		case 1, 5, 15, 30, 60:
		default:
			return nil, errors.New("Invalid sync interval")
		}
		if strings.TrimSpace(q.Remote) == "" {
			q.Remote = q.Local
		}
		if q.Server != "Plex" && q.Server != "Jellyfin" || !indexID.MatchString(q.Library) || q.Server == "Jellyfin" && !indexID.MatchString(q.User) || q.Local == "" || len(q.Label) > 500 {
			return nil, errors.New("Choose a library, user and download folder")
		}
		addr, token := a.syncCredentials(q.Server)
		if addr == "" || token == "" {
			return nil, errors.New("Configure the server first")
		}
		id := playbackID(q.Server, q.Library, q.Local)
		for _, r := range records {
			if r.ID == id {
				return nil, errors.New("Remove the old mapping before replacing it")
			}
			if r.Query.Server == q.Server && r.Query.User != q.User {
				return nil, errors.New("Use one server account for the shared library")
			}
		}
		q.Offset = 0
		endpoint, _ := url.Parse(addr)
		if endpoint == nil || endpoint.Host == "" {
			return nil, errors.New("Invalid server address")
		}
		r := syncRecord{Machine: q.Machine, syncMapping: syncMapping{Host: endpoint.Host, ID: id, Label: q.Label, Local: q.Local, Remote: q.Remote, Minutes: q.Minutes, Query: q.libraryQuery}, Account: playbackID(addr, token), Known: map[string]playbackMark{}}
		if e = a.storeMapping(r); e != nil {
			return nil, e
		}
		a.syncWorker.dirty.Store(true)
	} else if q.Op != "status" {
		found := false
		for i := range records {
			r := &records[i]
			if r.ID != q.ID {
				continue
			}
			found = true
			switch q.Op {
			case "interval":
				switch q.Minutes {
				case 1, 5, 15, 30, 60:
					r.Minutes = q.Minutes
				default:
					return nil, errors.New("Invalid sync interval")
				}
				e = a.storeMapping(*r)
			case "inspect", "link", "unlink", "auto":
				if err := a.comparePlayback(ctx, r, q); err != nil {
					return nil, err
				}
				if q.Op != "inspect" {
					if err := a.storeMapping(*r); err != nil {
						return nil, err
					}
				}
				var list []syncMapping
				for _, record := range records {
					list = append(list, record.syncMapping)
				}
				return list, nil
			case "remove":
				_, e = a.db.Exec("DELETE FROM playback_maps WHERE id=?", r.ID)
			case "pause", "resume":
				r.Paused = q.Op == "pause"
				e = a.storeMapping(*r)
			case "run", "resolve":
				if r.Paused {
					return nil, errors.New("Resume this mapping first")
				}
				e = a.runPlayback(ctx, r, q)
			default:
				return nil, errors.New("Unknown sync operation")
			}
			if e != nil {
				return nil, e
			}
		}
		if !found {
			return nil, errors.New("Mapping no longer exists")
		}
	}
	records, e = a.syncRecords()
	var out []syncMapping
	for _, r := range records {
		out = append(out, r.syncMapping)
	}
	return out, e
}
func (a *App) runPlayback(parent context.Context, r *syncRecord, request syncRequest) error {
	started := time.Now()
	defer func() { a.recordTask(r.Query.Server+" playback", started, r.Error != "") }()
	ctx, cancel := context.WithTimeout(parent, 90*time.Second)
	defer cancel()
	r.Error = ""
	r.Imported = 0
	r.Exported = 0
	r.Matched = 0
	r.Skipped = 0
	r.Conflicts = nil
	if err := a.comparePlayback(ctx, r, request); err != nil {
		r.Error = err.Error()
	}
	r.Checked = time.Now().Unix()
	r.History = append([]syncEvent{{r.Checked, r.Matched, r.Skipped, r.Imported, r.Exported, len(r.Conflicts), r.Error}}, r.History...)
	if len(r.History) > 20 {
		r.History = r.History[:20]
	}
	return a.storeMapping(*r)
}
func sameMark(a, b playbackMark) bool {
	if a.Played != b.Played {
		return false
	}
	if a.Played {
		return true
	}
	if a.MS == 0 || b.MS == 0 {
		return a.MS == b.MS
	}
	return a.MS-b.MS < 2000 && b.MS-a.MS < 2000
}
func direction(local, remote, base playbackMark, known bool) string {
	if sameMark(local, remote) {
		return "same"
	}
	if !known {
		base = playbackMark{}
	}
	if sameMark(local, base) {
		return "pull"
	}
	if sameMark(remote, base) {
		return "push"
	}
	return "conflict"
}
func remotePath(s string) string { return filepath.Clean(strings.ReplaceAll(s, "\\", "/")) }
func (a *App) comparePlayback(ctx context.Context, r *syncRecord, request syncRequest) error {
	q := r.Query
	addr, token := a.syncCredentials(q.Server)
	if token == "" || r.Account != playbackID(addr, token) {
		return errors.New("Connection changed. Review and recreate the mapping.")
	}
	q.series = map[string]string{}
	if q.Server == "Plex" && r.Machine == "" {
		if info, e := (libraryQuery{Server: "Plex"}).lookup(ctx, addr, token); e == nil {
			r.Machine = info.Machine
		}
	}
	var all []remoteItem
	files := a.syncFiles(r.Local)
	var base string
	for {
		page, e := q.lookup(ctx, addr, token)
		if e != nil {
			return e
		}
		base = page.Base
		all = append(all, page.Items...)
		if page.Next == 0 {
			break
		}
		q.Offset = page.Next
	}
	for i, v := range all {
		if v.parent != "" {
			all[i].meta.episode(q.series[v.parent], v.meta.season, v.meta.number)
		}
	}
	matched, err := matchMedia(r, files, all, request)
	if err != nil {
		return err
	}
	if r.Review == nil {
		for k, l := range r.Links {
			l.Show = ""
			l.Item = ""
			r.Links[k] = l
		}
		for _, f := range files {
			if _, ok := matched[f.linkKey()]; ok {
				l := r.Links[f.linkKey()]
				l.Show = f.Show
				l.Item = f.Item
				r.Links[f.linkKey()] = l
			}
		}
	}
	if r.Review != nil {
		r.Matched = len(matched)
		r.Skipped = len(files) - len(matched)
		return nil
	}
	for _, f := range files {
		if ctx.Err() != nil {
			return errors.New("Sync timed out")
		}
		path := remotePath(f.Path)
		item, ok := matched[f.linkKey()]
		if !ok {
			r.Skipped++
			continue
		}
		r.Matched++
		k := playbackID(f.Show, f.Item, f.Revision, item.ID)
		old, known := r.Known[k]
		remote := playbackMark{item.Played, int64(item.Seconds * 1000)}
		local := f.State
		action := direction(local, remote, old, known)
		if r.Blocked[k] && action != "same" {
			action = "conflict"
		}
		if action == "conflict" {
			id := playbackID(k, fmt.Sprint(local), fmt.Sprint(remote))
			if request.Op == "resolve" && request.Conflict == id && (request.Choice == "pull" || request.Choice == "push") {
				action = request.Choice
			} else {
				r.Conflicts = append(r.Conflicts, syncProblem{id, path, local, remote})
				continue
			}
		}
		switch action {
		case "pull":
			if err := a.importPlayback(f, remote); err != nil {
				return err
			}
			r.Imported++
			a.syncWorker.dirty.Store(true)
		case "push":
			if r.Blocked == nil {
				r.Blocked = map[string]bool{}
			}
			r.Blocked[k] = true
			if err := writePlayback(ctx, base, token, q, item, local); err != nil {
				return err
			}
			// Require a fresh read before accepting a write as the new baseline.
			verify := r.Query
			verify.Offset = item.page
			page, e := verify.lookup(ctx, addr, token)
			if e != nil {
				return e
			}
			confirmed := false
			for _, v := range page.Items {
				if v.ID == item.ID && v.Path == item.Path && sameMark(local, playbackMark{v.Played, int64(v.Seconds * 1000)}) {
					confirmed = true
					break
				}
			}
			if !confirmed {
				r.Error = "Some changes were not retained. Check permissions and resume support."
				r.Conflicts = append(r.Conflicts, syncProblem{playbackID(k, fmt.Sprint(local), fmt.Sprint(remote)), path, local, remote})
				continue
			}
			r.Exported++
			remote = local
		}
		l := r.Links[f.linkKey()]
		if action == "pull" {
			l.Origin = q.Server
		} else if action == "push" {
			l.Origin = "Local"
		}
		r.Links[f.linkKey()] = l
		delete(r.Blocked, k)
		r.Known[k] = remote
	}
	return nil
}
func writePlayback(ctx context.Context, base, token string, q libraryQuery, item remoteItem, want playbackMark) error {
	if !indexID.MatchString(item.ID) || want.MS < 0 {
		return errors.New("Invalid playback item")
	}
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	send := func(method, path string, body []byte) error {
		req, e := http.NewRequestWithContext(ctx, method, base+path, bytes.NewReader(body))
		if e != nil {
			return errors.New("Invalid server URL")
		}
		if q.Server == "Plex" {
			req.Header.Set("X-Plex-Token", token)
			req.Header.Set("X-Plex-Client-Identifier", "podarr-playback")
		} else {
			req.Header.Set("X-Emby-Token", token)
			req.Header.Set("Content-Type", "application/json")
		}
		res, e := client.Do(req)
		if e != nil {
			return errors.New("Playback write failed")
		}
		defer res.Body.Close()
		io.Copy(io.Discard, io.LimitReader(res.Body, 65536))
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			return fmt.Errorf("%s refused playback update (HTTP %d)", q.Server, res.StatusCode)
		}
		return nil
	}
	if q.Server == "Jellyfin" {
		if !indexID.MatchString(q.User) {
			return errors.New("Invalid Jellyfin user")
		}
		body, _ := json.Marshal(map[string]any{"ItemId": item.ID, "Played": want.Played, "PlaybackPositionTicks": want.MS * 10000})
		return send("POST", "/UserItems/"+item.ID+"/UserData?userId="+q.User, body)
	}
	args := url.Values{"key": {item.ID}, "identifier": {"com.plexapp.plugins.library"}}
	if item.Played != want.Played {
		op := "unscrobble"
		if want.Played {
			op = "scrobble"
		}
		if e := send("GET", "/:/"+op+"?"+args.Encode(), nil); e != nil {
			return e
		}
		if want.MS == 0 {
			return nil
		}
	}
	args.Set("time", fmt.Sprint(want.MS))
	args.Set("state", "stopped")
	return send("GET", "/:/progress?"+args.Encode(), nil)
}
func (a *App) syncCredentials(server string) (string, string) {
	var cfg connectionConfig
	data, e := os.ReadFile(filepath.Join(a.data, "connect.json"))
	if e != nil || json.Unmarshal(data, &cfg) != nil {
		return "", ""
	}
	if server == "Plex" {
		return cfg.Plex, cfg.PlexToken
	}
	return cfg.Jellyfin, cfg.JellyfinToken
}
func (v Episode) syncMark() playbackMark { return playbackMark{v.Played, int64(v.Position * 1000)} }
func (a *App) syncFiles(root string) []playbackFile {
	a.Lock()
	defer a.Unlock()
	var files []playbackFile
	for _, c := range a.channels {
		base := c.Base
		if base == "" {
			base = a.prefs.library(c.Kind).Root
		}
		if base != root {
			continue
		}
		for _, v := range c.Episodes {
			if v.Status == "Downloaded" && filepath.IsLocal(v.File) {
				meta := mediaIdentity{Title: v.Title, Seconds: v.PlayLength}
				meta.podcast(c.Source, v.ID)
				if len(v.Date) >= 4 {
					if _, e := strconv.Atoi(v.Date[:4]); e == nil {
						meta.Year = v.Date[:4]
					}
				}
				if meta.Seconds == 0 {
					for _, part := range strings.Split(v.Duration, ":") {
						n, _ := strconv.Atoi(part)
						meta.Seconds = meta.Seconds*60 + float64(n)
					}
				}
				files = append(files, playbackFile{meta, c.ID, v.ID, fmt.Sprint(v.Managed, "/", v.Size), v.File, v.syncMark()})
			}
		}
	}
	return files
}
func (a *App) importPlayback(f playbackFile, m playbackMark) error {
	a.Lock()
	defer a.Unlock()
	c := a.find(f.Show)
	if c != nil {
		v := c.episode(f.Item)
		if v != nil && v.Status == "Downloaded" && v.File == f.Path && fmt.Sprint(v.Managed, "/", v.Size) == f.Revision && v.syncMark() == f.State {
			old := *v
			v.Played = m.Played
			v.Position = float64(m.MS) / 1000
			v.RemotePlayed = m.Played
			v.LastPlayed = time.Now().Unix()
			if err := a.saveProgress(c, v); err != nil {
				*v = old
				return err
			}
			return nil
		}
	}
	return errors.New("Playback or file changed. Refresh and retry.")
}
