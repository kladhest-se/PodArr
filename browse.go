package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type Listing struct {
	Path, Parent string
	Folders      []string
}

func allowedName(n string) bool {
	return n != "" && !strings.ContainsAny(n[:1], ".@#") && !strings.ContainsAny(n, "\r\n")
}
func roots(media string, dsm bool) []string {
	if !dsm {
		dir, _ := filepath.Abs(media)
		return []string{dir}
	}
	var paths []string
	volumes, _ := filepath.Glob("/volume[0-9]*")
	for _, vol := range volumes {
		if !regexp.MustCompile("^/volume[0-9]+$").MatchString(vol) {
			continue
		}
		entries, _ := os.ReadDir(vol)
		for _, entry := range entries {
			if entry.IsDir() && allowedName(entry.Name()) {
				dir := filepath.Join(vol, entry.Name())
				f, e := os.Open(dir)
				if e == nil {
					f.Close()
					paths = append(paths, dir)
				}
			}
		}
	}
	return paths
}
func browse(allowed []string, path string) (Listing, error) {
	result := Listing{Path: path, Folders: []string{}}
	if path == "" {
		result.Folders = append(result.Folders, allowed...)
		return result, nil
	}
	denied := errors.New("Folder unavailable. Check the PodArr account permissions.")
	if filepath.Clean(path) != path {
		return result, denied
	}
	for _, base := range allowed {
		if !inside(base, path) {
			continue
		}
		root, e := os.OpenRoot(base)
		if e != nil {
			return result, denied
		}
		defer root.Close()
		if path != base {
			result.Parent = filepath.Dir(path)
			rel, _ := filepath.Rel(base, path)
			for _, part := range strings.Split(rel, "/") {
				if !allowedName(part) {
					return result, denied
				}
				fi, e := root.Lstat(part)
				if e != nil || !fi.IsDir() {
					return result, denied
				}
				child, e := root.OpenRoot(part)
				if e != nil {
					return result, denied
				}
				defer child.Close()
				root = child
			}
		}
		entries, e := fs.ReadDir(root.FS(), ".")
		if e != nil {
			return result, denied
		}
		for _, entry := range entries {
			if entry.IsDir() && allowedName(entry.Name()) {
				result.Folders = append(result.Folders, filepath.Join(path, entry.Name()))
			}
		}
		sort.Strings(result.Folders)
		return result, nil
	}
	return result, denied
}
func (a *App) folders(w http.ResponseWriter, r *http.Request) {
	out, err := browse(a.bases(), r.URL.Query().Get("path"))
	if err != nil {
		http.Error(w, err.Error(), 403)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}
