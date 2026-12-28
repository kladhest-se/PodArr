package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func audioAlbum(show, date string) string {
	if d, err := time.Parse("2006-01-02", date); err == nil {
		return show + " - " + d.Format("2006")
	}
	return show
}

type tagProgress struct {
	Running                                  bool
	Total, Checked, Updated, Skipped, Failed int
	LastError                                string
}

type tagItem struct {
	show, base, title, author, format string
	episode                           Episode
}

func (a *App) tagStatus(start bool) tagProgress {
	a.Lock()
	defer a.Unlock()
	if !start || a.tags.Running {
		return a.tags
	}
	var items []tagItem
	for _, c := range a.channels {
		if c.Kind != "Audio" || strings.TrimSpace(c.Title) == "" {
			continue
		}
		for i, v := range c.Episodes {
			ext := strings.ToLower(filepath.Ext(v.File))
			if v.Status != "Downloaded" || v.Managed == 0 || (ext != ".mp3" && ext != ".m4a") || !filepath.IsLocal(v.File) || !inside(v.folder(&c), filepath.Dir(v.File)) {
				continue
			}
			if v.Episode <= 0 {
				v.Episode = len(c.Episodes) - i
			}
			items = append(items, tagItem{c.ID, c.Base, c.Title, c.Author, "copy-" + ext[1:], v})
		}
	}
	a.tags = tagProgress{Running: true, Total: len(items)}
	reserve := a.prefs.ReserveMB
	go func() {
		for _, item := range items {
			updated, err := a.repairAudio(item, reserve)
			a.Lock()
			a.tags.Checked++
			switch {
			case err != "":
				a.tags.Failed++
				a.tags.LastError = item.title + " · " + item.episode.Title + " · " + err
			case updated:
				a.tags.Updated++
			default:
				a.tags.Skipped++
			}
			a.Unlock()
		}
		a.Lock()
		a.tags.Running = false
		a.Unlock()
	}()
	return a.tags
}

func tagCheck(ctx context.Context, r *os.Root, path string, t tagItem) (bool, error) {
	f, err := r.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-protocol_whitelist", "fd,pipe", "-show_entries", "format_tags=artist,album_artist,album,title", "-of", "json", "fd:")
	cmd.Stdin = f
	b, err := cmd.Output()
	if err != nil {
		return false, err
	}
	var info struct {
		Format struct{ Tags map[string]string }
	}
	if err = json.Unmarshal(b, &info); err != nil {
		return false, err
	}
	m := info.Format.Tags
	return m["artist"] == t.title && m["album_artist"] == t.title && m["album"] == audioAlbum(t.title, t.episode.Date) && m["title"] == t.episode.Title, nil
}

func packetHash(ctx context.Context, r *os.Root, path string) string {
	f, err := r.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-protocol_whitelist", "fd,pipe", "-i", "fd:", "-map", "0:a", "-c:a", "copy", "-f", "hash", "-")
	cmd.Stdin = f
	b, err := cmd.Output()
	if err != nil {
		return ""
	}
	return string(b)
}

func (a *App) repairAudio(t tagItem, reserve int) (bool, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	r, err := a.channelRoot(t.base)
	if err != nil {
		return false, "Folder unavailable"
	}
	defer r.Close()
	v := t.episode
	source := v.File
	before, err := r.Lstat(source)
	if err != nil || !v.matches(before) {
		return false, "File missing or changed"
	}
	if ok, err := tagCheck(ctx, r, source, t); err != nil {
		return false, "Cannot inspect tags"
	} else if ok {
		return false, ""
	}
	if space(r, reserve, v.Size) != nil {
		return false, "Insufficient space"
	}
	tmp := filepath.Join(filepath.Dir(source), ".podarr-"+rand.Text()+".tmp")
	v.File = tmp
	if err := encodeAudio(ctx, r, source, t.format, v, t.title, t.author, reserve, 0, nil); err != nil {
		return false, "Tagging failed"
	}
	defer r.Remove(tmp)
	if ok, err := tagCheck(ctx, r, tmp, t); err != nil || !ok {
		return false, "Tag verification failed"
	}
	if hash := packetHash(ctx, r, source); hash == "" || hash != packetHash(ctx, r, tmp) {
		return false, "Audio verification failed"
	}
	if r.Chmod(tmp, before.Mode().Perm()) != nil {
		return false, "Cannot preserve permissions"
	}
	after, err := r.Lstat(tmp)
	if err != nil {
		return false, "Temporary file missing"
	}
	a.Lock()
	defer a.Unlock()
	c := a.find(t.show)
	if c == nil || c.Base != t.base || c.Title != t.title {
		return false, "Podcast changed"
	}
	ep := c.episode(v.ID)
	st, err := r.Lstat(source)
	if err != nil || ep == nil || ep.Status != "Downloaded" || ep.File != source || !ep.matches(st) || !v.matches(st) || !os.SameFile(before, st) {
		return false, "Episode changed"
	}
	backup := tmp + ".bak"
	if r.Link(source, backup) != nil {
		return false, "Cannot back up original"
	}
	if r.Rename(tmp, source) != nil {
		r.Remove(backup)
		return false, "Cannot replace file"
	}
	old := *ep
	ep.Managed = after.ModTime().UnixNano()
	ep.Size = after.Size()
	ep.Received = ep.Size
	if a.saveProgress(c, ep) != nil {
		*ep = old
		if r.Rename(backup, source) != nil {
			return false, "Restore original from " + backup
		}
		return false, "Database update failed"
	}
	r.Remove(backup)
	return true, ""
}
