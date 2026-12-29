package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func sourceHost(v Episode) string {
	if v.Provider != "" {
		return v.Provider
	}
	u, e := url.Parse(v.URL)
	if e != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}
func (s Settings) inWindow(h int) bool {
	if s.StartHour == s.EndHour {
		return true
	}
	if s.StartHour < s.EndHour {
		return h >= s.StartHour && h < s.EndHour
	}
	return h >= s.StartHour || h < s.EndHour
}
func free(r *os.Root) (int64, error) {
	var st syscall.Statfs_t
	e := syscall.Statfs(r.Name(), &st)
	return int64(st.Bavail) * int64(st.Bsize), e
}
func space(r *os.Root, mb int, n int64) error {
	if mb == 0 {
		return nil
	}
	f, e := free(r)
	if e != nil {
		return e
	}
	if f-(int64(mb)<<20) < max(n, 0) {
		return errors.New("minimum free space would be exceeded")
	}
	return nil
}

type controlled struct {
	body         io.Reader
	ctx          context.Context
	start        time.Time
	s            Settings
	root         *os.Root
	total, check int64
}

func (r *controlled) Read(p []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	if r.total >= r.check {
		if e := space(r.root, r.s.ReserveMB, int64(len(p))); e != nil {
			return 0, e
		}
		r.check = r.total + 1048576
	}
	if r.s.LimitKB > 0 {
		p = p[:min(len(p), r.s.LimitKB*1024)]
	}
	n, e := r.body.Read(p)
	r.total += int64(n)
	if r.s.LimitKB > 0 {
		wait := time.Duration(float64(r.total)/float64(r.s.LimitKB*1024)*1e9) - time.Since(r.start)
		if wait > 0 {
			select {
			case <-time.After(wait):
			case <-r.ctx.Done():
				return 0, r.ctx.Err()
			}
		}
	}
	return n, e
}
func sidecar(r *os.Root, c *Channel, v *Episode) {
	f, e := r.OpenFile(v.File+".json", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if e != nil {
		return
	}
	defer f.Close()
	data, err := json.Marshal(map[string]any{"podcast": c.Title, "publisher": c.Author, "art": c.Art, "title": v.Title, "description": v.Description, "season": v.Season, "episode": v.Episode, "date": v.Date, "chapters": v.Chapters, "transcript": v.Transcript})
	if err == nil {
		data = append(data, '\n')
		if _, err = f.Write(data); err == nil {
			v.SidecarKey = key(string(data))
		}
	}
}

// Legacy sidecars have no ownership record. Leave them and edited files alone.
func (v *Episode) relocateSidecar(r *os.Root, src, dst string) {
	expected := v.SidecarKey
	v.SidecarKey = ""
	if expected == "" {
		return
	}
	name := src + ".json"
	info, e := r.Lstat(name)
	if e != nil || !info.Mode().IsRegular() || info.Size() > 16<<20 {
		return
	}
	data, e := r.ReadFile(name)
	if e != nil || key(string(data)) != expected {
		return
	}
	if dst != "" {
		if r.Link(name, dst+".json") != nil {
			return
		}
		v.SidecarKey = expected
	}
	r.Remove(name)
}
func (q command) checkPolicy() error {
	if !slices.Contains([]string{"Off", "Future", "All", "Missing", "1", "5", "10", "25", "50", "Since", "Seasons"}, q.Policy) {
		return errors.New("Unknown policy")
	}
	if q.Policy == "Since" {
		if _, e := time.Parse("2006-01-02", q.Criterion); e != nil {
			return errors.New("Use YYYY-MM-DD")
		}
	}
	if q.Policy == "Seasons" {
		for _, x := range strings.Split(q.Criterion, ",") {
			if n, e := strconv.Atoi(strings.TrimSpace(x)); e != nil || n < 0 {
				return errors.New("Enter season numbers separated by commas")
			}
		}
	}
	return nil
}
func (c *Channel) addPolicy(q command, lib LibrarySettings) error {
	if q.Policy == "" {
		if q.Monitor {
			q.Policy = "Future"
		} else {
			q.Policy = "Off"
		}
	}
	if err := q.checkPolicy(); err != nil {
		return err
	}
	c.Monitor = q.Policy != "Off"
	c.Policy = ""
	if q.Policy != "Off" && q.Policy != "Future" {
		if lib.Keep > 0 {
			return errors.New("Choose Keep all in Downloads before adding an archive rule")
		}
		c.Policy = q.Policy
	}
	if c.Policy == "Seasons" || c.Policy == "Since" {
		c.Criterion = q.Criterion
	}
	return nil
}
func eligible(c *Channel, v Episode, i int) bool {
	for _, x := range strings.Split(strings.ToLower(c.Exclude), ",") {
		if x = strings.TrimSpace(x); x != "" && strings.Contains(strings.ToLower(v.Type+" "+v.Title), x) {
			return false
		}
	}
	switch c.Policy {
	case "Since":
		return len(v.Date) == 10 && v.Date >= c.Criterion
	case "Seasons":
		return slices.Contains(strings.Split(strings.ReplaceAll(c.Criterion, " ", ""), ","), strconv.Itoa(v.Season))
	case "1", "5", "10", "25", "50":
		n, _ := strconv.Atoi(c.Policy)
		return i < n
	}
	return true
}
func updateWanted(c *Channel) {
	order := make([]int, len(c.Episodes))
	for i := range order {
		order[i] = i
	}
	if _, err := strconv.Atoi(c.Policy); err == nil {
		slices.SortStableFunc(order, func(i, j int) int { return strings.Compare(c.Episodes[j].Date, c.Episodes[i].Date) })
	}
	rank := 0
	for _, i := range order {
		v := &c.Episodes[i]
		v.Wanted = false
		if !c.Monitor || !eligible(c, *v, rank) {
			continue
		}
		rank++
		v.Wanted = !v.Skipped && (c.Policy != "" || v.Arrival || v.Status != "Available") && (c.Policy != "Missing" || v.Status == "Missing")
	}
}
func applyRules(c *Channel, held ...map[string]bool) {
	updateWanted(c)
	if !c.Monitor || c.Policy == "" {
		return
	}
	for i := range c.Episodes {
		v := &c.Episodes[i]
		if len(held) > 0 && held[0][v.URL] {
			continue
		}
		if v.Wanted && (v.Status == "Available" || v.Status == "Missing") {
			v.queue()
		}
	}
}
func (a *App) event(title, status string) {
	if a.db != nil {
		a.db.Exec("INSERT INTO events VALUES(datetime('now'),?,?)", title, status)
	}
}
func (a *App) extras(q command, out *json.Encoder, fail func(string)) bool {
	c := a.find(q.ID)
	switch q.Action {
	case "retryAll":
		for i := range a.channels {
			for j := range a.channels[i].Episodes {
				v := &a.channels[i].Episodes[j]
				if v.Status == "Failed" {
					v.queue()
				}
			}
		}
	case "pauseAll", "resumeAll":
		for i := range a.channels {
			ch := &a.channels[i]
			for j := range ch.Episodes {
				ep := &ch.Episodes[j]
				if q.Action == "resumeAll" {
					if ep.Status == "Downloading" && ep.Hold {
						ep.ResumePending = true
					} else if ep.Status == "Paused" {
						ep.queue()
					}
				} else if ep.Status == "Queued" {
					ep.Status = "Paused"
				} else if ep.Status == "Downloading" && (!ep.Stop || ep.ResumePending) {
					ep.ResumePending = false
					ep.Hold = true
					ep.Stop = true
					if cancel := a.stops[ch.ID+ep.ID]; cancel != nil {
						cancel()
					}
				}
			}
		}
	case "history":
		rows, e := a.db.Query("SELECT * FROM events ORDER BY rowid DESC LIMIT 1000")
		if e != nil {
			fail(e.Error())
			return true
		}
		defer rows.Close()
		list := [][3]string{}
		for rows.Next() {
			var x [3]string
			if rows.Scan(&x[0], &x[1], &x[2]) == nil {
				list = append(list, x)
			}
		}
		out.Encode(list)
		return true
	case "backup":
		path := filepath.Join(a.data, "backup-"+time.Now().Format("20060102-150405")+".db")
		if e := a.snapshot(path); e != nil {
			fail(e.Error())
			return true
		}
		_ = os.WriteFile(path+".manual", nil, 0600)
		out.Encode(path)
		return true
	case "access":
		a.keyAction(q, out, fail)
		return true
	case "backups":
		files, _ := os.ReadDir(a.data)
		names := []string{}
		for _, f := range files {
			if backupName.MatchString(f.Name()) {
				names = append(names, f.Name())
			}
		}
		out.Encode(names)
		return true
	case "restore":
		if e := stageRestore(a.data, q.Query); e != nil {
			fail(e.Error())
			return true
		}
		out.Encode(true)
		return true
	case "duplicates":
		out.Encode(a.duplicates())
		return true
	case "reviewRoot", "importRoot":
		if q.Kind != "Audio" && q.Kind != "Video" || q.Directory == "" || q.Directory != a.prefs.library(q.Kind).Root {
			fail("Save the media folder and review again")
			return true
		}
		files := []string{}
		skipped := 0
		changes := map[int]Channel{}
		for i, show := range a.channels {
			if show.Kind != q.Kind {
				continue
			}
			base := show.Base
			if base == "" {
				base = a.media.Name()
			}
			if !inside(q.Directory, filepath.Join(base, show.Folder)) {
				continue
			}
			// Scan a copy so a preview or a stale confirmation never updates the library.
			show.Episodes = slices.Clone(show.Episodes)
			list, err := a.organize(&show, "match", "")
			if err != nil {
				skipped++
				continue
			}
			if len(list) > 0 {
				changes[i] = show
				for _, name := range list {
					files = append(files, filepath.Join(base, name))
				}
			}
		}
		token := key(q.Kind + "|" + q.Directory + "|" + strings.Join(files, "\x00"))
		if q.Action == "reviewRoot" {
			out.Encode(map[string]any{"Files": files, "Token": token, "Skipped": skipped})
			return true
		}
		if token != q.Query {
			fail("Matches changed. Review the folder again.")
			return true
		}
		for i, show := range changes {
			changes[i], a.channels[i] = a.channels[i], show
		}
		if !a.persist(fail) {
			for i, old := range changes {
				a.channels[i] = old
			}
			return true
		}
		out.Encode(len(files))
		return true
	case "importFiles":
		count := 0
		for i := range a.channels {
			show := &a.channels[i]
			if show.Kind == q.Kind {
				list, e := a.organize(show, "match", "")
				if e != nil {
					a.event(show.Title, "Import skipped")
					continue
				}
				count += len(list)
			}
		}
		if !a.persist(fail) {
			return true
		}
		out.Encode(count)
		return true
	case "health":
		m := map[string]string{}
		var count int
		var bytes int64
		files, _ := os.ReadDir(a.data)
		for _, f := range files {
			if info, e := f.Info(); e == nil {
				if f.Name() == "podarr.db" {
					m["Database"] = fmt.Sprintf("%.2f MiB", float64(info.Size())/(1<<20))
				}
				if strings.HasPrefix(f.Name(), "cover-") {
					count++
					bytes += info.Size()
				}
			}
		}
		m["Cover cache"] = fmt.Sprintf("%d images · %.2f MiB", count, float64(bytes)/(1<<20))
		stamp := func(t time.Time) string {
			if t.IsZero() {
				return "Not yet run"
			}
			return t.Format("Jan 2 15:04 MST")
		}
		m["Feed checks"] = "Last scheduled start · " + stamp(a.lastPoll) + " · Next · " + stamp(a.pollStart.Add(time.Duration(a.prefs.Minutes)*time.Minute))
		if a.prefs.RemovePlayed || a.prefs.ExpireDays > 0 || a.prefs.ShowLimitMB > 0 {
			m["Cleanup"] = "Last · " + stamp(a.lastCleanup) + " · Next · " + stamp(a.lastCleanup.Add(time.Minute))
		} else {
			m["Cleanup"] = "Disabled"
		}
		if a.prefs.DailyBackup {
			last := "Not yet run"
			if info, e := os.Stat(filepath.Join(a.data, "last-daily")); e == nil {
				last = stamp(info.ModTime())
			}
			m["Daily backup"] = "Last · " + last + " · Next · first check after midnight"
		} else {
			m["Daily backup"] = "Disabled"
		}
		for _, l := range []LibrarySettings{a.prefs.Audio, a.prefs.Video} {
			base, _, e := a.splitRoot(l.Root)
			if e != nil {
				m[l.Root] = e.Error()
				continue
			}
			r, e := a.channelRoot(base)
			if e != nil {
				m[l.Root] = e.Error()
				continue
			}
			n, e := free(r)
			r.Close()
			if e != nil {
				m[l.Root] = e.Error()
			} else {
				m[l.Root] = fmt.Sprintf("%.2f GiB free", float64(n)/(1<<30))
				if n < int64(a.prefs.ReserveMB)<<20 {
					m[l.Root] += " · low space"
				}
			}
		}
		out.Encode(m)
		return true
	case "scanAll":
		for i := range a.channels {
			a.scan(&a.channels[i])
		}
		a.event("Library", "Scanned")
	case "rules":
		if q.Customize {
			q.CustomArt = strings.TrimSpace(q.CustomArt)
			q.DisplayTitle = strings.TrimSpace(q.DisplayTitle)
			u, e := url.Parse(q.CustomArt)
			if len(q.IDs) != 1 || len(q.DisplayTitle) > 250 || len(q.CustomArt) > 4096 || q.CustomArt != "" && (e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil) {
				fail("Use a public HTTPS cover URL and a title up to 250 bytes")
				return true
			}
		}
		if err := q.checkPolicy(); !q.KeepMonitoring && err != nil {
			fail(err.Error())
			return true
		}
		for _, id := range q.IDs {
			ch := a.find(id)
			if ch == nil || !q.KeepMonitoring && ch.Keep > 0 && q.Policy != "Off" && q.Policy != "Future" {
				fail("Check selected shows and choose Keep all for backfill")
				return true
			}
		}
		for _, id := range q.IDs {
			ch := a.find(id)
			if q.Customize && q.VideoProfileID != nil && *q.VideoProfileID != "" {
				if _, ok := a.prefs.videoProfile(*q.VideoProfileID); !ok || ch.Kind != "Video" {
					fail("Choose an existing video quality profile")
					return true
				}
			}
			if q.Customize && q.Directory != "" {
				if err := a.moveEditedPodcast(ch, q.Directory); err != nil {
					fail(err.Error())
					return true
				}
			}
			if q.Customize {
				if ch.CustomArt != q.CustomArt {
					os.Remove(filepath.Join(a.data, "cover-"+key(ch.ID)))
				}
				ch.Collection = strings.TrimSpace(q.Collection)
				ch.CustomArt = q.CustomArt
				ch.DisplayTitle = q.DisplayTitle
				if q.VideoProfileID != nil {
					ch.VideoProfileID = *q.VideoProfileID
				}
			}
			if !q.MonitorOnly {
				ch.Tags = q.Tags
			}
			if q.KeepMonitoring {
				continue
			}
			ch.Monitor = q.Policy != "Off"
			ch.Policy = q.Policy
			if q.Policy == "Off" || q.Policy == "Future" {
				ch.Policy = ""
			}

			ch.Exclude = q.Exclude
			ch.Criterion = q.Criterion
			applyRules(ch, a.heldVideos(ch))
		}
	case "reorder":
		if len(q.IDs) != 1 {
			fail("Invalid target")
			return true
		}
		if e := a.reorder(c, q); e != nil {
			fail(e.Error())
			return true
		}
	case "move":
		if c == nil {
			fail("Unknown show")
			return true
		}
		if e := a.move(c, q.Monitor); e != nil {
			fail(e.Error())
			return true
		}
	case "previous", "progress", "first", "pause":
		if c == nil || c.episode(q.Episode) == nil {
			fail("Unknown episode")
			return true
		}
		v := c.episode(q.Episode)
		switch q.Action {
		case "previous":
			before := append([]Episode(nil), c.Episodes...)
			for i := range c.Episodes {
				x := &c.Episodes[i]
				if x.Date != "" && x.Date < v.Date && !x.Played {
					x.Played = true
					x.RemotePlayed = true
					x.Position = 0
				}
			}
			if a.save() != nil {
				c.Episodes = before
				fail(saveWarning)
				return true
			}
			a.syncWorker.dirty.Store(true)
			out.Encode(true)
			return true
		case "progress":
			before := *v
			v.Position = max(0, q.Position)
			if q.PlayLength > 0 {
				v.PlayLength = q.PlayLength
			}
			if q.Monitor || q.PlayLength > 0 {
				v.LastPlayed = time.Now().Unix()
			}
			v.Played = q.Monitor
			v.RemotePlayed = q.RemoteImport && q.Monitor
			a.syncWorker.dirty.Store(true)
			if err := a.saveProgress(c, v); err != nil {
				*v = before
				fail(saveWarning)
				return true
			}
			out.Encode(true)
			return true
		case "first":
			if v.Status == "Queued" {
				v.Queued = -time.Now().UnixNano()
				v.RetryAt = 0
			}
		case "pause":
			if v.Status == "Downloading" {
				v.ResumePending = false
				v.Hold = true
				v.Stop = true
				if cancel := a.stops[c.ID+v.ID]; cancel != nil {
					cancel()
				}
			} else if v.Status == "Queued" {
				v.Status = "Paused"
			} else if v.Status == "Paused" {
				v.queue()
			}
		}
	case "renamePlan", "plan", "rename", "match":
		if c == nil {
			fail("Unknown podcast")
			return true
		}
		if q.Action == "renamePlan" {
			preview := renameChoice{}
			_, e := a.organize(c, "plan", "", &preview)
			if e != nil {
				fail(e.Error())
			} else {
				out.Encode(preview)
			}
			return true
		}
		list, e := a.organize(c, q.Action, q.Query, q.Selection)
		if q.Action == "rename" || q.Action == "match" {
			a.syncWorker.dirty.Store(true)
		}
		if e != nil {
			fail(e.Error())
			return true
		}
		if !a.persist(fail) {
			return true
		}
		out.Encode(list)
		return true
	default:
		return false
	}
	if !a.persist(fail) {
		return true
	}
	out.Encode(true)
	return true
}

type renameRow struct{ Current, Proposed string }
type renameChoice struct {
	Folder, Current, Base, Token string
	Files                        []renameRow
	Selected                     []int
}

func (a *App) organize(c *Channel, action, token string, choices ...*renameChoice) ([]string, error) {
	var selection *renameChoice
	if len(choices) > 0 {
		selection = choices[0]
	}
	var rows []renameRow
	var indexes []int
	r, e := a.channelRoot(c.Base)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	lib := a.prefs.library(c.Kind)
	plan := []string{}
	paths := map[string]bool{}
	for _, v := range c.Episodes {
		if action != "match" && v.Status == "Downloading" {
			return nil, errors.New("Wait for active downloads")
		}
		if v.File != "" {
			paths[strings.ToLower(v.File)] = true
		}
	}
	targets := map[int]string{}
	for i := range c.Episodes {
		v := &c.Episodes[i]
		file := *v
		if v.Status == "Downloaded" && v.Conversion != "" {
			file.Ext = v.Conversion
		}
		name := namedFile(lib, c, file)
		k := strings.ToLower(name)
		if paths[k] {
			continue
		}
		if action == "match" {
			if v.Status == "Available" || v.Status == "Missing" {
				if f, e := r.Lstat(name); e == nil && f.Mode().IsRegular() && f.Size() > 0 {
					v.File = name
					v.Managed = 0
					plan = append(plan, name)
					paths[k] = true
				}
			}
			continue
		}
		if v.Status != "Downloaded" || v.Managed == 0 {
			continue
		}
		f, e := r.Lstat(v.File)
		if e != nil || !v.matches(f) {
			continue
		}
		if _, e = r.Lstat(name); !os.IsNotExist(e) {
			continue
		}
		paths[k] = true
		targets[i] = name
		rows = append(rows, renameRow{v.File, name})
		indexes = append(indexes, i)
		plan = append(plan, v.File+" → "+name)
	}
	folder := filepath.Join(filepath.Dir(c.Folder), formatted(lib.Folder, c, nil))
	if folder == c.Folder {
		folder = ""
	}
	hash := key(strings.Join(plan, "\n"))
	if selection != nil {
		hash = key(hash + "|" + c.Base + "|" + c.Folder + "|" + folder)
		if action == "plan" {
			*selection = renameChoice{Folder: folder, Base: c.Base, Current: c.Folder, Token: hash, Files: rows}
			return nil, nil
		}
	}
	if action == "match" {
		return plan, a.scan(c)
	} else if action == "rename" {
		if token != hash {
			return nil, errors.New("Preview changed. Please review again.")
		}
		move := selection != nil && selection.Folder != ""
		if selection != nil {
			selected := map[int]string{}
			for _, n := range selection.Selected {
				if n < 0 || n >= len(indexes) {
					return nil, errors.New("Invalid selection")
				}
				i := indexes[n]
				selected[i] = targets[i]
			}
			targets = selected
			if move {
				if folder != selection.Folder || filepath.Dir(folder) != filepath.Dir(c.Folder) || !filepath.IsLocal(folder) || !filepath.IsLocal(c.Folder) || c.Folder == "." {
					return nil, errors.New("Invalid folder proposal")
				}
				if e := a.checkRenameFolder(r, c, folder); e != nil {
					return nil, e
				}
			}
		}
		for i, name := range targets {
			v := &c.Episodes[i]
			if e = r.MkdirAll(filepath.Dir(name), 0755); e == nil {
				e = r.Link(v.File, name)
			}
			if e != nil {
				return nil, e
			}
			before := *v
			v.File = name
			v.ManagedFolder = ""
			if e = a.save(); e != nil {
				*v = before
				r.Remove(name)
				return nil, e
			}
			v.relocateSidecar(r, before.File, name)
			if e = r.Remove(before.File); e != nil {
				a.event(before.File, "Old copy retained")
			}
		}
		if move {
			if err := a.renamePodcastFolder(r, c, folder); err != nil {
				if len(targets) > 0 {
					return nil, errors.Join(errors.New("Files renamed, folder unchanged"), err)
				}
				return nil, err
			}
		}
	} else {
		plan = append(plan, key(strings.Join(plan, "\n")))
	}
	return plan, nil
}

// Older future-only moves did not record the previous show folder.
// Recover the parent only on an explicit move, never for automatic deletion.
func (v Episode) moveFolder(c *Channel) string {
	folder := v.folder(c)
	if v.ManagedFolder == "" && filepath.IsLocal(v.File) && !inside(folder, filepath.Dir(v.File)) {
		return filepath.Dir(v.File)
	}
	return folder
}

// Move only files that PodArr created and that have not changed since.
func (a *App) move(c *Channel, withFiles bool) error {
	lib := a.prefs.library(c.Kind)
	base, rel, e := a.splitRoot(lib.Root)
	if e != nil {
		return e
	}
	folder := filepath.Join(rel, formatted(lib.Folder, c, nil))
	same := c.Base == base && folder == c.Folder
	if same && (!withFiles || !slices.ContainsFunc(c.Episodes, func(v Episode) bool { return v.Status == "Downloaded" && v.moveFolder(c) != folder })) {
		return errors.New("already at configured path")
	}
	for _, ch := range a.channels {
		if ch.ID != c.ID && ch.Base == base && strings.EqualFold(ch.Folder, folder) {
			return errors.New("destination belongs to another podcast")
		}
	}
	if withFiles && base != c.Base {
		return errors.New("file moves require the same media share")
	}
	if e = a.prepareRoot(lib.Root); e != nil {
		return e
	}
	old, e := a.channelRoot(c.Base)
	if e != nil {
		return e
	}
	defer old.Close()
	dest, e := a.channelRoot(base)
	if e != nil {
		return e
	}
	defer dest.Close()
	if _, e = dest.Lstat(folder); !same && !os.IsNotExist(e) {
		return errors.New("destination folder already exists")
	}
	next := *c
	next.Base = base
	next.Folder = folder
	next.Episodes = slices.Clone(c.Episodes)
	created := []string{}
	var dirs []string
	complete := false
	defer func() {
		if !complete {
			for _, p := range created {
				dest.Remove(p)
			}
			for i := len(dirs) - 1; i >= 0; i-- {
				dest.Remove(dirs[i])
			}
		}
	}()
	for i, v := range c.Episodes {
		if v.Status == "Downloading" {
			return errors.New("wait for active downloads")
		}
		if v.File == "" {
			continue
		}
		if same && v.moveFolder(c) == folder {
			continue
		}
		suffix, err := filepath.Rel(v.moveFolder(c), v.File)
		if err != nil || !filepath.IsLocal(suffix) {
			return errors.New("file outside podcast folder")
		}
		path := filepath.Join(folder, suffix)
		if v.Status == "Downloaded" {
			if !withFiles {
				if base != c.Base {
					return errors.New("moving to a different share requires moving the files")
				}
				next.Episodes[i].ManagedFolder = v.moveFolder(c)
				continue
			}
			f, err := old.Lstat(v.File)
			if err != nil || v.Managed == 0 || !v.matches(f) {
				return errors.New("cannot move imported or modified files")
			}
			dir := folder
			parts := strings.Split(filepath.Dir(suffix), string(os.PathSeparator))
			for i := 0; ; i++ {
				if err := dest.Mkdir(dir, 0755); err == nil {
					dirs = append(dirs, dir)
				} else if !os.IsExist(err) {
					return err
				}
				if i == len(parts) || parts[i] == "." {
					break
				}
				dir = filepath.Join(dir, parts[i])
			}
			if e = old.Link(v.File, path); e != nil {
				return e
			}
			created = append(created, path)
		}
		next.Episodes[i].File = path
		next.Episodes[i].ManagedFolder = ""
	}
	before := *c
	*c = next
	if e = a.save(); e != nil {
		*c = before
		return e
	}
	complete = true
	for i, v := range before.Episodes {
		if withFiles && v.Status == "Downloaded" && v.File != c.Episodes[i].File {
			c.Episodes[i].relocateSidecar(old, v.File, c.Episodes[i].File)
			if e = old.Remove(v.File); e != nil {
				a.event(v.File, "Old copy retained")
			}
		}
	}
	return nil
}
func (a *App) reorder(c *Channel, q command) error {
	if c == nil {
		return errors.New("unknown podcast")
	}
	src := c.episode(q.Episode)
	other := a.find(q.IDs[0])
	if other == nil {
		return errors.New("unknown target")
	}
	target := other.episode(q.Query)
	if src == nil || target == nil || src.Status != "Queued" || target.Status != "Queued" {
		return errors.New("Drag a queued episode onto another queued episode")
	}
	if src == target {
		return nil
	}
	var order []*Episode
	for i := range a.channels {
		for j := range a.channels[i].Episodes {
			v := &a.channels[i].Episodes[j]
			if v != src && v.Status == "Queued" {
				order = append(order, v)
			}
		}
	}
	slices.SortStableFunc(order, func(x, y *Episode) int {
		if x.Queued < y.Queued {
			return -1
		}
		if x.Queued > y.Queued {
			return 1
		}
		return 0
	})
	n := time.Now().UnixNano() - int64(len(order)+1)
	for _, v := range order {
		if v == target {
			src.Queued = n
			n++
		}
		v.Queued = n
		n++
	}
	return nil
}

func (a *App) checkRenameFolder(r *os.Root, c *Channel, dest string) error {
	for path := c.Folder; path != "."; path = filepath.Dir(path) {
		info, err := r.Lstat(path)
		if err != nil || !info.IsDir() {
			return errors.New("Podcast folder missing or linked")
		}
	}
	if _, err := r.Lstat(dest); !os.IsNotExist(err) {
		return errors.New("Destination folder already exists or is inaccessible")
	}
	base := r.Name()
	if c.Base == "" {
		base = a.media.Name()
	}
	src, dst := filepath.Join(base, c.Folder), filepath.Join(base, dest)
	for _, lib := range []LibrarySettings{a.prefs.Audio, a.prefs.Video} {
		if inside(src, lib.Root) || inside(dst, lib.Root) {
			return errors.New("Cannot rename a library root")
		}
	}
	for _, other := range a.channels {
		if other.ID == c.ID {
			continue
		}
		root := other.Base
		if root == "" {
			root = a.media.Name()
		}
		dir := filepath.Join(root, other.Folder)
		if inside(src, dir) || inside(dir, src) || inside(dst, dir) || inside(dir, dst) {
			return errors.New("Overlapping podcast folders")
		}
		for _, v := range other.Episodes {
			if v.File != "" && (inside(src, filepath.Join(root, v.File)) || inside(dst, filepath.Join(root, v.File))) {
				return errors.New("Folder contains another podcast")
			}
		}
	}
	return nil
}

// Keep older downloads outside the current folder in their original location.
func (a *App) renamePodcastFolder(r *os.Root, c *Channel, dest string) error {
	if err := a.checkRenameFolder(r, c, dest); err != nil {
		return err
	}
	old := *c
	next := old
	next.Folder = dest
	next.Episodes = slices.Clone(old.Episodes)
	rebase := func(path string) string {
		if inside(old.Folder, path) {
			return dest + strings.TrimPrefix(path, old.Folder)
		}
		return path
	}
	for i := range next.Episodes {
		v := &next.Episodes[i]
		v.File = rebase(v.File)
		v.ManagedFolder = rebase(v.ManagedFolder)
	}
	if e := r.Rename(old.Folder, dest); e != nil {
		return e
	}
	*c = next
	if err := a.save(); err != nil {
		*c = old
		return errors.Join(err, r.Rename(dest, old.Folder))
	}
	return nil
}

func (a *App) moveEditedPodcast(c *Channel, path string) error {
	base := c.Base
	if base == "" {
		base = a.media.Name()
	}
	dir, name := filepath.Dir(path), filepath.Base(path)
	current := filepath.Join(base, filepath.Dir(c.Folder))
	root := a.prefs.library(c.Kind).Root
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || !allowedName(name) || (dir != current && dir != root) {
		return errors.New("Choose a new folder under the current or configured podcast root")
	}
	dest, err := filepath.Rel(base, path)
	if err != nil || !filepath.IsLocal(dest) || dest == "." {
		return errors.New("Choose a destination on the same share")
	}
	for _, v := range c.Episodes {
		if v.Status == "Downloading" || v.Status == "Queued" {
			return errors.New("Wait for active and queued downloads before moving")
		}
	}
	if dir != current {
		if err = a.prepareRoot(root); err != nil {
			return err
		}
	}
	r, err := a.channelRoot(c.Base)
	if err != nil {
		return err
	}
	defer r.Close()
	return a.renamePodcastFolder(r, c, dest)
}

func (a *App) heldVideos(c *Channel) map[string]bool {
	held := map[string]bool{}
	for _, other := range a.channels {
		if other.Kind != c.Kind || other.ID == c.ID {
			continue
		}
		for _, v := range other.Episodes {
			if v.Provider == "YouTube" && v.URL != "" && (v.Status == "Downloaded" || v.Status == "Queued" || v.Status == "Downloading") {
				held[v.URL] = true
			}
		}
	}
	return held
}
