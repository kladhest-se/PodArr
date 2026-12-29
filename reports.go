package main

import (
	"os"
	"path/filepath"
	"time"

	"errors"
)

type activityPoint struct{ At, Bytes int64 }
type taskEntry struct {
	At, Elapsed   int64
	Name, Outcome string
}
type snapshotEntry struct {
	Kind      string
	Name      string
	Bytes, At int64
}

func (a *App) reportTables() error {
	_, err := a.db.Exec(`CREATE TABLE IF NOT EXISTS storage_samples(at INTEGER PRIMARY KEY,bytes INTEGER);
 CREATE TABLE IF NOT EXISTS activity_log(id INTEGER PRIMARY KEY,at INTEGER,elapsed INTEGER,name TEXT,outcome TEXT);
 CREATE TABLE IF NOT EXISTS build_log(id INTEGER PRIMARY KEY,at INTEGER,version TEXT,channel TEXT)`)
	return err
}
func (a *App) recordTask(name string, started time.Time, failed bool) {
	if a.db == nil {
		return
	}
	outcome := "Completed"
	if failed {
		outcome = "Failed"
	}
	if _, e := a.db.Exec("INSERT INTO activity_log(at,elapsed,name,outcome) VALUES(?,?,?,?)", time.Now().Unix(), time.Since(started).Milliseconds(), name, outcome); e == nil {
		a.db.Exec("DELETE FROM activity_log WHERE id <= (SELECT max(id) FROM activity_log)-200")
	}
}
func (a *App) recordStorage() {
	var total int64
	a.Lock()
	for _, c := range a.channels {
		for _, v := range c.Episodes {
			if v.Status == "Downloaded" {
				total += v.Size
			}
		}
	}
	a.Unlock()
	day := time.Now().UTC().Truncate(24 * time.Hour).Unix()
	a.db.Exec("INSERT OR REPLACE INTO storage_samples VALUES(?,?)", day, total)
	a.db.Exec("DELETE FROM storage_samples WHERE at<?", day-365*86400)
}
func (a *App) reporting() {
	if a.reportTables() != nil {
		return
	}
	v := buildRef
	channel := "Package"
	if v == "" {
		v = "0.1-0076"
	} else {
		channel = "stable"
		a.db.QueryRow("SELECT target FROM update_source WHERE id=1").Scan(&channel)
	}
	a.db.Exec("INSERT INTO build_log(at,version,channel) SELECT ?,?,? WHERE NOT EXISTS (SELECT 1 FROM build_log WHERE id=(SELECT MAX(id) FROM build_log) AND version=?)", time.Now().Unix(), v, channel, v)
	a.recordStorage()
	go func() {
		for range time.NewTicker(time.Hour).C {
			a.recordStorage()
		}
	}()
}
func (a *App) reports(q syncRequest) (hubResult, error) {
	var h hubResult
	if q.Op == "folders" {
		a.Lock()
		paths := []string{a.prefs.Audio.Root, a.prefs.Video.Root}
		a.Unlock()
		seen := map[string]bool{}
		for _, dir := range paths {
			if dir == "" || seen[dir] {
				continue
			}
			seen[dir] = true
			f, e := os.CreateTemp(dir, ".arr-check-")
			if e != nil {
				h.Findings = append(h.Findings, "Check write access · "+dir)
				continue
			}
			f.Close()
			if os.Remove(f.Name()) != nil {
				h.Findings = append(h.Findings, "Check delete access · "+dir)
			}
		}
		if len(seen) == 0 {
			return h, errors.New("Set up your library folders first")
		}
		return h, nil
	}
	if q.Op == "restoreSnapshot" {
		return h, stageRestore(a.data, q.Key)
	}
	if e := a.reportTables(); e != nil {
		return h, e
	}
	a.recordStorage()
	rows, e := a.db.Query("SELECT at,bytes FROM storage_samples ORDER BY at DESC LIMIT 90")
	if e != nil {
		return h, e
	}
	for rows.Next() {
		var p activityPoint
		if rows.Scan(&p.At, &p.Bytes) == nil {
			h.Samples = append(h.Samples, p)
		}
	}
	rows.Close()
	for i, query := range []string{"SELECT at,elapsed,name,outcome FROM activity_log ORDER BY id DESC LIMIT 40", "SELECT at,0,version,channel FROM build_log ORDER BY id DESC LIMIT 30"} {
		rows, e = a.db.Query(query)
		if e != nil {
			return h, e
		}
		for rows.Next() {
			var t taskEntry
			if rows.Scan(&t.At, &t.Elapsed, &t.Name, &t.Outcome) == nil {
				if i == 0 {
					h.Tasks = append(h.Tasks, t)
				} else {
					h.Builds = append(h.Builds, t)
				}
			}
		}
		rows.Close()
	}
	files, _ := os.ReadDir(a.data)
	for i := len(files) - 1; i >= 0; i-- {
		f := files[i]
		if !f.Type().IsRegular() || !backupName.MatchString(f.Name()) {
			continue
		}
		if info, e := f.Info(); e == nil {
			kind := "Backup"
			for _, marker := range []struct{ suffix, label string }{{".daily", "Automatic"}, {".manual", "Manual"}, {".update", "Pre-update"}, {".restore", "Pre-restore"}} {
				if _, err := os.Lstat(filepath.Join(a.data, f.Name()+marker.suffix)); err == nil {
					kind = marker.label
					break
				}
			}
			h.Snapshots = append(h.Snapshots, snapshotEntry{kind, f.Name(), info.Size(), info.ModTime().Unix()})
		}
	}
	return h, nil
}
