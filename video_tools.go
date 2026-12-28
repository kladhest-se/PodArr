package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type videoTool struct{ name, repo, asset string }

var dsmTools = []videoTool{
	{"yt-dlp", "yt-dlp/yt-dlp", "yt-dlp_linux"},
	{"deno", "denoland/deno", "deno-x86_64-unknown-linux-gnu.zip"},
}
var pendingTools sync.Map

func videoToolStatus(name string) string {
	state, _ := pendingTools.Load(name)
	status, _ := state.(string)
	return status
}
func videoToolError(provider string) error {
	if provider == "" {
		return nil
	}
	for _, t := range dsmTools {
		if t.name == "deno" && provider != "YouTube" {
			continue
		}
		if status := videoToolStatus(t.name); status != "" {
			return fmt.Errorf("%s: %s", t.name, status)
		}
	}
	return nil
}

// Set the readiness flags before workers can claim any provider downloads.
func startVideoTools(data string) {
	dir := filepath.Join(data, "tools")
	for _, t := range dsmTools {
		pendingTools.Store(t.name, "Checking installation")
		go func() {
			for delay := time.Minute; ; delay = min(delay*2, 30*time.Minute) {
				pendingTools.Store(t.name, "Checking installation")
				target := filepath.Join(dir, t.name)
				if probeVideoTool(target) == nil {
					break
				}
				pendingTools.Store(t.name, "Downloading from GitHub")
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
				err := t.install(ctx, toolHTTP, dir, probeVideoTool)
				cancel()
				if err == nil {
					break
				}
				log.Printf("Cannot install %s: %v", t.name, err)
				pendingTools.Store(t.name, fmt.Sprintf("Installation failed. Retry at %s. See service.log.", time.Now().Add(delay).Format("15:04 MST")))
				time.Sleep(delay)
			}
			log.Printf("%s ready", t.name)
			pendingTools.Delete(t.name)
		}()
	}
}

func probeVideoTool(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
		return errors.New("invalid executable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return fmt.Errorf("version check failed: %w", err)
	}
	if len(output) == 0 {
		return errors.New("empty tool version")
	}
	return nil
}

var toolHTTP = &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if req.URL.Scheme != "https" || len(via) > 5 {
		return errors.New("unexpected release redirect")
	}
	return nil
}}
var stableToolTag = regexp.MustCompile(`^v?[0-9]+(\.[0-9]+){2,3}$`)

func (t videoTool) install(ctx context.Context, client *http.Client, dir string, probe func(string) error) error {
	var release struct {
		Tag    string `json:"tag_name"`
		Assets []struct{ Name, Digest string }
	}
	if err := githubRead(client, ctx, t.repo+"/releases/latest", &release); err != nil {
		return err
	}
	if !stableToolTag.MatchString(release.Tag) {
		return errors.New("invalid stable release tag")
	}
	digest := ""
	for _, asset := range release.Assets {
		if asset.Name == t.asset && strings.HasPrefix(asset.Digest, "sha256:") {
			digest = strings.TrimPrefix(asset.Digest, "sha256:")
			break
		}
	}
	if len(digest) != 64 {
		return errors.New("missing release SHA-256")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	url := "https://github.com/" + t.repo + "/releases/download/" + release.Tag + "/" + t.asset
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("cannot reach GitHub release asset")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("release download: %s", res.Status)
	}
	sum := sha256.New()
	file, err := stageTool(dir, io.TeeReader(res.Body, sum), 128<<20)
	if err != nil {
		return err
	}
	defer os.Remove(file)
	if !strings.EqualFold(hex.EncodeToString(sum.Sum(nil)), digest) {
		return errors.New("release checksum mismatch")
	}
	if t.name == "deno" {
		z, err := zip.OpenReader(file)
		if err != nil {
			return err
		}
		defer z.Close()
		src, err := z.Open("deno")
		if err != nil {
			return err
		}
		defer src.Close()
		file, err = stageTool(dir, src, 256<<20)
		if err != nil {
			return err
		}
		defer os.Remove(file)
	}
	if err = os.Chmod(file, 0700); err != nil {
		return err
	}
	if err = probe(file); err != nil {
		return err
	}
	return os.Rename(file, filepath.Join(dir, t.name))
}

// Stage on the destination filesystem so only a verified executable is published.
func stageTool(dir string, src io.Reader, limit int64) (string, error) {
	f, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, io.LimitReader(src, limit+1))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if n == 0 || n > limit {
		err = errors.New("invalid tool size")
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}
