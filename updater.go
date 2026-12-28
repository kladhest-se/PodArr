package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

var buildRef string
var switching atomic.Bool
var updateAllowed bool
var bundlePath string
var updateHome string
var validDigest = regexp.MustCompile("^[0-9a-f]{64}$")
var commitID = regexp.MustCompile("^[0-9a-f]{40}$")

type timelineItem struct{ Ref, Date, Notes string }
type releaseAsset struct {
	Name, Digest string
	Size         int64
	URL          string `json:"browser_download_url"`
}
type githubRelease struct {
	Tag               string `json:"tag_name"`
	Date              string `json:"published_at"`
	Body              string
	Draft, Prerelease bool
	Assets            []releaseAsset
}

func deployment() string {
	if runtime.GOOS == "linux" && (runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64") {
		if os.Getenv("PODARR_DSM") == "1" {
			return "Synology"
		}
		if os.Getenv("ARR_DOCKER") == "1" {
			return "Docker"
		}
	}
	return "Standalone"
}

func (x *channelInfo) candidate(r githubRelease, ref string) {
	for _, asset := range r.Assets {
		name := "podarr-linux-" + runtime.GOARCH
		digest := strings.TrimPrefix(asset.Digest, "sha256:")
		if asset.Name == name && asset.URL == "https://github.com/"+upstream+"/releases/download/"+r.Tag+"/"+name && validDigest.MatchString(digest) && asset.Digest == "sha256:"+digest && asset.Size > 0 && asset.Size <= 128<<20 {
			x.asset = asset
			x.Ready = x.CanInstall && ref != x.Installed && ref != ""
			return
		}
	}
}

func (x *channelInfo) history(ctx context.Context, client *http.Client, releases []githubRelease) {
	if x.Target == "branch:main" {
		var commits []struct {
			SHA    string
			Commit struct {
				Message   string
				Committer struct{ Date string }
			}
		}
		if e := githubRead(client, ctx, upstream+"/commits?sha=main&per_page=10", &commits); e != nil {
			x.Errors = append(x.Errors, e.Error())
			return
		}
		for _, c := range commits {
			if !commitID.MatchString(c.SHA) {
				continue
			}
			x.History = append(x.History, timelineItem{c.SHA, c.Commit.Committer.Date, c.Commit.Message})
		}
		if len(x.History) > 0 {
			sha := x.History[0].Ref
			x.Options[x.Target] = sha
			var dev githubRelease
			if e := githubRead(client, ctx, upstream+"/releases/tags/dev-"+sha, &dev); e != nil {
				x.Errors = append(x.Errors, e.Error())
			} else if dev.Tag == "dev-"+sha && !dev.Draft && dev.Prerelease {
				x.candidate(dev, sha)
			}
		}
		return
	}
	for _, r := range releases {
		if r.Draft || r.Prerelease || r.Tag == "" || strings.HasPrefix(r.Tag, "dev-") {
			continue
		}
		x.History = append(x.History, timelineItem{r.Tag, r.Date, r.Body})
		if len(x.History) == 1 {
			x.candidate(r, r.Tag)
		}
		if len(x.History) == 10 {
			break
		}
	}
}

func checkPayload(reader io.Reader, out io.Writer, size int64, digest string) error {
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(out, h), io.LimitReader(reader, size+1))
	if e != nil {
		return e
	}
	if n != size || fmt.Sprintf("%x", h.Sum(nil)) != digest {
		return errors.New("update size or SHA-256 mismatch")
	}
	return nil
}

// The bundled executable always runs first on cold start. A new bundle uses its own slot.
func launchUpdate(dir string) {
	if len(os.Args) == 2 && os.Args[1] == "--update-probe" {
		fmt.Print(upstream + "@" + buildRef)
		os.Exit(0)
	}
	if len(os.Args) != 1 || deployment() == "Standalone" {
		return
	}
	self, e := os.Executable()
	if e != nil {
		return
	}
	bundlePath = os.Getenv("ARR_LAUNCHER")
	if bundlePath != "" {
		updateHome = os.Getenv("ARR_SLOT")
		return
	}
	bundlePath = self
	updateHome = filepath.Join(dir, "app-updates", "0.1-0052")
	os.Setenv("ARR_LAUNCHER", bundlePath)
	os.Setenv("ARR_SLOT", updateHome)
	data, e := os.ReadFile(filepath.Join(updateHome, "active"))
	if e != nil {
		return
	}
	digest := string(data)
	if !validDigest.MatchString(digest) {
		return
	}
	path := filepath.Join(updateHome, digest)
	f, e := os.Open(path)
	if e != nil {
		return
	}
	info, e := f.Stat()
	if e == nil && info.Mode().IsRegular() && info.Size() <= 128<<20 {
		e = checkPayload(f, io.Discard, info.Size(), digest)
	} else {
		f.Close()
		return
	}
	f.Close()
	if e == nil {
		e = syscall.Exec(path, []string{path}, os.Environ())
	}
	log.Print("Starting bundled version after update failure: ", e)
}

