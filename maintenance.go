package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Cache one validated cover per show. Keep the last good copy on upstream errors.
func (a *App) artwork(ctx context.Context, id string, urls []string, refresh ...bool) []byte {
	path := filepath.Join(a.data, "cover-"+key(id))
	var stale []byte
	if id != "" && len(refresh) == 0 {
		if info, e := os.Stat(path); e == nil && info.Size() <= 8<<20 {
			stale, _ = os.ReadFile(path)
			if len(stale) > 0 && time.Since(info.ModTime()) < 24*time.Hour {
				return stale
			}
		}
	}
	for _, raw := range urls {
		if raw == "" {
			continue
		}
		resp, e := get(ctx, raw)
		if e != nil {
			continue
		}
		data, e := io.ReadAll(io.LimitReader(resp.Body, 8<<20+1))
		resp.Body.Close()
		if e != nil || len(data) > 8<<20 {
			continue
		}
		switch http.DetectContentType(data) {
		case "image/jpeg", "image/png", "image/webp":
		default:
			continue
		}
		if id != "" {
			if f, e := os.CreateTemp(a.data, ".cover-"); e == nil {
				_, err := f.Write(data)
				if f.Close() == nil && err == nil {
					os.Rename(f.Name(), path)
				}
				os.Remove(f.Name())
			}
		}
		return data
	}
	return stale
}

func (a *App) maintenance(now time.Time) (err error) {
	started := time.Now()
	defer func() { a.recordTask("Maintenance", started, err != nil) }()
	a.maintenanceLock.Lock()
	defer a.maintenanceLock.Unlock()
	a.Lock()
	if a.unsaved {
		if err = a.save(); err != nil {
			a.Unlock()
			return err
		}
	}
	opts := a.prefs
	if opts.ExpireDays > 0 || opts.RemovePlayed || opts.ShowLimitMB > 0 {
		a.lastCleanup = now
		changed := false
		for i := range a.channels {
			if a.prune(&a.channels[i]) {
				changed = true
			}
		}
		if changed {
			err = a.save()
		}
	}
	a.Unlock()
	if err != nil || !opts.DailyBackup {
		return
	}
	stamp := filepath.Join(a.data, "last-daily")
	day := now.Format("20060102")
	if b, _ := os.ReadFile(stamp); string(b) == day {
		return
	}
	path := filepath.Join(a.data, "backup-"+now.Format("20060102-150405")+".db")
	if e := a.snapshot(path); e != nil {
		a.event("Daily backup", e.Error())
		return e
	}
	if e := os.WriteFile(stamp, []byte(day), 0600); e != nil {
		a.event("Daily backup", e.Error())
		return e
	}
	a.event("Daily backup", filepath.Base(path))
	if os.WriteFile(path+".daily", nil, 0600) == nil && opts.BackupKeep > 0 {
		files, _ := os.ReadDir(a.data)
		keep := opts.BackupKeep
		for i := len(files) - 1; i >= 0; i-- {
			name, ok := strings.CutSuffix(files[i].Name(), ".daily")
			if !ok || !backupName.MatchString(name) {
				continue
			}
			if keep > 0 {
				keep--
				continue
			}
			old := filepath.Join(a.data, name)
			if os.Remove(old) == nil {
				os.Remove(old + ".daily")
			}
		}
	}
	return nil
}

func (a *App) snapshot(path string) error {
	if _, e := a.db.Exec("VACUUM INTO ?", path); e != nil {
		return e
	}
	u := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro"}
	db, e := sql.Open("sqlite", u.String())
	if e != nil {
		return e
	}
	defer db.Close()
	var check string
	if db.QueryRow("PRAGMA integrity_check").Scan(&check) != nil || check != "ok" {
		return errors.New("Backup verification failed")
	}
	return nil
}

func (a *App) material(ctx context.Context, q command, out *json.Encoder, fail func(string)) {
	a.Lock()
	c := a.find(q.ID)
	if c == nil {
		a.Unlock()
		fail("Unknown show")
		return
	}
	urls := []string{c.CustomArt, c.Art, c.DirectoryArt}
	if len(c.Episodes) > 0 {
		urls = append(urls, c.Episodes[0].Art, episodeArt(c.Episodes[0]))
	}
	raw := ""
	if v := c.episode(q.Episode); v != nil {
		raw = v.Transcript
		if q.Kind == "Chapters" {
			raw = v.Chapters
		}
	}
	a.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if q.Action == "recoverArt" {
		if len(a.artwork(ctx, q.ID, urls, true)) == 0 {
			fail("No artwork available. Set a cover URL in Edit.")
			return
		}
		a.Lock()
		if c := a.find(q.ID); c != nil {
			c.ArtVersion = time.Now().UnixNano()
			if !a.persist(fail) {
				a.Unlock()
				return
			}
		}
		a.Unlock()
		out.Encode(true)
		return
	}
	r, e := get(ctx, raw)
	if e != nil {
		fail("Unable to fetch publisher metadata")
		return
	}
	defer r.Body.Close()
	b, e := io.ReadAll(io.LimitReader(r.Body, 2<<20+1))
	if e != nil || len(b) > 2<<20 {
		fail("Metadata is unavailable or exceeds 2 MiB")
		return
	}
	out.Encode(string(b))
}

// A single worker prevents prefetching from competing with active transfers.
func (a *App) warmCovers() {
	for id := range a.covers {
		a.Lock()
		c := a.find(id)
		var urls []string
		if c != nil && !a.prefs.HideArt {
			urls = []string{c.CustomArt, c.Art, c.DirectoryArt}
			if len(c.Episodes) > 0 {
				urls = append(urls, c.Episodes[0].Art, episodeArt(c.Episodes[0]))
			}
		}
		a.Unlock()
		if len(urls) > 0 {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			a.artwork(ctx, id, urls)
			cancel()
		}
	}
}
