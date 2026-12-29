package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const ytPrefix = "https://www.youtube.com/watch?v="
const ytWait = "Authentication required · Settings → Services → YouTube"

var ytBlocked = errors.New(ytWait)
var ytID = regexp.MustCompile("^[A-Za-z0-9_-]{11}$")

type ytAccess struct {
	sync.Mutex
	Until   time.Time
	Video   string
	testing bool
	last    time.Time
}

func ytChallenge(line string) bool {
	s := strings.ToLower(line)
	return strings.Contains(s, "sign in to confirm") && (strings.Contains(s, "not a bot") || strings.Contains(s, "your age"))
}

func (y *ytAccess) hold(dir, id string) {
	y.Lock()
	defer y.Unlock()
	y.Until = time.Now().Add(time.Hour)
	if ytID.MatchString(id) {
		y.Video = id
	}
	if dir != "" {
		b, _ := json.Marshal(struct {
			Until time.Time
			Video string
		}{y.Until, y.Video})
		os.WriteFile(filepath.Join(dir, "youtube-pause.json"), b, 0600)
	}
}
func (y *ytAccess) restore(dir string) {
	b, e := os.ReadFile(filepath.Join(dir, "youtube-pause.json"))
	if e == nil {
		var v struct {
			Until time.Time
			Video string
		}
		if json.Unmarshal(b, &v) == nil && ytID.MatchString(v.Video) {
			y.Until = v.Until
			y.Video = v.Video
		}
	}
}
func (y *ytAccess) paused() bool { y.Lock(); defer y.Unlock(); return time.Now().Before(y.Until) }

var ytInvalid = errors.New("Check youtube.cookies.txt format, expiration and private permissions")

func ytFile(dir string) string { return filepath.Join(dir, "youtube.cookies.txt") }

// Restrict use to a privately managed file and YouTube domains. Never allow
// yt-dlp to rewrite the operator's file or share a writable jar between jobs.
func ytSession(dir string) ([]byte, error) {
	if dir == "" {
		return nil, nil
	}
	path := ytFile(dir)
	st, e := os.Lstat(path)
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() > 1<<20 {
		return nil, ytInvalid
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, ytInvalid
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil || !os.SameFile(st, opened) {
		return nil, ytInvalid
	}
	raw, e := io.ReadAll(io.LimitReader(f, 1<<20))
	if e != nil {
		return nil, ytInvalid
	}
	return parseYTSession(raw)
}
func parseYTSession(raw []byte) ([]byte, error) {
	var out strings.Builder
	out.WriteString("# Netscape HTTP Cookie File\n")
	count := 0
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "#HttpOnly_") {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) != 7 || strings.ContainsAny(line, "\x00\r") || parts[5] == "" || !strings.HasPrefix(parts[2], "/") || (parts[1] != "TRUE" && parts[1] != "FALSE") || (parts[3] != "TRUE" && parts[3] != "FALSE") {
			return nil, ytInvalid
		}
		host := strings.TrimPrefix(strings.TrimPrefix(parts[0], "#HttpOnly_"), ".")
		if host != "youtube.com" && !strings.HasSuffix(host, ".youtube.com") {
			return nil, ytInvalid
		}
		if parts[4] != "" && parts[4] != "0" {
			expires, err := strconv.ParseInt(parts[4], 10, 64)
			if err != nil {
				return nil, ytInvalid
			}
			if expires <= time.Now().Unix() {
				continue
			}
		}
		count++
		out.WriteString(line + "\n")
	}
	if count == 0 {
		return nil, ytInvalid
	}
	return []byte(out.String()), nil
}
func ytAttach(cmd *exec.Cmd, dir, raw string) (func(), error) {
	noop := func() {}
	if !strings.HasPrefix(raw, ytPrefix) || !ytID.MatchString(strings.TrimPrefix(raw, ytPrefix)) {
		return noop, nil
	}
	data, err := ytSession(dir)
	if err != nil || len(data) == 0 {
		return noop, err
	}
	f, err := os.CreateTemp("", ".yt-session-*")
	if err != nil {
		return noop, ytInvalid
	}
	clean := func() { os.Remove(f.Name()) }
	_, err = f.Write(data)
	if closeErr := f.Close(); err != nil || closeErr != nil {
		clean()
		return noop, ytInvalid
	}
	cmd.Args = append([]string{cmd.Args[0], "--cookies", f.Name()}, cmd.Args[1:]...)
	return clean, nil
}

func ytProbe(ctx context.Context, dir, id string) error {
	raw := ytPrefix + id
	cmd := exec.CommandContext(ctx, "yt-dlp", "--ignore-config", "--no-plugin-dirs", "--no-playlist", "--simulate", "--socket-timeout", "10", "--retries", "0", "--", raw)
	cleanup, e := ytAttach(cmd, dir, raw)
	if e != nil {
		return e
	}

	defer cleanup()
	_, e = cmd.Output()
	return e
}

func ytUnavailable(err error) bool {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return false
	}
	s := strings.ToLower(string(exit.Stderr))
	for _, reason := range []string{"sign in", "cookies are no longer valid", "http error 429", "too many requests", "http error 403", "private video", "confirm your age", "not a bot", "members-only"} {
		if strings.Contains(s, reason) {
			return false
		}
	}
	return strings.Contains(s, "video is unavailable") || strings.Contains(s, "video unavailable") || strings.Contains(s, "video has been removed")
}

