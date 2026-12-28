package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

type mediaIdentity struct {
	Title, Year    string
	season, number int
	Seconds        float64
	Keys           []string
}
type savedLink struct{ ID, Method, Show, Item, Origin string }
type linkRow struct{ Key, Path, ID, Method, Target, Suggest string }
type targetOption struct{ ID, Path, Title string }
type linkReview struct {
	Rows    []linkRow
	Options []targetOption
}
type syncEvent struct {
	Time                                            int64
	Matched, Skipped, Imported, Exported, Conflicts int
	Error                                           string
}

func (f playbackFile) linkKey() string { return playbackID(f.Show, f.Item) }
func (m *mediaIdentity) episode(id string, s, e int) {
	if n, _ := strconv.Atoi(id); n > 0 && e > 0 && s >= 0 {
		m.Keys = append(m.Keys, fmt.Sprintf("tvdb/%d/%d/%d", n, s, e))
	}
}
func (m *mediaIdentity) movie(tmdb, imdb string) {
	if n, _ := strconv.Atoi(tmdb); n > 0 {
		m.Keys = append(m.Keys, "tmdb/"+tmdb)
	}
	if strings.HasPrefix(imdb, "tt") && len(imdb) > 4 {
		m.Keys = append(m.Keys, "imdb/"+imdb)
	}
}
func (m *mediaIdentity) podcast(feed, guidHash string) {
	if feed != "" && guidHash != "" {
		m.Keys = append(m.Keys, playbackID(feed, guidHash))
	}
}
func (m mediaIdentity) similar(b mediaIdentity) bool {
	if m.Title == "" || !strings.EqualFold(strings.TrimSpace(m.Title), strings.TrimSpace(b.Title)) {
		return false
	}
	if m.Year != "" && b.Year != "" && m.Year != b.Year {
		return false
	}
	return m.Seconds <= 0 || b.Seconds <= 0 || (m.Seconds-b.Seconds < 10 && b.Seconds-m.Seconds < 10)
}

// Reserve unique matches in descending order of confidence. Never let two
// local entries claim a single remote record, even on different passes.
func matchMedia(r *syncRecord, files []playbackFile, all []remoteItem, req syncRequest) (map[string]remoteItem, error) {
	if r.Links == nil {
		r.Links = map[string]savedLink{}
	}
	ids, paths, locals := map[string]int{}, map[string]int{}, map[string]int{}
	byID, byPath := map[string]remoteItem{}, map[string]string{}
	byMeta := map[string][]string{}
	for _, v := range all {
		ids[v.ID]++
		paths[remotePath(v.Path)]++
	}
	for _, v := range all {
		p := remotePath(v.Path)
		if !indexID.MatchString(v.ID) || ids[v.ID] != 1 || v.Path != "" && paths[p] != 1 {
			continue
		}
		byID[v.ID] = v
		if v.Path != "" {
			byPath[p] = v.ID
		}
		for _, key := range v.meta.Keys {
			byMeta[key] = append(byMeta[key], v.ID)
		}
	}
	existing := map[string]bool{}
	for _, f := range files {
		locals[remotePath(f.Path)]++
		existing[f.linkKey()] = true
	}
	if req.Op == "link" || req.Op == "unlink" || req.Op == "auto" {
		if !existing[req.Key] {
			return nil, errors.New("File changed. Refresh matches.")
		}
		switch req.Op {
		case "unlink":
			r.Links[req.Key] = savedLink{Method: "Excluded"}
		case "auto":
			delete(r.Links, req.Key)
		case "link":
			v, ok := byID[req.Target]
			if !ok || v.Path != req.TargetPath {
				return nil, errors.New("Server file changed. Refresh matches.")
			}
			for k, l := range r.Links {
				if existing[k] && k != req.Key && l.ID == v.ID {
					return nil, errors.New("Unlink the existing match first.")
				}
			}
			r.Links[req.Key] = savedLink{ID: v.ID, Method: "Manual"}
		}
	}
	used := map[string]bool{}
	matched := map[string]remoteItem{}
	for _, method := range []string{"Saved", "Path", "Metadata"} {
		claims := map[string][]string{}
		for _, f := range files {
			k := f.linkKey()
			p := remotePath(f.Path)
			if _, ok := matched[k]; ok || locals[p] != 1 || !filepath.IsLocal(p) {
				continue
			}
			old := r.Links[k]
			if old.Method == "Excluded" {
				continue
			}
			id := ""
			switch method {
			case "Saved":
				id = old.ID
			case "Path":
				id = byPath[remotePath(r.Remote+"/"+p)]
			case "Metadata":
				for _, key := range f.meta.Keys {
					options := byMeta[key]
					if len(options) == 0 {
						continue
					}
					if len(options) != 1 || id != "" && id != options[0] {
						id = ""
						break
					}
					id = options[0]
				}
			}
			if id != "" && !used[id] && byID[id].ID != "" {
				claims[id] = append(claims[id], k)
			}
		}
		for id, keys := range claims {
			if len(keys) != 1 {
				continue
			}
			k := keys[0]
			used[id] = true
			matched[k] = byID[id]
			if method != "Saved" {
				r.Links[k] = savedLink{ID: id, Method: method}
			}
		}
	}
	if req.Op == "inspect" || req.Op == "link" || req.Op == "unlink" || req.Op == "auto" {
		review := &linkReview{}
		titles := map[string][]remoteItem{}
		for _, v := range all {
			if _, ok := byID[v.ID]; !ok || used[v.ID] {
				continue
			}
			review.Options = append(review.Options, targetOption{v.ID, v.Path, v.meta.Title})
			title := strings.ToLower(strings.TrimSpace(v.meta.Title))
			titles[title] = append(titles[title], v)
		}
		for _, f := range files {
			k := f.linkKey()
			v := matched[k]
			row := linkRow{Key: k, Path: f.Path, ID: v.ID, Target: v.Path, Method: r.Links[k].Method}
			if v.ID != "" && row.Target == "" {
				row.Target = v.meta.Title
			}
			if v.ID == "" && row.Method != "Excluded" {
				row.Method = "Unmatched"
				for _, candidate := range titles[strings.ToLower(strings.TrimSpace(f.meta.Title))] {
					if f.meta.similar(candidate.meta) {
						if row.Suggest != "" {
							row.Suggest = ""
							break
						}
						row.Suggest = candidate.ID
					}
				}
			}
			review.Rows = append(review.Rows, row)
		}
		r.Review = review
	}
	return matched, nil
}
