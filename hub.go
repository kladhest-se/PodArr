package main

import (
	"context"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type hubEntry struct {
	Show, Item, Server, Link, Origin, Mapping string
	Checked                                   int64
	Paused                                    bool
}
type hubResult struct {
	Samples                             []activityPoint
	Tasks, Builds                       []taskEntry
	Snapshots                           []snapshotEntry
	Cached                              int
	Until                               int64
	Links                               []hubEntry
	Issues, Skipped, Conflicts, Missing int
	Free                                map[string]uint64
	Used                                map[string]int64
	FileCount                           map[string]int
	Findings                            []string
	Limited                             bool
}

func (a *App) restoreHold() {
	if _, err := a.db.Exec("CREATE TABLE IF NOT EXISTS queue_timer(id INTEGER PRIMARY KEY,deadline INTEGER)"); err != nil {
		return
	}
	var when int64
	if a.db.QueryRow("SELECT deadline FROM queue_timer WHERE id=1").Scan(&when) == nil {
		a.syncWorker.until.Store(when)
	}
}
func (a *App) hub(ctx context.Context, q syncRequest) (hubResult, error) {
	var h hubResult
	if q.Op == "reports" || q.Op == "folders" || q.Op == "restoreSnapshot" {
		return a.reports(q)
	}
	if q.Op == "cache" || q.Op == "clearCache" {
		entries, e := os.ReadDir(a.data)
		if e != nil {
			return h, e
		}
		for _, entry := range entries {
			name := entry.Name()
			if !entry.Type().IsRegular() || !strings.HasPrefix(name, "cover-") || len(name) != 30 || strings.Trim(name[6:], "0123456789abcdef") != "" {
				continue
			}
			h.Cached++
			if q.Op == "clearCache" {
				if err := os.Remove(filepath.Join(a.data, name)); err != nil && !os.IsNotExist(err) {
					return h, errors.New("Unable to clear some covers. Check permissions.")
				}
			}
		}
		return h, nil
	}
	if q.Op == "timer" {
		if q.Until != 0 && (q.Until <= time.Now().Unix() || q.Until > time.Now().Add(31*24*time.Hour).Unix()) {
			return h, errors.New("Choose a future time within 31 days")
		}
		a.Lock()
		defer a.Unlock()
		if _, e := a.db.Exec("INSERT OR REPLACE INTO queue_timer VALUES(1,?)", q.Until); e != nil {
			return h, e
		}
		a.syncWorker.until.Store(q.Until)
		h.Until = q.Until
		return h, nil
	}
	h.Until = a.syncWorker.until.Load()
	if e := a.syncTables(); e != nil {
		return h, e
	}
	records, e := a.syncRecords()
	if e != nil {
		return h, e
	}
	for _, r := range records {
		if !r.Paused {
			h.Skipped += r.Skipped
			h.Conflicts += len(r.Conflicts)
			if r.Error != "" {
				h.Issues++
			}
		}
		addr, token := a.syncCredentials(r.Query.Server)
		if token == "" || r.Account != playbackID(addr, token) {
			continue
		}
		u, e := url.Parse(addr)
		if e != nil || u.User != nil || u.Scheme != "http" && u.Scheme != "https" {
			continue
		}
		u.RawQuery = ""
		u.Fragment = ""
		u.ForceQuery = false
		base := strings.TrimRight(u.String(), "/")
		for _, l := range r.Links {
			if l.Show == "" || !indexID.MatchString(l.ID) {
				continue
			}
			link := base + "/web/index.html#!/details?id=" + l.ID
			if r.Query.Server == "Plex" {
				link = ""
				if indexID.MatchString(r.Machine) {
					link = base + "/web/index.html#!/server/" + r.Machine + "/details?key=" + url.QueryEscape("/library/metadata/"+l.ID)
				}
			}
			h.Links = append(h.Links, hubEntry{l.Show, l.Item, r.Query.Server, link, l.Origin, r.ID, r.Checked, r.Paused})
		}
	}
	if q.Op == "overview" {
		return h, nil
	}
	folders := map[string]map[string]bool{}
	known := map[string]bool{}
	sizes := map[string]int64{}
	candidates := map[int64][]string{}
	h.Used = map[string]int64{}
	h.FileCount = map[string]int{}
	a.Lock()
	for _, c := range a.channels {
		base := c.Base
		if base == "" {
			base = a.prefs.library(c.Kind).Root
		}
		if base == "" || !filepath.IsAbs(base) || !filepath.IsLocal(c.Folder) || c.Folder == "." {
			continue
		}
		if folders[base] == nil {
			folders[base] = map[string]bool{}
		}
		folders[base][c.Folder] = true
		for _, v := range c.Episodes {
			if v.Status == "Downloaded" && filepath.IsLocal(v.File) {
				path := filepath.Join(base, v.File)
				if !known[path] && v.Status == "Downloaded" && v.Size > 0 {
					h.Used[base] += v.Size
					h.FileCount[base]++
				}
				known[path] = true
				sizes[path] = v.Size
			} else if v.Status == "Missing" {
				h.Missing++
			}
		}
	}
	a.Unlock()
	h.Free = map[string]uint64{}
	report := func(s string) {
		if len(h.Findings) < 150 {
			h.Findings = append(h.Findings, s)
		} else {
			h.Limited = true
		}
	}
	for base, dirs := range folders {
		if ctx.Err() != nil {
			return h, ctx.Err()
		}
		root, e := os.OpenRoot(base)
		if e != nil {
			report("Cannot open " + base)
			continue
		}
		var st syscall.Statfs_t
		if syscall.Statfs(base, &st) == nil {
			h.Free[base] = uint64(st.Bavail) * uint64(st.Bsize)
		}
		if q.Op == "audit" {
			for dir := range dirs {
				if ctx.Err() != nil {
					root.Close()
					return h, ctx.Err()
				}
				if f, err := root.Lstat(dir); err != nil || !f.IsDir() {
					report("Check folder · " + dir)
					continue
				}
				folder, err := root.OpenRoot(dir)
				if err != nil {
					report("Cannot read · " + dir)
					continue
				}
				probe, err := folder.OpenFile(".arr-write-"+time.Now().Format("150405.000000000"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
				if err != nil {
					report("Check write permission · " + dir)
				} else {
					probe.Close()
					if folder.Remove(filepath.Base(probe.Name())) != nil {
						report("Check delete permission · " + dir)
					}
				}
				fs.WalkDir(folder.FS(), ".", func(path string, d fs.DirEntry, err error) error {
					if ctx.Err() != nil {
						return fs.SkipAll
					}
					if err != nil {
						report("Cannot read · " + filepath.Join(dir, path))
						return nil
					}
					if path == "." {
						return nil
					}
					if strings.HasPrefix(d.Name(), ".") || d.Name() == "@eaDir" {
						if d.IsDir() {
							return fs.SkipDir
						}
						return nil
					}
					if !d.Type().IsRegular() {
						return nil
					}
					switch strings.ToLower(filepath.Ext(path)) {
					case ".mkv", ".mp4", ".webm", ".mov", ".avi", ".m4v", ".mp3", ".ogg", ".opus", ".aac", ".m4a", ".m4b", ".flac", ".wav":
						if !known[filepath.Join(base, dir, path)] {
							if f, e := d.Info(); e == nil && f.Size() > 0 && len(candidates[f.Size()]) < 2 {
								candidates[f.Size()] = append(candidates[f.Size()], filepath.Join(base, dir, path))
							}
							report("Untracked · " + filepath.Join(dir, path))
						}
					}
					return nil
				})
				folder.Close()
			}
		}
		root.Close()
	}
	if q.Op == "audit" {
		for path := range known {
			if ctx.Err() != nil {
				return h, ctx.Err()
			}
			if f, e := os.Stat(path); e != nil || !f.Mode().IsRegular() {
				if matches := candidates[sizes[path]]; len(matches) == 1 && strings.EqualFold(filepath.Ext(path), filepath.Ext(matches[0])) {
					report("Possible move (same size) · " + path + " → " + matches[0] + ". Verify before matching.")
					continue
				}
				report("Missing or unavailable · " + path)
			}
		}
	}
	return h, nil
}