// Only return fixed messages. Downloader output can include private session data.
func ytTestFailure(ctx context.Context, err error) string {
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return "Access test interrupted or timed out. Check NAS connectivity."
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, os.ErrNotExist):
		return "PodArr cannot find yt-dlp. Check the installed tools under System."
	case errors.Is(err, os.ErrPermission):
		return "PodArr lacks permission to run yt-dlp."
	case errors.Is(err, ytInvalid):
		return "Could not prepare a private copy of the YouTube session."
	case errors.As(err, &exit):
		s := strings.ToLower(string(exit.Stderr))
		switch {
		case strings.Contains(s, "http error 429"), strings.Contains(s, "too many requests"):
			return "YouTube rate limited this request. Wait before retrying."
		case strings.Contains(s, "sign in"), strings.Contains(s, "cookies are no longer valid"):
			return "YouTube requested sign-in. Check the session and access to the test video."
		case strings.Contains(s, "private video"), ytUnavailable(err):
			return "The test video is private or unavailable."
		case strings.Contains(s, "javascript runtime"), strings.Contains(s, "challenge solving failed"):
			return "YouTube challenge failed. Check yt-dlp and Deno under System."
		case strings.Contains(s, "timed out"), strings.Contains(s, "name resolution"), strings.Contains(s, "certificate verify failed"):
			return "Connection failed. Check NAS networking, DNS and system time."
		case strings.Contains(s, "403"):
			return "YouTube denied access (HTTP 403). Check yt-dlp and the session."
		}
		return "Access test failed (yt-dlp exit " + strconv.Itoa(exit.ExitCode()) + "). Check yt-dlp and Deno under System."
	}
	return "Could not start the YouTube access test. Check yt-dlp under System."
}

func (y *ytAccess) status(ctx context.Context, dir string, test bool) map[string]any {
	data, err := ytSession(dir)
	state := "No session file · public access"
	if err != nil {
		state = ytInvalid.Error()
	} else if len(data) > 0 {
		state = "Session file ready · sign-in unverified"
	}
	_, statErr := os.Lstat(ytFile(dir))
	result := map[string]any{"Configured": statErr == nil, "Path": ytFile(dir), "State": state}
	y.Lock()
	defer y.Unlock()
	if time.Now().Before(y.Until) {
		result["Until"] = y.Until.UnixMilli()
	}
	result["ValidFile"] = len(data) > 0 && err == nil
	if !test || err != nil {
		return result
	}
	if y.testing || time.Since(y.last) < 30*time.Second {
		result["Message"] = "Wait 30 seconds before testing again."
		return result
	}
	id := y.Video
	y.testing = true
	y.last = time.Now()
	prior := y.Until
	y.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	var tested []string
	var e error
	for _, clip := range []string{id, "FTqi5wW62z4", "jNQXAC9IVRw"} {
		if !ytID.MatchString(clip) || len(tested) > 0 && clip == id {
			continue
		}
		tested = append(tested, clip)
		e = ytProbe(ctx, dir, clip)
		if e == nil || ctx.Err() != nil || !ytUnavailable(e) {
			break
		}
	}
	result["Tested"] = strings.Join(tested, " → ")
	y.Lock()
	y.testing = false
	if e != nil {
		result["Message"] = ytTestFailure(ctx, e)
		return result
	}
	if !prior.Equal(y.Until) {
		result["Message"] = "A newer download was blocked. Test again later."
		return result
	}
	y.Until = time.Time{}
	os.Remove(filepath.Join(dir, "youtube-pause.json"))
	delete(result, "Until")
	result["Accessible"] = true
	result["Message"] = "Video access succeeded. Queued downloads can resume. This does not verify account identity."
	return result
}

func manageYTSession(w http.ResponseWriter, r *http.Request, dir string) {
	w.Header().Set("Cache-Control", "no-store")
	if dir == "" || r.Header.Get("X-Arr-Session") != "1" {
		http.Error(w, "Invalid session request", 403)
		return
	}
	switch r.Method {
	case "DELETE":
		if err := os.Remove(ytFile(dir)); err != nil && !os.IsNotExist(err) {
			http.Error(w, "Cannot remove file", 500)
			return
		}
	case "POST":
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		data, invalid := parseYTSession(raw)
		if err != nil || invalid != nil || len(data) > 1<<20 {
			http.Error(w, "Invalid YouTube file", 400)
			return
		}
		f, err := os.CreateTemp(dir, ".youtube-*")
		if err != nil {
			http.Error(w, "Cannot create file", 500)
			return
		}
		defer os.Remove(f.Name())
		_, err = f.Write(data)
		if err == nil {
			err = f.Sync()
		}
		if closeErr := f.Close(); err != nil || closeErr != nil || os.Rename(f.Name(), ytFile(dir)) != nil {
			http.Error(w, "Cannot save file", 500)
			return
		}
	default:
		http.Error(w, "Invalid method", 405)
		return
	}
	w.WriteHeader(204)
}
