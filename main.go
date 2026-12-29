package main

import (
	"context"

	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"mime"
	_ "modernc.org/sqlite"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed arr-ui.css arr-ui.js app.css library.js startup.js desk.js settings.js enhance.js
var assets embed.FS

//go:embed index.html
var page []byte

type App struct {
	ytGate                           ytAccess
	youtubeLast                      time.Time
	tags                             tagProgress
	plexSessions                     map[string]plexLogin
	arr                              arrQueue
	adds                             addQueue
	access                           webAccess
	syncWorker                       playbackWorker
	unsaved                          bool
	maintenanceLock                  sync.Mutex
	covers                           chan string
	pollStart, lastPoll, lastCleanup time.Time
	data                             string
	stops                            map[string]context.CancelFunc

	prefs Settings
	sync.Mutex
	db       *sql.DB
	hashes   map[string][32]byte
	channels []Channel
	media    *os.Root
}

func (a *App) find(id string) *Channel {
	for i := range a.channels {
		if a.channels[i].ID == id {
			return &a.channels[i]
		}
	}
	return nil
}
func (c *Channel) episode(id string) *Episode {
	for i := range c.Episodes {
		if c.Episodes[i].ID == id {
			return &c.Episodes[i]
		}
	}
	return nil
}

var invalid = regexp.MustCompile(`[^\pL\pN ._-]+`)

func safe(s string) string {
	r := []rune(invalid.ReplaceAllString(s, " "))
	return strings.Trim(string(r[:min(len(r), 48)]), " .")
}
func (v *Episode) queue() {
	v.ResumePending = false
	v.Hold = false
	v.Skipped = false
	v.Stop = false
	v.Rate = 0
	v.RetryAt = 0
	v.Attempts = 0
	v.Status = "Queued"
	v.Queued = time.Now().UnixNano()
	v.Error = ""
	v.Received = 0
}
func dest(c *Channel, v Episode) string {
	return filepath.Join(c.Folder, safe(v.Title)+" ["+v.ID+"]."+v.Ext)
}
func (a *App) scan(c *Channel) error {
	root, err := a.channelRoot(c.Base)
	if err != nil {
		return err
	}
	defer root.Close()
	for i := range c.Episodes {
		v := &c.Episodes[i]
		if v.File == "" && c.Base == "" {
			candidate := dest(c, *v)
			if _, err := root.Stat(candidate); err == nil {
				v.File = candidate
			}
		}
		if v.File == "" || v.Status == "Processing" || v.Status == "Downloading" {
			continue
		}
		info, e := root.Stat(v.File)
		if e != nil && !os.IsNotExist(e) {
			return e
		}
		if (os.IsNotExist(e) || e == nil && (!info.Mode().IsRegular() || info.Size() == 0)) && v.Status == "Downloaded" {
			v.Status = "Missing"
			v.Size = 0
			v.Rate = 0
			v.Skipped = false
			v.Managed = 0
			v.Received = 0
		}
		if e == nil && info.Mode().IsRegular() && info.Size() > 0 {
			v.Status = "Downloaded"
			if v.Managed != 0 && !v.matches(info) {
				v.Managed = 0
				v.SidecarKey = ""
			}
			v.Size = info.Size()
			v.Received = v.Size
		}
	}
	return nil
}
func (a *App) assignFolder(c *Channel) error {
	custom := c.Folder
	c.Folder = filepath.Join(c.Kind, safe(c.Title)+" ["+c.ID+"]")
	lib := a.prefs.library(c.Kind)
	if lib.Root != "" {
		base, rel, e := a.splitRoot(lib.Root)
		if e != nil {
			return e
		}
		c.Base = base
		c.Keep = lib.Keep
		c.Folder = filepath.Join(rel, formatted(lib.Folder, c, nil))
		if custom != "" {
			c.Folder = filepath.Join(rel, custom)
		}
		for _, other := range a.channels {
			if other.ID != c.ID && other.Base == base && strings.EqualFold(other.Folder, c.Folder) {
				if custom != "" {
					return errors.New("Folder already used by another podcast")
				}
				c.Folder += " [" + c.ID + "]"
				break
			}
		}
	}
	return nil
}
func (a *App) merge(c Channel, monitor bool) error {
	old := a.find(c.ID)
	if old == nil {
		c.Added = time.Now().UnixNano()
		c.Refreshed = time.Now().Unix()
		if err := a.assignFolder(&c); err != nil {
			return err
		}
		c.Monitor = monitor
		a.channels = append(a.channels, c)
		old = a.find(c.ID)
		if c.InitialScan != "" {
			old.Refreshed = 0
			return nil
		}
	} else {
		if old.InitialScan != "" {
			old.InitialScan = ""
			old.Episodes = c.Episodes
			old.Source = c.Source
		}
		known := map[string]bool{}
		for i := range old.Episodes {
			v := &old.Episodes[i]
			known[v.ID] = true
		}
		held := a.heldVideos(old)
		var added []Episode
		for _, v := range c.Episodes {
			if known[v.ID] {
				continue
			}
			if old.Monitor && old.Policy == "" && !held[v.URL] && eligible(old, v, 0) {
				v.queue()
			}
			v.Arrival = true
			added = append(added, v)
		}
		fresh := map[string]Episode{}
		for _, v := range c.Episodes {
			fresh[v.ID] = v
		}
		for i := range old.Episodes {
			v := &old.Episodes[i]
			if f, ok := fresh[v.ID]; ok && v.Status != "Downloading" {
				v.Description, v.Type, v.Transcript, v.Chapters = f.Description, f.Type, f.Transcript, f.Chapters
				v.Season, v.Episode, v.Date, v.Duration = f.Season, f.Episode, f.Date, f.Duration
				v.Art = f.Art
				v.URL = f.URL
				v.Title = f.Title
				v.Ext = f.Ext
			}
		}
		old.Episodes = append(added, old.Episodes...)
		old.Author, old.Description = c.Author, c.Description
		if c.VideoBanner != "" {
			old.VideoBanner = c.VideoBanner
		}
		old.Title = c.Title
		old.RedirectHost = c.RedirectHost
		old.Refreshed = time.Now().Unix()
		old.RefreshFailed = false
		old.Language = c.Language
		if c.Art != "" {
			old.Art = c.Art
		}
	}
	a.scan(old)
	if a.covers != nil && !a.prefs.HideArt {
		select {
		case a.covers <- old.ID:
		default:
		}
	}
	applyRules(old, a.heldVideos(old))
	return nil
}
func (a *App) next(kind string) (string, Episode) {
	a.Lock()
	defer a.Unlock()
	if a.unsaved && a.save() != nil {
		return "", Episode{}
	}
	if switching.Load() || a.syncWorker.until.Load() > time.Now().Unix() || a.prefs.Pause || !a.prefs.inWindow(time.Now().Hour()) {
		return "", Episode{}
	}
	show, best := a.pickEpisode(kind, false)
	if best == nil {
		return "", Episode{}
	}
	before := *best
	best.Error = ""
	best.Status = "Downloading"
	best.Stage = ""
	best.Received = 0
	best.Size = 0
	target := *best
	best.Conversion = ""
	if kind == "Audio" && best.Quality > 0 && a.prefs.Convert == "" {
		best.Conversion = "mp3"
		target.Ext = "mp3"
	}
	if kind == "Audio" && a.prefs.Convert != "" {
		target.Ext = a.prefs.Convert
		best.Conversion = target.Ext
	}
	best.File = a.chooseFile(show, target)
	best.ManagedFolder = ""
	best.SidecarKey = ""
	if a.save() != nil {
		*best = before
		return "", Episode{}
	}
	job := *best
	if kind == "Audio" && job.Conversion == "" && (job.Ext == "mp3" || job.Ext == "m4a") {
		job.Conversion = "copy-" + job.Ext
	}
	if kind == "Audio" && job.Episode <= 0 && job.Conversion != "" {
		for i := range show.Episodes {
			if &show.Episodes[i] == best {
				job.Episode = len(show.Episodes) - i
				break
			}
		}
	}
	return show.ID, job
}
func (a *App) download(id string, v Episode) error {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Hour)
	defer cancel()
	a.Lock()
	base := a.find(id).Base
	show := a.find(id)
	covers := []string{show.CustomArt, show.Art, show.DirectoryArt, episodeArt(v)}
	title, author := a.find(id).Title, a.find(id).Author
	opts := a.prefs
	if a.stops == nil {
		a.stops = map[string]context.CancelFunc{}
	}
	a.stops[id+v.ID] = cancel
	if a.find(id).episode(v.ID).Stop {
		cancel()
	}
	height := opts.videoHeight(show, v)
	if show.Kind != "Video" && v.Quality > 0 {
		opts.Bitrate = v.Quality
	}
	a.Unlock()
	root, err := a.channelRoot(base)
	if err != nil {
		return err
	}
	defer root.Close()
	if filepath.Dir(v.File) == arrStageDir {
		if err := ensureStage(root); err != nil {
			return err
		}
	}
	var body io.Reader
	var length int64
	var videoTotal atomic.Int64
	if v.Provider != "" {
		reader, writer := io.Pipe()
		defer reader.Close()
		go func(video Episode) {
			writer.CloseWithError(streamVideo(ctx, video, writer, height, videoTotal.Store, a.data))
		}(v)
		body = reader
	} else {
		r, e := get(ctx, v.URL)
		if e != nil {
			return e
		}
		defer r.Body.Close()
		typ := strings.ToLower(r.Header.Get("Content-Type"))
		if strings.HasPrefix(typ, "text/") || strings.Contains(typ, "json") || strings.Contains(typ, "xml") {
			return errors.New("publisher did not return media")
		}
		body = r.Body
		length = r.ContentLength
	}
	if opts.SetPermissions {
		var missing []string
		for dir := filepath.Dir(v.File); dir != "." && filepath.IsLocal(dir); dir = filepath.Dir(dir) {
			if _, err := root.Lstat(dir); !os.IsNotExist(err) {
				break
			}
			missing = append(missing, dir)
		}
		for i := len(missing) - 1; i >= 0; i-- {
			if err := root.Mkdir(missing[i], 0755); err == nil {
				a.applyMediaMode(opts, root, missing[i])
			} else if !os.IsExist(err) {
				return err
			}
		}
	}
	if e := root.MkdirAll(filepath.Dir(v.File), 0755); e != nil {
		return e
	}
	tmp := filepath.Join(filepath.Dir(v.File), ".podarr-"+key(id+"|"+v.ID)+".part")
	if opts.Staging {
		if e := root.MkdirAll(".podarr-staging", 0755); e != nil {
			return e
		}
		tmp = filepath.Join(".podarr-staging", filepath.Base(tmp))
	}
	if e := space(root, opts.ReserveMB, length); e != nil {
		return e
	}
	if e := root.Remove(tmp); e != nil && !os.IsNotExist(e) {
		return e
	}
	if v.Conversion != "" {
		if e := root.Remove(tmp + ".encoded"); e != nil && !os.IsNotExist(e) {
			return e
		}
	}
	f, e := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if e != nil {
		return e
	}
	defer root.Remove(tmp)
	start := time.Now()
	last := start
	var prev int64
	opts.LimitKB = peakLimit(opts.LimitKB, opts.PeakRate, opts.PeakStart, opts.PeakEnd, start.Hour())
	body = &controlled{body, ctx, start, opts, root, 0, 0}
	n, e := io.Copy(counter{f, func(n int) {
		v.Received += int64(n)
		if time.Since(last) > time.Second {
			a.Lock()
			ep := a.find(id).episode(v.ID)
			ep.Rate = int64(float64(v.Received-prev) / time.Since(last).Seconds())
			prev = v.Received
			ep.Received = v.Received
			if length > 0 {
				ep.Size = length
			} else if v.Provider != "" {
				ep.Size = videoTotal.Load()
			}
			a.Unlock()
			last = time.Now()
		}
	}}, body)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if length > 0 && n != length {
		return errors.New("incomplete download")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if n == 0 {
		return errors.New("empty download")
	}
	a.Lock()
	ep := a.find(id).episode(v.ID)
	ep.Rate = 0
	ep.Received = n
	ep.Stage = "Organizing"
	if v.Conversion != "" {
		ep.Stage = "Converting"
	}
	a.Unlock()
	if v.Conversion != "" {
		var cover []byte
		if opts.EmbedArt && v.Conversion != "aac" {
			artCtx, stop := context.WithTimeout(ctx, 12*time.Second)
			cover = a.artwork(artCtx, id, covers)
			stop()
		}
		err := encodeAudio(ctx, root, tmp, v.Conversion, v, title, author, opts.ReserveMB, opts.Bitrate, cover)
		if err != nil && len(cover) > 0 && ctx.Err() == nil {
			err = encodeAudio(ctx, root, tmp, v.Conversion, v, title, author, opts.ReserveMB, opts.Bitrate, nil)
		}
		if err != nil && strings.HasPrefix(v.Conversion, "copy-") && ctx.Err() == nil {
			log.Printf("Keeping original audio after tagging failed: %v", err)
			return root.Link(tmp, v.File)
		}
		return err
	}
	return root.Link(tmp, v.File)
}

type counter struct {
	w        io.Writer
	progress func(int)
}

func (c counter) Write(b []byte) (int, error) { n, e := c.w.Write(b); c.progress(n); return n, e }
func (a *App) worker(kind string) {
	for {
		id, v := a.next(kind)
		if id == "" {
			time.Sleep(time.Second)
			continue
		}
		go a.transfer(id, v)
	}
}
func (a *App) transfer(id string, v Episode) {
	started := time.Now()
	a.Lock()
	show := a.find(id)
	target := v.File
	if show != nil && show.Kind == "Video" {
		if stage := a.arr.stagePath(target); stage != "" {
			v.File = stage
		}
	}
	a.Unlock()
	err := a.download(id, v)
	a.finishTransfer(id, v, started, err)
}
func (a *App) finishTransfer(id string, v Episode, started time.Time, err error) {
	a.Lock()
	if v.Provider == "YouTube" {
		a.youtubeLast = time.Now()
	}
	ep := a.find(id).episode(v.ID)
	delete(a.stops, id+v.ID)
	ep.Rate = 0
	ep.Stage = ""
	if err != nil && ep.Stop && ep.ResumePending {
		ep.queue()
	} else if err != nil && ep.Stop {
		ep.Status = "Available"
		ep.Skipped = true
		if ep.Hold {
			ep.Status = "Paused"
			ep.Hold = false
		}
		ep.Stop = false
		ep.Error = ""
	} else if errors.Is(err, ytBlocked) || errors.Is(err, ytInvalid) {
		a.ytGate.hold(a.data, strings.TrimPrefix(v.URL, ytPrefix))
		ep.Status = "Queued"
		ep.Error = err.Error()
	} else if err != nil && ep.Attempts < a.prefs.Retries {
		ep.Attempts++
		ep.RetryAt = time.Now().Unix() + (30 << (ep.Attempts - 1))
		ep.Status = "Queued"
		ep.Error = err.Error()
	} else if err != nil {
		ep.Status = "Failed"
		ep.Error = err.Error()
	} else {
		a.syncWorker.dirty.Store(true)
		ep.Status = "Downloaded"
		ep.Error = ""
		ep.RetryAt = 0
		ep.Stop = false
		ep.Hold = false
		ep.ResumePending = false
		source := ep.File
		if strings.HasPrefix(filepath.Base(v.File), ".arr-incoming-") && v.File != ep.File {
			source = v.File
			ep.Status = "Processing"
		}
		if r, e := a.channelRoot(a.find(id).Base); e == nil {
			a.applyMediaMode(a.prefs, r, source)
			if a.prefs.Sidecars && ep.Status == "Downloaded" {
				sidecar(r, a.find(id), ep)
			}
			f, e := r.Lstat(source)
			r.Close()
			if e == nil {
				ep.DownloadSeconds = max(int64(1), int64(time.Since(started).Seconds()))
				ep.Managed = f.ModTime().UnixNano()
				ep.Size = f.Size()
				ep.Received = f.Size()
			}
		}
		if ep.Status == "Processing" {
			c := a.find(id)
			base := c.Base
			if base == "" {
				base = a.media.Name()
			}
			a.arr.enqueueDownload(arrItem{c.ID, ep.ID, c.Title + " · " + ep.Title, base, v.File, ep.Size, ep.Managed}, ep.File)
		} else {
			a.prune(a.find(id))
		}
	}
	message := ep.Status + " " + ep.Error
	if ep.Status == "Downloaded" && ep.DownloadSeconds > 0 {
		message = fmt.Sprintf("Downloaded · %s · %.2f MiB/s · %.2f MiB", time.Duration(ep.DownloadSeconds)*time.Second, float64(ep.Size)/1048576/float64(ep.DownloadSeconds), float64(ep.Size)/1048576)
	}
	a.event(a.find(id).Title+" · "+v.Title, message)
	if ep.Status == "Downloaded" || ep.Status == "Failed" {
		go a.notifyMedia(a.find(id).Title+" · "+v.Title, ep.Status, a.find(id).Kind)
	}
	a.save()
	a.Unlock()
}
func (a *App) refresh(ctx context.Context, id string) error {
	a.Lock()
	c := a.find(id)
	if c == nil {
		a.Unlock()
		return errors.New("unknown podcast")
	}
	a.scan(c)
	if err := a.save(); err != nil {
		a.Unlock()
		return err
	}
	raw, kind, title := c.Source, c.Kind, c.Title
	initial := c.InitialScan
	if initial != "" && initial != "failed" {
		a.Unlock()
		return errors.New("Already refreshing metadata")
	}
	a.Unlock()
	next, e := feed(ctx, raw, kind)
	if e != nil {
		a.Lock()
		if ch := a.find(id); ch != nil {
			ch.RefreshFailed = true
			a.save()
		}
		a.Unlock()
		a.event(title, "Refresh failed")
		return e
	}
	a.Lock()
	defer a.Unlock()
	if current := a.find(id); current != nil && current.InitialScan == initial {
		next.ID = id
		a.merge(next, false)
		a.event(title, "Refreshed")
		return a.save()
	}
	return nil
}
func (a *App) poll() {
	a.Lock()
	a.pollStart = time.Now()
	a.Unlock()
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for now := range tick.C {
		a.maintenance(now)
		a.Lock()
		if now.Sub(a.pollStart) < time.Duration(a.prefs.Minutes)*time.Minute {
			a.Unlock()
			continue
		}
		a.pollStart = now
		a.lastPoll = now
		var ids []string
		for _, c := range a.channels {
			ids = append(ids, c.ID)
		}
		a.Unlock()
		for _, id := range ids {
			if e := a.refresh(context.Background(), id); e != nil {
				log.Print(e)
			}
		}
	}
}

type command struct {
	Transcoder                             arrCommand
	AutoKind                               bool
	CollectionID                           int64
	Background                             bool
	Sync                                   syncRequest
	RemoteImport                           bool
	Server                                 serverChange
	Index                                  libraryQuery
	Selection                              *renameChoice
	Collection                             string
	Quality                                int
	VideoProfileID                         *string
	DisplayTitle, CustomArt                string
	Customize, MonitorOnly, KeepMonitoring bool
	PlayLength                             float64
	Artwork                                string
	SeasonMode                             string
	Policy, Criterion, Tags, Exclude       string
	Position                               float64
	IDs                                    []string

	Settings                                                  Settings
	prefs                                                     Settings
	Genre                                                     string
	Keep                                                      int
	Action, ID, Episode, URL, Kind, Query, Country, Directory string
	Monitor                                                   bool
}

func (a *App) api(w http.ResponseWriter, r *http.Request) {
	var input struct {
		command
		Monitor *bool
	}
	fail := func(s string) { http.Error(w, s, 400) }
	typ, _, parseErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if r.Method != "POST" || parseErr != nil || typ != "application/json" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&input) != nil {
		fail("invalid request")
		return
	}
	q := input.command
	if input.Monitor != nil {
		q.Monitor = *input.Monitor
	}
	w.Header().Set("Content-Type", "application/json")
	out := json.NewEncoder(w)
	switch q.Action {
	case "audioTags", "repairAudioTags":
		out.Encode(a.tagStatus(q.Action == "repairAudioTags"))
		return
	case "youtubeStatus", "youtubeTest":
		out.Encode(a.ytGate.status(r.Context(), a.data, q.Action == "youtubeTest"))
		return
	case "transcoder":
		a.arrAction(w, r, q.Transcoder)
		return
	case "add-status":
		out.Encode(a.adds.status(q.ID))
		return
	case "material", "recoverArt":
		a.material(r.Context(), q, out, fail)
		return
	case "playbackSync":
		switch q.Sync.Op {
		case "overview", "capacity", "audit", "timer", "cache", "clearCache", "reports", "folders", "restoreSnapshot":
			result, err := a.hub(r.Context(), q.Sync)
			if err != nil {
				fail(err.Error())
				return
			}
			out.Encode(result)
			return
		}
		result, err := a.managePlayback(r.Context(), q.Sync)
		if err != nil {
			fail(err.Error())
			return
		}
		out.Encode(result)
		return
	case "mediaIndex":
		var cfg connectionConfig
		raw, _ := os.ReadFile(filepath.Join(a.data, "connect.json"))
		if json.Unmarshal(raw, &cfg) != nil {
			fail("configure a media server first")
			return
		}
		addr, key := cfg.Plex, cfg.PlexToken
		if q.Index.Server == "Jellyfin" {
			addr, key = cfg.Jellyfin, cfg.JellyfinToken
		}
		result, err := q.Index.lookup(r.Context(), addr, key)
		if err != nil {
			fail(err.Error())
			return
		}
		out.Encode(result)
		return
	case "plexStart", "plexPoll", "plexLibraries":
		var result any
		var err error
		if q.Action == "plexLibraries" {
			result, err = a.plexChoices(r.Context(), q.Server.Session, q.Server.Address)
		} else {
			result, err = a.plexAuth(r.Context(), q.Action == "plexStart", q.Server.Session)
		}
		if err != nil {
			fail(err.Error())
			return
		}
		out.Encode(result)
		return
	case "mediaServer":
		cfg, err := a.mediaServer(q.Server)
		if err != nil {
			fail(err.Error())
			return
		}
		if q.Server.Operation == "test" {
			out.Encode(a.checkPodcastConnections(r.Context(), cfg))
			return
		}
		out.Encode(true)
		return
	case "linkState":
		var cfg connectionConfig
		raw, _ := os.ReadFile(filepath.Join(a.data, "connect.json"))
		if json.Unmarshal(raw, &cfg) != nil {
			cfg = connectionConfig{}
		}
		var hasKey bool
		a.db.QueryRow("SELECT EXISTS(SELECT 1 FROM access_keys WHERE scope='api' AND token!='')").Scan(&hasKey)
		out.Encode(map[string]any{"Plex": cfg.Plex != "" && cfg.PlexToken != "", "Jellyfin": cfg.Jellyfin != "" && cfg.JellyfinToken != "", "API": hasKey,
			"Webhooks": cfg.hookLabels(), "PlexURL": publicAddress(cfg.Plex), "JellyfinURL": publicAddress(cfg.Jellyfin), "Section": cfg.PlexSection, "Audio": cfg.PlexAudioSection, "Video": cfg.PlexVideoSection})
		return
	case "connections":
		out.Encode(a.testConnections(r.Context()))
		return
	case "maintenance":
		if err := a.maintenance(time.Now()); err != nil {
			fail(err.Error())
			return
		}
		out.Encode(true)
		return
	case "updateProgress", "updateSource", "saveSource", "checkUpdates", "installBuild":
		result, e := a.releaseFeed(r.Context(), q.Action, q.ID)
		if e != nil {
			fail(e.Error())
			return
		}
		out.Encode(result)
		return
	case "firstVisit":
		a.Lock()
		empty := len(a.channels) == 0
		a.Unlock()
		if !empty {
			out.Encode(false)
			return
		}
		if _, err := a.db.Exec("CREATE TABLE IF NOT EXISTS onboarding(id INTEGER PRIMARY KEY)"); err != nil {
			fail(err.Error())
			return
		}
		result, err := a.db.Exec("INSERT OR IGNORE INTO onboarding SELECT 1 WHERE NOT EXISTS(SELECT 1 FROM settings WHERE id=1)")
		if err != nil {
			fail(err.Error())
			return
		}
		rows, _ := result.RowsAffected()
		out.Encode(rows == 1)
		return
	case "versions":
		out.Encode(toolVersions())
		return
	case "settings", "saveSettings":
		if q.Action == "saveSettings" {
			if e := a.saveSettings(q.Settings); e != nil {
				fail(e.Error())
				return
			}
		}
		a.Lock()
		cfg := a.prefs
		a.Unlock()
		out.Encode(cfg)
		return
	case "defaults":
		out.Encode(a.defaults())
		return
	case "naming":
		l := q.Settings.library(q.Kind)
		if e := checkSeason(l); e != nil {
			fail(e.Error())
			return
		}
		if e := checkPattern(l.Folder, true); e != nil {
			fail(e.Error())
			return
		}
		if e := checkPattern(l.File, false); e != nil {
			fail(e.Error())
			return
		}
		c := Channel{ID: "6734ef571b2d012ce5b20000", Title: "The North Sea", Kind: q.Kind}
		c.Folder = formatted(l.Folder, &c, nil)
		v := Episode{ID: "ef075f72279bfa092d24ac10", Title: "The lighthouse", Date: "2026-03-17", Season: 2, Episode: 7, Ext: "mp3"}
		if q.Kind == "Video" {
			v.Ext = "mp4"
		}
		out.Encode(filepath.Join(l.Root, namedFile(l, &c, v)))
		return
	case "search":
		a.Lock()
		q.prefs = a.prefs
		a.Unlock()
		hits, err := discover(r.Context(), q)
		if err != nil {
			fail(err.Error())
			return
		}
		if q.Directory == "Charts" {
			if err := a.chartMovement(q, hits); err != nil {
				log.Print(err)
			}
		}
		out.Encode(hits)
		return
	case "suggestFolder":
		a.Lock()
		lib := a.prefs.library(q.Kind)
		a.Unlock()
		out.Encode(formatted(lib.Folder, &Channel{ID: key(q.URL + "|" + q.Kind), Title: q.Query, Kind: q.Kind}, nil))
		return
	case "summary", "inspect", "preview", "add", "samples":
		if q.Kind != "Audio" && q.Kind != "Video" {
			fail("choose a library")
			return
		}
		var roots map[string]string
		run := func(ctx context.Context, token string) (Channel, error) {
			q := q
			if q.Action != "add" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 35*time.Second)
				defer cancel()
			}
			c, e := feedWithDetection(ctx, q.URL, q.Kind, token != "" && q.AutoKind)
			if e != nil {
				return c, e
			}
			if q.Action == "samples" || q.Action == "inspect" {
				return c, nil
			}
			a.Lock()
			defer a.Unlock()
			if roots != nil && roots[c.Kind] != a.prefs.library(c.Kind).Root {
				return c, errors.New("Library folder changed. Add again.")
			}
			if token != "" {
				for _, pending := range a.channels {
					if pending.InitialScan != token {
						continue
					}
					for _, other := range a.channels {
						if other.ID != pending.ID && other.Kind == c.Kind && feedKey(other.Source) == feedKey(c.Source) {
							return c, errors.New("Podcast already exists")
						}
					}
					c.ID = pending.ID
					if pending.Kind != c.Kind {
						pending.Kind = c.Kind
						pending.Folder, pending.Base, pending.Keep = "", "", 0
						pending.Title = c.Title
						if err := a.assignFolder(&pending); err != nil {
							return c, err
						}
						*a.find(c.ID) = pending
					}
					if err := a.merge(c, false); err != nil {
						return c, err
					}
					return c, a.save()
				}
				return c, errors.New("Library entry removed")
			}
			for _, existing := range a.channels {
				if existing.Kind == q.Kind && feedKey(existing.Source) == feedKey(c.Source) {
					c.ID = existing.ID
					break
				}
			}
			if q.Action == "summary" {
				c.Episodes = nil
				return c, nil
			}
			if q.Action == "add" {
				if q.SeasonMode != "" && q.SeasonMode != "on" && q.SeasonMode != "off" {
					return c, errors.New("Invalid season folder setting")
				}
				if strings.HasPrefix(q.Artwork, "https://") && len(q.Artwork) <= 4096 {
					c.DirectoryArt = q.Artwork
				}
				c.SeasonMode = q.SeasonMode
				if a.find(c.ID) == nil {
					lib := a.prefs.library(q.Kind)
					if input.Monitor == nil {
						q.Monitor = lib.Monitor
					}
					if e := c.addPolicy(q, lib); e != nil {
						return c, e
					}
					if e := a.merge(c, c.Monitor); e != nil {
						return c, e
					}
					if err := a.save(); err != nil {
						a.channels = a.channels[:len(a.channels)-1]
						return c, errors.New(saveWarning)
					}
				}
			}
			return c, nil
		}
		if q.Action == "add" && q.Background {
			if _, canonical := videoSource(q.URL); canonical != "" {
				q.URL = canonical
			}
			a.Lock()
			roots = map[string]string{"Audio": a.prefs.Audio.Root, "Video": a.prefs.Video.Root}
			a.Unlock()

			prepare := func(token string) (string, error) {
				a.Lock()
				defer a.Unlock()
				for _, other := range a.channels {
					if other.Kind == q.Kind && (feedKey(other.Source) == feedKey(q.URL) || q.CollectionID > 0 && q.CollectionID == other.CollectionID) {
						return "", errors.New("Podcast already exists")
					}
				}
				if q.SeasonMode != "" && q.SeasonMode != "on" && q.SeasonMode != "off" {
					return "", errors.New("Invalid season folder setting")
				}
				if !strings.HasPrefix(q.URL, "https://") && !strings.HasPrefix(q.URL, "http://") {
					return "", errors.New("Invalid feed URL")
				}
				seed := Channel{CollectionID: q.CollectionID, ID: key(q.URL + "|" + q.Kind), Title: strings.TrimSpace(q.Query), Source: q.URL, Kind: q.Kind, SeasonMode: q.SeasonMode, InitialScan: token, Episodes: []Episode{}}
				if a.find(seed.ID) != nil {
					return "", errors.New("Podcast already exists")
				}
				if seed.Title == "" {
					seed.Title = q.Kind + " podcast " + seed.ID
				}
				if strings.HasPrefix(q.Artwork, "https://") && len(q.Artwork) <= 4096 {
					seed.DirectoryArt = q.Artwork
					seed.Art = q.Artwork
				}
				lib := a.prefs.library(q.Kind)
				if input.Monitor == nil {
					q.Monitor = lib.Monitor
				}
				if err := seed.addPolicy(q, lib); err != nil {
					return "", err
				}
				if err := a.merge(seed, seed.Monitor); err != nil {
					return "", err
				}
				if err := a.save(); err != nil {
					a.channels = a.channels[:len(a.channels)-1]
					return "", errors.New(saveWarning)
				}
				return seed.ID, nil
			}
			job, err := a.adds.submit("add:"+q.Kind+":"+feedKey(q.URL), prepare, func(token string) (Channel, error) {
				item, err := run(context.Background(), token)
				if err != nil {
					a.markScanFailed(token)
				}
				return item, err
			})
			if err != nil {
				fail(err.Error())
				return
			}
			w.WriteHeader(http.StatusAccepted)
			out.Encode(job)
			return
		}
		c, err := run(r.Context(), "")
		if err != nil {
			fail(err.Error())
			return
		}
		if q.Action == "samples" {
			count := len(c.Episodes)
			out.Encode(map[string]any{"count": count, "episodes": c.Episodes[:min(count, 8)], "art": c.Art})
			return
		}
		if q.Action == "inspect" {
			out.Encode(map[string]any{"Language": c.Language, "Count": len(c.Episodes)})
			return
		}
		out.Encode(c)
		return
	case "refresh":
		if e := a.refresh(r.Context(), q.ID); e != nil {
			fail(e.Error())
			return
		}
		out.Encode(true)
		return
	}
	a.Lock()
	defer a.Unlock()
	if q.Action == "transfers" {
		type transfer struct {
			Show, ID, Status, Stage string
			Rate, Received, Size    int64
		}
		var list []transfer
		wait := youtubeWait(a.youtubeLast.Add(youtubeDelay(a.prefs.YouTubeDelay)), time.Now())
		var next *Episode
		if wait != "" {
			next = a.nextYouTube()
		}
		for _, c := range a.channels {
			for i, v := range c.Episodes {
				if v.Status == "Downloading" || v.Status == "Queued" {
					if v.Status == "Queued" && v.Provider == "YouTube" {
						if a.ytGate.paused() {
							v.Stage = ytWait
						} else {
							if wait != "" && next != &c.Episodes[i] {
								v.Stage = "Waiting in line"
							} else {
								v.Stage = wait
							}
						}
					}
					list = append(list, transfer{c.ID, v.ID, v.Status, v.Stage, v.Rate, v.Received, v.Size})
				}
			}
		}
		out.Encode(list)
		return
	}
	if q.Action == "cleanupPreview" {
		opts := a.prefs
		if q.ID == "" && q.Customize {
			opts = q.Settings
			if err := opts.validate(); err != nil {
				fail(err.Error())
				return
			}
		}
		list := []string{}
		for _, ch := range a.channels {
			if q.ID != "" {
				if ch.ID != q.ID {
					continue
				}
				ch.Keep = q.Keep
			}
			list = append(list, a.cleanup(&ch, opts, true)...)
		}
		out.Encode(list)
		return
	}
	if a.unsaved && q.Action != "list" && !a.persist(fail) {
		return
	}
	if a.extras(q, out, fail) {
		return
	}
	if q.Action == "list" {
		for i := range a.channels {
			updateWanted(&a.channels[i])
		}
		list := append([]Channel(nil), a.channels...)
		for i := range list {
			if list[i].Base == "" && a.media != nil {
				list[i].Base = a.media.Name()
			}
			if !a.pollStart.IsZero() {
				list[i].NextCheck = a.pollStart.Add(time.Duration(a.prefs.Minutes) * time.Minute).Unix()
			}
		}
		out.Encode(list)
		return
	}
	c := a.find(q.ID)
	if c == nil {
		fail("unknown podcast")
		return
	}
	switch q.Action {
	case "scan":
		next := *c
		next.Episodes = append([]Episode(nil), c.Episodes...)
		if err := a.scan(&next); err != nil {
			fail(err.Error())
			return
		}
		if _, err := a.organize(&next, "match", ""); err != nil {
			fail(err.Error())
			return
		}
		c.Episodes = next.Episodes
	case "bulk":
		if c.Keep != 0 {
			fail("Choose Keep all downloads first")
			return
		}
		count := 0
		for i := range c.Episodes {
			v := &c.Episodes[i]
			if v.Status == "Available" || v.Status == "Missing" || v.Status == "Failed" {
				v.queue()
				count++
			}
		}
		if !a.persist(fail) {
			return
		}
		out.Encode(count)
		return
	case "retention":
		if q.Keep != 0 && c.Policy != "" {
			fail("Choose Future or Off before limiting retention")
			return
		}
		switch q.Keep {
		case 0, 5, 10, 25, 50:
			c.Keep = q.Keep
		default:
			fail("Invalid retention")
			return
		}
		a.prune(c)
	case "monitor":
		c.Policy = ""
		c.Monitor = q.Monitor
	case "remove":

		for _, v := range c.Episodes {
			if v.Status == "Processing" || v.Status == "Downloading" {
				fail("wait for the active download to finish")
				return
			}
		}
		for i := range a.channels {
			if a.channels[i].ID == q.ID {
				a.db.Exec("DELETE FROM access_keys WHERE scope=?", "feed:"+c.ID)
				a.event(c.Title, "Removed")
				os.Remove(filepath.Join(a.data, "cover-"+key(c.ID)))
				a.channels = append(a.channels[:i], a.channels[i+1:]...)
				break
			}
		}
	case "favorite":
		c.Favorite = !c.Favorite
	case "pin":
		c.Pinned = !c.Pinned
	case "season":
		selected := map[string]bool{}
		for _, id := range q.IDs {
			selected[id] = true
		}
		for i := range c.Episodes {
			ep := &c.Episodes[i]
			if selected[ep.ID] && ep.Season == q.Keep && (ep.Status == "Available" || ep.Status == "Missing" || ep.Status == "Failed") {
				ep.queue()
			}
		}
	case "deleteDownload":
		if err := a.deleteDownload(c, c.episode(q.Episode), q.Query); err != nil {
			fail(err.Error())
			return
		}
	case "download", "cancel":
		v := c.episode(q.Episode)
		if v == nil {
			fail("unknown episode")
			return
		}
		if q.Action == "cancel" {
			if v.Status == "Downloading" {
				v.Stop = true
				v.Hold = false
				v.ResumePending = false
				if stop := a.stops[c.ID+v.ID]; stop != nil {
					stop()
				}
			}
			if v.Status == "Queued" {
				v.Status = "Available"
				v.Skipped = true
			}
		} else if v.Status != "Processing" && v.Status != "Downloaded" && v.Status != "Downloading" && v.Status != "Queued" {
			if q.Quality != 0 {
				valid := c.Kind == "Audio" && (q.Quality == 96 || q.Quality == 128 || q.Quality == 192 || q.Quality == 256) || c.Kind == "Video" && v.Provider != "" && (q.Quality == 360 || q.Quality == 480 || q.Quality == 720 || q.Quality == 1080)
				if !valid {
					fail("Unsupported quality")
					return
				}
			}
			v.Quality = q.Quality
			v.queue()
		}
	default:
		fail("unknown action")
		return
	}
	if !a.persist(fail) {
		return
	}
	out.Encode(true)
}
func (a *App) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Arr-Version", "0.1-0092")
	build := buildRef
	if build == "" {
		build = w.Header().Get("X-Arr-Version")
	}
	w.Header().Set("X-Arr-Build", build)
	switch r.URL.Path {
	case "/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		mode := "disabled"
		if a.access.enabled() {
			mode = "protected"
			if a.access.open.Load() {
				mode = "open"
			}
		}
		fmt.Fprint(w, strings.Replace(strings.Replace(string(page), "__ARR_BUILD__", html.EscapeString(build), 1), "__ACCESS_MODE__", mode, 1))
	case "/arr-ui.css", "/arr-ui.js", "/app.css", "/library.js", "/startup.js", "/desk.js", "/settings.js", "/enhance.js":
		data, err := assets.ReadFile(strings.TrimPrefix(r.URL.Path, "/"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(r.URL.Path, ".css") {
			w.Header().Set("Content-Type", "text/css")
		} else {
			w.Header().Set("Content-Type", "text/javascript")
		}
		w.Write(data)
	case "/api/youtubeSession":
		manageYTSession(w, r, a.data)
	case "/api":
		a.api(w, r)
	case "/folders":
		a.folders(w, r)
	case "/opml":
		a.exportOPML(w, r.URL.Query().Get("kind"))
	case "/art":
		a.Lock()
		var candidates []string
		if c := a.find(r.URL.Query().Get("id")); c != nil {
			if ep := c.episode(r.URL.Query().Get("episode")); ep != nil {
				candidates = append(candidates, ep.Art, episodeArt(*ep))
			}
			candidates = append(candidates, c.CustomArt, c.Art, c.DirectoryArt)
			if len(c.Episodes) > 0 {
				candidates = append(candidates, episodeArt(c.Episodes[0]))
			}
		}
		a.Unlock()
		if len(candidates) == 0 {
			http.NotFound(w, r)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		cacheID := r.URL.Query().Get("id")
		if r.URL.Query().Get("episode") != "" {
			cacheID = ""
		}
		data := a.artwork(ctx, cacheID, candidates)
		if len(data) == 0 {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", http.DetectContentType(data))
		w.Header().Set("Cache-Control", "private, max-age=86400")
		w.Write(data)
	case "/play":
		a.Lock()
		file, base := "", ""
		if c := a.find(r.URL.Query().Get("id")); c != nil {
			if v := c.episode(r.URL.Query().Get("episode")); v != nil && v.Status == "Downloaded" {
				file = v.File
				base = c.Base
			}
		}
		a.Unlock()
		if file == "" {
			http.NotFound(w, r)
			return
		}
		root, e := a.channelRoot(base)
		if e != nil {
			http.NotFound(w, r)
			return
		}
		defer root.Close()
		f, e := root.Open(file)
		if e != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; media-src 'self'")
		http.ServeContent(w, r, file, time.Time{}, f)
	default:
		http.NotFound(w, r)
	}
}
func env(k, d string) string {
	if v := os.Getenv("PODARR_" + k); v != "" {
		return v
	}
	return d
}
func main() {
	launchUpdate(os.Getenv("PODARR_DATA"))
	data, media := env("DATA", "./data"), env("MEDIA", "./media")
	addr, password := env("ADDR", "127.0.0.1:8787"), env("PASSWORD", "")
	if len(os.Args) == 2 && os.Args[1] == "init-dsm" {
		if err := install(os.Getenv("SYNOPKG_PKGVAR")); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "configure-account" {
		if err := configureAccount(data); err != nil {
			log.Fatal(err)
		}
		return
	}
	var login *account
	if os.Getenv("PODARR_DSM") == "1" {
		var err error
		login, err = loadAccount(data)
		if err != nil {
			log.Fatal(err)
		}
	}
	if login == nil && password == "" && !strings.HasPrefix(addr, "127.0.0.1:") {
		log.Fatal("set PODARR_PASSWORD for network access")
	}
	for _, dir := range []string{data, media} {
		if e := os.MkdirAll(dir, 0750); e != nil {
			log.Fatal(e)
		}
	}
	if e := restore(data); e != nil {
		log.Fatal(e)
	}
	db, e := sql.Open("sqlite", filepath.Join(data, "podarr.db"))
	if e != nil {
		log.Fatal(e)
	}
	root, e := os.OpenRoot(media)
	if e != nil {
		log.Fatal(e)
	}
	updateAllowed = deployment() != "Standalone"
	a := &App{db: db, media: root, data: data, covers: make(chan string, 256)}
	a.access.login = login
	a.access.password = password
	a.access.dir = data
	if b, e := os.ReadFile(filepath.Join(data, "web-open.json")); e == nil && string(b) == "true" {
		a.access.open.Store(true)
	}
	if e = a.loadSettings(); e != nil {
		log.Fatal(e)
	}
	if _, err := developmentGuard(db, buildRef); err != nil {
		log.Fatal(err)
	}
	if err := a.loadLibrary(); err != nil {
		log.Fatal(e)
	}
	for i := range a.channels {
		c := &a.channels[i]
		if c.InitialScan != "" {
			c.InitialScan = "failed"
			c.Episodes = []Episode{}
		}

		for j := range c.Episodes {
			v := &c.Episodes[j]
			if v.Status == "Downloading" {
				if v.ResumePending {
					v.queue()
				} else if v.Hold {
					v.Status = "Paused"
				} else if v.Stop {
					v.Status = "Available"
					v.Skipped = true
				} else {
					v.queue()
				}
			}
		}
		a.scan(c)
	}
	a.save()
	if os.Getenv("PODARR_DSM") == "1" {
		startVideoTools(data)
	}
	a.restoreHold()
	a.reporting()
	a.ytGate.restore(data)
	a.startArr(data)
	go a.exportPlex()
	go a.worker("Audio")
	go a.worker("Video")
	go a.playbackLoop()
	go a.poll()
	go a.warmCovers()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if login == nil && password == "" && r.Host != addr && r.Host != strings.Replace(addr, "127.0.0.1", "localhost", 1) {
			http.Error(w, "invalid host", 403)
			return
		}
		if r.URL.Path == "/local/rss" || r.URL.Path == "/local/media" {
			a.local(w, r)
			return
		}
		if a.externalAPI(w, r) {
			return
		}
		if !a.access.authorize(w, r) {
			return
		}
		a.serve(w, r)
	})
	if login != nil {
		startDSM(data, http.NewCrossOriginProtection().Handler(handler))
		return
	}
	fmt.Println("PodArr http://" + addr)
	server := http.Server{Addr: addr, Handler: http.NewCrossOriginProtection().Handler(handler), ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(server.ListenAndServe())
}

// Caller holds the library lock. Both workers share the YouTube delay.
func (a *App) pickEpisode(kind string, preview bool) (*Channel, *Episode) {
	limit := max(1, a.prefs.library(kind).Parallel)
	youtubeBusy := false
	hosts := map[string]int{}
	inFlight := map[[2]string]bool{}
	for _, ch := range a.channels {
		for _, v := range ch.Episodes {
			if v.Status == "Downloading" {
				if v.URL != "" {
					inFlight[[2]string{v.ID, v.URL}] = true
				}
				if v.Provider == "YouTube" {
					youtubeBusy = true
				}
				hosts[sourceHost(v)]++
			}
		}
	}
	var best *Episode
	var show *Channel
	for i := range a.channels {
		c := &a.channels[i]
		if c.Kind != kind {
			continue
		}
		for j := range c.Episodes {
			v := &c.Episodes[j]
			if v.Status == "Downloading" {
				limit--
				if limit <= 0 {
					return nil, nil
				}
			}
			if preview && v.Provider != "YouTube" {
				continue
			}
			if inFlight[[2]string{v.ID, v.URL}] {
				continue
			}
			if v.Provider == "YouTube" && a.ytGate.paused() {
				continue
			}
			if v.Provider == "YouTube" && youtubeDelay(a.prefs.YouTubeDelay) > 0 && (youtubeBusy || !preview && time.Now().Before(a.youtubeLast.Add(youtubeDelay(a.prefs.YouTubeDelay)))) {
				continue
			}
			if v.Status == "Queued" && videoToolError(v.Provider) != nil {
				continue
			}
			if v.Status == "Queued" && v.RetryAt <= time.Now().Unix() && (a.prefs.PerHost == 0 || hosts[sourceHost(*v)] < a.prefs.PerHost) && (best == nil || v.Queued < best.Queued) {
				best = v
				show = c
			}
		}
	}
	return show, best
}
func (a *App) nextYouTube() *Episode {
	if a.prefs.Pause || !a.prefs.inWindow(time.Now().Hour()) || a.ytGate.paused() {
		return nil
	}
	_, audio := a.pickEpisode("Audio", true)
	_, video := a.pickEpisode("Video", true)
	if audio != nil && (video == nil || audio.Queued <= video.Queued) {
		return audio
	}
	return video
}
