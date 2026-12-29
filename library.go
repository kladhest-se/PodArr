package main

import (
	"encoding/xml"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func (a *App) exportOPML(w http.ResponseWriter, kind string) {
	type outline struct {
		Text string `xml:"text,attr"`
		URL  string `xml:"xmlUrl,attr"`
		Type string `xml:"type,attr"`
	}
	doc := struct {
		XMLName xml.Name  `xml:"opml"`
		Version string    `xml:"version,attr"`
		Title   string    `xml:"head>title"`
		Feeds   []outline `xml:"body>outline"`
	}{Version: "2.0", Title: "PodArr " + kind}
	a.Lock()
	for _, c := range a.channels {
		if c.Kind == kind {
			doc.Feeds = append(doc.Feeds, outline{c.Title, c.Source, "rss"})
		}
	}
	a.Unlock()
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=podarr.opml")
	xml.NewEncoder(w).Encode(doc)
}
func (a *App) prune(c *Channel) bool {
	return len(a.cleanup(c, a.prefs, false)) > 0
}
func (v Episode) matches(info os.FileInfo) bool {
	return v.Managed != 0 && info.Mode().IsRegular() && info.ModTime().UnixNano() == v.Managed && info.Size() == v.Size
}
func (v Episode) folder(c *Channel) string {
	if v.ManagedFolder != "" {
		return v.ManagedFolder
	}
	return c.Folder
}
func (a *App) cleanup(c *Channel, opts Settings, preview bool) []string {
	var removed []string
	if c.Keep <= 0 && opts.ExpireDays == 0 && !opts.RemovePlayed && opts.ShowLimitMB == 0 {
		return nil
	}
	root, err := a.channelRoot(c.Base)
	if err != nil {
		return nil
	}
	defer root.Close()
	var saved []*Episode
	for i := range c.Episodes {
		v := &c.Episodes[i]
		if v.Status == "Downloaded" && v.Managed != 0 {
			if !inside(v.folder(c), filepath.Dir(v.File)) || !strings.HasSuffix(v.File, "."+v.Ext) && (v.Conversion == "" || !strings.HasSuffix(v.File, "."+v.Conversion)) {
				continue
			}
			info, e := root.Lstat(v.File)
			if e != nil || !v.matches(info) {
				continue
			}
			saved = append(saved, v)
		}
	}
	dated := true
	for _, v := range saved {
		if len(v.Date) != 10 {
			dated = false
		}
	}
	sort.SliceStable(saved, func(i, j int) bool {
		if dated {
			return saved[i].Date > saved[j].Date
		}
		return saved[i].Managed > saved[j].Managed
	})
	var used int64
	kept := 0
	for _, v := range saved {
		expired := opts.ExpireDays > 0 && time.Since(time.Unix(0, v.Managed)) >= time.Duration(opts.ExpireDays)*24*time.Hour
		if !expired && !(opts.RemovePlayed && v.Played && !v.RemotePlayed && (opts.PlayedDays == 0 || v.LastPlayed > 0 && time.Since(time.Unix(v.LastPlayed, 0)) >= time.Duration(opts.PlayedDays)*24*time.Hour)) && (c.Keep <= 0 || kept < c.Keep) && (opts.ShowLimitMB == 0 || used+v.Size <= int64(opts.ShowLimitMB)<<20) {
			kept++
			used += v.Size
			continue
		}
		label := c.Title + " · " + v.Title + " (" + v.File + ")"
		if preview {
			removed = append(removed, label)
			continue
		}
		if current, err := root.Lstat(v.File); err == nil && v.matches(current) && root.Remove(v.File) == nil {
			removed = append(removed, label)
			v.relocateSidecar(root, v.File, "")
			v.ManagedFolder = ""
			a.event(v.Title, "Expired by retention")
			v.Status = "Expired"
			v.Managed = 0
			v.File = ""
			v.Received = 0
		}
	}
	return removed
}

// Only remove the managed copy that was shown in the confirmation.
func (a *App) deleteDownload(c *Channel, v *Episode, expected string) error {
	if v == nil || v.Status != "Downloaded" || v.Managed == 0 || v.File != expected || !filepath.IsLocal(v.File) || filepath.Clean(v.File) != v.File || !inside(v.folder(c), filepath.Dir(v.File)) {
		return errors.New("Download unavailable or changed. Refresh the podcast and try again.")
	}
	root, err := a.channelRoot(c.Base)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat(v.File)
	if err != nil || !v.matches(info) {
		return errors.New("File missing or changed. Scan files before deleting.")
	}
	if err = root.Remove(v.File); err != nil {
		return err
	}
	v.relocateSidecar(root, v.File, "")
	v.File, v.ManagedFolder, v.Conversion = "", "", ""
	v.Managed, v.Received, v.Size = 0, 0, 0
	v.Status, v.Skipped = "Available", true
	a.event(v.Title, "Download deleted")
	return nil
}
