package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

const upstream = "kladhest-se/PodArr"

type channelInfo struct {
	DevelopmentOnly             bool
	Steps                       []string
	Updates                     [][2]string
	Installed, Platform, Bundle string
	CanInstall, Ready, Overlay  bool
	History                     []timelineItem
	asset                       releaseAsset
	Target                      string
	Options                     map[string]string
	Errors                      []string
	Tools                       map[string]string
}

func githubRead(client *http.Client, ctx context.Context, path string, v any) error {
	req, e := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/repos/"+path, nil)
	if e != nil {
		return e
	}
	res, e := client.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode == 429 || res.StatusCode == 403 && res.Header.Get("X-RateLimit-Remaining") == "0" {
		return fmt.Errorf("GitHub API rate limit reached. Try again later.")
	}
	if res.StatusCode == 404 && strings.Contains(path, "/releases/tags/dev-") {
		return fmt.Errorf("No build published for this commit yet. Check GitHub Actions and try again.")
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("GitHub %s · %s", path, res.Status)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(v)
}
func (a *App) releaseFeed(ctx context.Context, action, target string) (channelInfo, error) {
	if action == "updateProgress" {
		return channelInfo{Steps: updateSnapshot()}, nil
	}
	if action == "installBuild" {
		return a.applyBuild(ctx, target)
	}
	if action == "saveSource" && switching.Load() {
		return channelInfo{}, fmt.Errorf("Update in progress")
	}
	return a.readSource(ctx, http.DefaultClient, action, target)
}
func (a *App) readSource(ctx context.Context, client *http.Client, action, target string) (channelInfo, error) {
	x := channelInfo{Target: "stable", Options: map[string]string{}, Tools: map[string]string{}}
	locked, err := developmentGuard(a.db, buildRef)
	if err != nil {
		return x, err
	}
	x.DevelopmentOnly = locked
	x.Platform = deployment()
	x.CanInstall = updateAllowed && !a.access.open.Load()
	x.Installed = buildRef
	x.Overlay = buildRef != ""
	x.Bundle = "0.1-0052"
	if updateHome != "" {
		x.Bundle = filepath.Base(updateHome)
	}
	if x.Installed == "" {
		x.Installed = x.Bundle
	}
	if _, e := a.db.Exec("CREATE TABLE IF NOT EXISTS update_source(id INTEGER PRIMARY KEY,target TEXT NOT NULL)"); e != nil {
		return x, e
	}
	if action == "saveSource" {
		if target == "branch:master" {
			target = "branch:main"
		}
		if locked && target != "branch:main" {
			return x, developmentOnly
		}
		kind, name, _ := strings.Cut(target, ":")
		if target != "stable" && ((kind != "branch" && kind != "release") || name == "" || len(target) > 260 || strings.ContainsAny(name, "?#\\ \r\n") || strings.Contains(name, "..")) {
			return x, fmt.Errorf("Invalid update source")
		}
		_, e := a.db.Exec("INSERT OR REPLACE INTO update_source VALUES(1,?)", target)
		x.Target = target
		return x, e
	}
	if e := a.db.QueryRow("SELECT target FROM update_source WHERE id=1").Scan(&x.Target); e != nil && e != sql.ErrNoRows {
		return x, e
	}
	if rows, err := a.db.Query("SELECT stamp,status FROM events WHERE title='PodArr update' ORDER BY rowid DESC LIMIT 20"); err == nil {
		for rows.Next() {
			var event [2]string
			if rows.Scan(&event[0], &event[1]) == nil {
				x.Updates = append(x.Updates, event)
			}
		}
		rows.Close()
	}
	if locked {
		x.Target = "branch:main"
	}
	if x.Target == "branch:master" {
		if _, err := a.db.Exec("UPDATE update_source SET target='branch:main' WHERE id=1 AND target='branch:master'"); err != nil {
			return x, err
		}
		x.Target = "branch:main"
	}
	if action != "checkUpdates" {
		return x, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 14*time.Second)
	defer cancel()
	var releases []githubRelease
	var branches []struct {
		Name   string
		Commit struct{ SHA string }
	}
	if x.Target != "branch:main" {
		if e := githubRead(client, ctx, upstream+"/releases?per_page=100", &releases); e != nil {
			x.Errors = append(x.Errors, e.Error())
		}
		if len(releases) == 100 {
			var latest githubRelease
			if githubRead(client, ctx, upstream+"/releases/latest", &latest) == nil && latest.Tag != "" {
				filtered := []githubRelease{latest}
				for _, r := range releases {
					if r.Tag != latest.Tag {
						filtered = append(filtered, r)
					}
				}
				releases = filtered
			}
		}
		for _, r := range releases {
			if !r.Draft && r.Tag != "" && !strings.HasPrefix(r.Tag, "dev-") {
				x.Options["release:"+r.Tag] = r.Tag
				if !r.Prerelease && x.Options["stable"] == "" {
					x.Options["stable"] = r.Tag
				}
			}
		}
		if x.Target != "stable" {
			if e := githubRead(client, ctx, upstream+"/branches?per_page=100", &branches); e != nil {
				x.Errors = append(x.Errors, e.Error())
			}
			for _, b := range branches {
				x.Options["branch:"+b.Name] = b.Commit.SHA
			}
		}
	}
	x.history(ctx, client, releases)
	for name, repo := range map[string]string{"yt-dlp": "yt-dlp/yt-dlp", "deno": "denoland/deno"} {
		var r struct {
			Tag string `json:"tag_name"`
		}
		if e := githubRead(client, ctx, repo+"/releases/latest", &r); e != nil {
			x.Tools[name] = "Check failed"
		} else {
			x.Tools[name] = "Latest · " + r.Tag
		}
	}
	return x, nil
}