func stageBinary(ctx context.Context, asset releaseAsset, ref string) (string, error) {
	client := http.Client{Timeout: 80 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 4 || r.URL.Scheme != "https" || !strings.HasSuffix(r.URL.Hostname(), ".githubusercontent.com") {
			return errors.New("unexpected release redirect")
		}
		return nil
	}}
	req, e := http.NewRequestWithContext(ctx, "GET", asset.URL, nil)
	if e != nil {
		return "", e
	}
	updateStep("Downloading the Linux application")
	res, e := client.Do(req)
	if e != nil {
		return "", errors.New("release download failed")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", errors.New("release unavailable")
	}
	tmp, e := os.CreateTemp(updateHome, "stage-")
	if e != nil {
		return "", e
	}
	defer os.Remove(tmp.Name())
	digest := strings.TrimPrefix(asset.Digest, "sha256:")
	updateStep("Checking file size and SHA-256 during transfer")
	e = checkPayload(res.Body, tmp, asset.Size, digest)
	if e == nil {
		e = tmp.Chmod(0700)
	}
	if e == nil {
		e = tmp.Sync()
	}
	if err := tmp.Close(); e == nil {
		e = err
	}
	if e != nil {
		return "", e
	}
	updateStep("Verifying application identity and build")
	probe, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	got, e := exec.CommandContext(probe, tmp.Name(), "--update-probe").Output()
	if e != nil || string(got) != upstream+"@"+ref {
		return "", errors.New("build identity or execution check failed")
	}
	return digest, os.Rename(tmp.Name(), filepath.Join(updateHome, digest))
}

func (a *App) applyBuild(ctx context.Context, ref string) (channelInfo, error) {
	var x channelInfo
	if !updateAllowed || a.access.open.Load() || updateHome == "" || !switching.CompareAndSwap(false, true) {
		return x, errors.New("updater unavailable or busy")
	}
	updateProgress.Lock()
	updateProgress.lines = nil
	updateProgress.Unlock()
	updateStep("Checking the update request and active downloads")
	started := false
	defer func() {
		if !started {
			switching.Store(false)
		}
	}()
	locked, err := developmentGuard(a.db, buildRef)
	if err != nil {
		return x, err
	}
	if locked && !commitID.MatchString(ref) {
		return x, developmentOnly
	}
	a.Lock()
	for _, c := range a.channels {
		for _, v := range c.Episodes {
			if v.Status == "Downloading" {
				a.Unlock()
				return x, errors.New("wait for downloads to finish")
			}
		}
	}
	a.Unlock()
	if e := os.MkdirAll(updateHome, 0700); e != nil {
		return x, e
	}
	path := bundlePath
	digest := ""
	if ref != "@bundle" {
		var e error
		updateStep("Checking the latest GitHub build")
		x, e = a.readSource(ctx, http.DefaultClient, "checkUpdates", "")
		if e != nil || !x.Ready || x.Options[x.Target] != ref {
			return x, errors.New("build changed or unavailable, check again")
		}
		digest, e = stageBinary(ctx, x.asset, ref)
		if e != nil {
			return x, e
		}
		path = filepath.Join(updateHome, digest)
	}
	updateStep("Creating a SQLite backup")
	backup := filepath.Join(a.data, "backup-"+time.Now().Format("20060102-150405")+".db")
	if e := os.MkdirAll(filepath.Dir(backup), 0700); e != nil {
		return x, e
	}
	if _, e := a.db.ExecContext(ctx, "VACUUM INTO ?", backup); e != nil {
		return x, fmt.Errorf("database backup failed: %w", e)
	}
	_ = os.WriteFile(backup+".update", nil, 0600)
	updateStep("Database backup complete. Switching application files")
	active := filepath.Join(updateHome, "active")
	if digest == "" {
		if e := os.Remove(active); e != nil && !os.IsNotExist(e) {
			return x, e
		}
	} else {
		tmp, e := os.CreateTemp(updateHome, "pointer-")
		if e != nil {
			return x, e
		}
		defer os.Remove(tmp.Name())
		_, e = tmp.WriteString(digest)
		err := tmp.Close()
		if e != nil {
			return x, e
		}
		if err != nil {
			return x, err
		}
		if e = os.Rename(tmp.Name(), active); e != nil {
			return x, e
		}
	}
	label := "Starting build " + ref
	if ref == "@bundle" {
		label = "Restoring bundled application"
	}
	a.event("PodArr update", label)
	updateStep("Restart requested")
	x.Steps = updateSnapshot()
	started = true
	go func() {
		time.Sleep(time.Second)
		if err := syscall.Exec(path, []string{path}, os.Environ()); err != nil {
			a.event("PodArr update", "Restart failed")
			updateStep("Restart failed. Check the service log.")
			log.Print("Update restart failed: ", err)
			os.Remove(active)
			switching.Store(false)
		}
	}()
	return x, nil
}
