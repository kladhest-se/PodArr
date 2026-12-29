package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestTranscoderSwapRollback(t *testing.T) {
	base := t.TempDir()
	for _, path := range []string{"a.mp4", "b.mkv"} {
		os.WriteFile(filepath.Join(base, path), []byte("original"), 0644)
		fi, _ := os.Stat(filepath.Join(base, path))
		os.WriteFile(filepath.Join(base, "stage"), []byte("new"), 0644)
		j := arrJob{ID: "test", arrItem: arrItem{Base: base, Path: path, Size: fi.Size(), Modified: fi.ModTime().UnixNano()}}
		e := arrSwap(j, "stage", arrResponse{Size: 3}, func(string, os.FileInfo) error { return errors.New("db") })
		b, _ := os.ReadFile(filepath.Join(base, path))
		if e == nil || string(b) != "original" {
			t.Fatal(e, string(b))
		}
	}
}
func TestArrTLS(t *testing.T) {
	workerID := arrName
	if os.Getenv("GENERIC_CLIENT_TEST") != "" {
		workerID = "client-00112233445566778899aabbccddeeff"
	}
	bin := os.Getenv("ARR_TEST_BIN")
	if bin == "" {
		t.Skip("Set ARR_TEST_BIN to run worker integration")
	}
	dir := t.TempDir()
	run := func(args ...string) string {
		c := exec.Command(bin, args...)
		c.Dir = dir
		b, e := c.CombinedOutput()
		if e != nil {
			t.Fatal(e, string(b))
		}
		return strings.TrimSpace(string(b))
	}
	run("init")
	if os.Getenv("SHARED_TEST") != "" {
		run("webcert")
	}
	wrong := run("pair", workerID)
	code := run("pair", workerID)
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	addr := l.Addr().String()
	l.Close()
	base := filepath.Join(dir, "share")
	os.Mkdir(base, 0700)
	workspace := filepath.Join(dir, "workspace")

	os.Mkdir(workspace, 0700)
	config, _ := json.Marshal(map[string]any{"BaseDir": workspace, "Listen": addr, "Encoder": "cpu", "Roots": map[string]any{workerID: map[string]string{"share": base}}})
	os.WriteFile(filepath.Join(dir, "config.json"), config, 0600)
	c := exec.Command(bin)
	c.Dir = dir
	c.Stderr = os.Stderr
	if e = c.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { c.Process.Kill(); c.Wait() }()
	cfg := arrConfig{Address: "https://" + addr, Pair: code}
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
	defer stop()
	var x arrResponse
	for i := 0; i < 30; i++ {
		x, _, e = cfg.call(ctx, arrJob{Op: "test"}, nil)
		if e == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if e != nil || x.State != "Connected" {
		t.Fatal(e, x)
	}
	cfg.SharedRoot = workspace
	if err := cfg.discover(ctx); err != nil {
		t.Fatal(err)
	}
	hostname, _ := os.Hostname()
	uuid, err := os.ReadFile(filepath.Join(dir, "worker-uuid"))
	finished := filepath.Join(workspace, string(uuid), "finished", workerID)
	if err != nil || cfg.Name != hostname || cfg.WorkerID != string(uuid) || cfg.Finished != finished {
		t.Fatal("worker discovery failed", err)
	}
	cfg.SharedRoot = filepath.Join(workspace, string(uuid))
	if err := cfg.discover(ctx); err != nil || cfg.Finished != finished || cfg.SharedRoot != workspace {
		t.Fatal("UUID path normalization", err)
	}
	cfg.SharedRoot, cfg.Finished = "", ""
	if os.Getenv("POOL_TEST") != "" {
		status := cfg.capacity(ctx, arrJob{Op: "convert"})
		if status.Busy || status.FreeSlots != 1 {
			t.Fatal(status)
		}
	}
	bad := cfg
	bad.Pair = wrong
	if _, _, e = bad.call(ctx, arrJob{Op: "test"}, nil); e == nil {
		t.Fatal("old credential accepted")
	}
	a := &App{}
	a.arr.dir = dir
	out := httptest.NewRecorder()
	a.arrAction(out, httptest.NewRequest("POST", "/", nil), arrCommand{Op: "save", Config: cfg})
	if out.Code != 200 || strings.Contains(out.Body.String(), strings.Split(code, ".")[2]) {
		t.Fatal("credential storage")
	}
	many := &App{}
	many.arr.dir = t.TempDir()
	many.arr.Config = arrConfig{Address: "https://first", Pair: "existing"}
	for _, host := range []string{"two", "three", "four", "five", "six", "seven", "eight"} {
		many.arr.Pool = append(many.arr.Pool, arrConfig{Address: "https://" + host, Pair: "existing"})
	}
	ninth := httptest.NewRecorder()
	many.arrAction(ninth, httptest.NewRequest("POST", "/", nil), arrCommand{Op: "addWorker", Config: cfg})
	if ninth.Code != 200 || len(many.arr.Pool) != 8 || many.arr.worker(cfg.Address) == nil {
		t.Fatal("ninth server", ninth.Code, ninth.Body.String())
	}
	f := filepath.Join(base, "sample.mkv")
	if e = exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=size=320x240", "-t", "1", "-c:v", "mpeg4", f).Run(); e != nil {
		t.Fatal(e)
	}
	st, _ := os.Stat(f)
	job := arrJob{Op: "scan", ID: "test", arrItem: arrItem{Path: "sample.mkv", Base: base, Size: st.Size(), Modified: st.ModTime().UnixNano()}}
	x, _, e = cfg.call(ctx, job, func(arrResponse) {})
	if e != nil || x.State != "Eligible" {
		t.Fatal(e, x)
	}
	if os.Getenv("POOL_TEST") != "" {
		// A second instance sees the same media but has a paused queue.
		pausedDir := t.TempDir()
		runPaused := func(args ...string) string {
			cmd := exec.Command(bin, args...)
			cmd.Dir = pausedDir
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatal(err)
			}
			return strings.TrimSpace(string(out))
		}
		runPaused("init")
		pausedCode := runPaused("pair", workerID)
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		host := listener.Addr().String()
		listener.Close()
		if err = os.WriteFile(filepath.Join(pausedDir, "config.json"), []byte(strings.Replace(string(config), addr, host, 1)), 0600); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(pausedDir, "dashboard.json"), []byte(`{"Paused":true}`), 0600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(bin)
		cmd.Dir = pausedDir
		cmd.Env = append(os.Environ(), "BROKKR_STATE="+pausedDir)
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { cmd.Process.Kill(); cmd.Wait() }()
		p := new(App)
		p.arr.dir = t.TempDir()
		p.arr.Config = arrConfig{Address: "https://" + host, Pair: pausedCode, Prefix: dir}
		for range 60 {
			if p.arr.Config.capacity(ctx, job).Reason == "Paused" {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if p.arr.Config.capacity(ctx, job).Reason != "Paused" {
			t.Fatal("primary not paused")
		}
		response := httptest.NewRecorder()
		p.arrAction(response, httptest.NewRequest("POST", "/", nil), arrCommand{Op: "addWorker", Config: cfg})
		if response.Code != 200 || strings.Contains(response.Body.String(), strings.Split(code, ".")[2]) {
			t.Fatal("additional worker")
		}
		p.arr.Jobs = []arrJob{job}
		p.arr.Jobs[0].State = "Queued"
		p.arrStep()
		if j := p.arr.Jobs[0]; j.State != "Eligible" || j.Worker != cfg.Address {
			t.Fatal("routing", j)
		}
		// A single paused worker must receive every job, even while no slot is free.
		one := new(App)
		one.arr.dir = t.TempDir()
		one.arr.Config = p.arr.Config
		for _, path := range []string{"a.mkv", "b.mkv", "c.mkv"} {
			item := job.arrItem
			item.Path = path
			one.arr.add(item, "scan")
		}
		for range 3 {
			one.arrStep()
		}
		if state := one.arr.Config.capacity(ctx, job); state.Waiting != 3 || state.Parallel != 1 || state.Running != 0 {
			t.Fatal("server queue", state)
		}
		for _, pending := range one.arr.Jobs {
			if pending.State != "Waiting" || pending.Position < 1 || pending.JobID == "" || pending.Worker != one.arr.Config.Address {
				t.Fatal("pending", pending)
			}
		}
		one.arr.Jobs[0].retryAt = time.Time{}
		one.arrStep()
		if state := one.arr.Config.capacity(ctx, job); state.Waiting != 3 {
			t.Fatal("duplicate retry", state)
		}
	}
	if os.Getenv("PROFILE_TEST") != "" {
		t.Run("remote fallback without local probe", func(t *testing.T) {
			t.Setenv("PATH", t.TempDir())
			app := new(App)
			app.arr.dir = t.TempDir()
			app.arr.Config = cfg
			app.arr.add(job.arrItem, "scan")
			app.arrStep()
			j := app.arr.Jobs[0]
			if j.Worker != cfg.Address || j.State != "Eligible" {
				t.Fatal(j)
			}
		})
		a := new(App)
		a.arr.dir = t.TempDir()
		a.arr.Config = cfg
		a.arr.add(job.arrItem, "scan")
		a.arr.Jobs[0].ID = job.ID
		a.arr.Profile = conversionProfile{Preset: "universal"}.effective()
		a.arrStep()
		job = a.arr.Jobs[0]
		if job.State != "Eligible" || job.Output == nil || job.Output.Video.Codec != "hevc" {
			t.Fatal("v2 scan", job)
		}
	}

	if os.Getenv("PROFILE_TEST") != "" {
		app, _ := reliabilityFixture(t)

		app.arr.dir = t.TempDir()
		app.arr.Config = cfg
		app.arr.Config.Auto = true
		if err := os.Mkdir(filepath.Join(base, arrStageDir), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(base, "Show"), 0755); err != nil {
			t.Fatal(err)
		}
		input := f
		for _, target := range []string{"Show/test.mkv", "Show/compatible.mp4", "Show/recovery.mp4", "Show/offline.mkv", "Show/filtered.mkv"} {
			if target == "Show/offline.mkv" || target == "Show/filtered.mkv" {
				input = f
			}
			if target == "Show/filtered.mkv" {
				app.arr.Rules.Source = "modern"
			}
			stage := app.arr.stagePath(target)
			if stage == "" {
				t.Fatal("missing stage")
			}
			if err := os.Link(input, filepath.Join(base, stage)); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(filepath.Join(base, stage))
			if err != nil {
				t.Fatal(err)
			}
			app.channels = []Channel{{ID: "c", Base: base, Folder: "Show", Kind: "Video", Episodes: []Episode{{ID: "ep", Status: "Processing", File: target, Managed: info.ModTime().UnixNano()}}}}

			app.arr.enqueueDownload(arrItem{"c", "ep", "title", base, stage, info.Size(), info.ModTime().UnixNano()}, target)
			j := &app.arr.Jobs[len(app.arr.Jobs)-1]
			if target == "Show/recovery.mp4" {
				j.State = "Cancelled"
				w := httptest.NewRecorder()
				app.arrAction(w, httptest.NewRequest("POST", "/", nil), arrCommand{Op: "original", ID: j.ID})
				if w.Code != 200 {
					t.Fatal(w.Body.String())
				}
			} else {
				if target == "Show/compatible.mp4" {
					app.arr.Config.Address = "https://127.0.0.1:1"
				}
				app.arrStep()
				if j.Worker != "" {
					t.Fatal("unexpected remote scan", j)
				}
			}
			if target == "Show/offline.mkv" {
				app.arrStep()
				if j.State != "Waiting" || j.Worker != "" || !strings.Contains(j.Detail, "queued locally") {
					t.Fatal("offline", j)
				}
				if filepath.Dir(stage) != arrStageDir {
					t.Fatal(stage)
				}
				if _, err := os.Stat(filepath.Join(base, target)); !os.IsNotExist(err) {
					t.Fatal("early publish")
				}
				if _, err := os.Stat(filepath.Join(base, stage)); err != nil {
					t.Fatal(err)
				}
				if app.dispatch(false) {
					t.Fatal("retry without delay")
				}
				data, err := os.ReadFile(filepath.Join(app.arr.dir, "arrtranscoder.json"))
				if err != nil {
					t.Fatal(err)
				}
				var saved arrQueue
				if err = json.Unmarshal(data, &saved); err != nil {
					t.Fatal(err)
				}
				app.arr.Jobs = saved.Jobs
				j = &app.arr.Jobs[len(app.arr.Jobs)-1]
				if j.State != "Waiting" || j.Path != stage {
					t.Fatal(j)
				}
				app.arr.Config.Address = cfg.Address
				app.arrStep()
				input = filepath.Join(base, "Show/offline.mp4")
			} else if target == "Show/test.mkv" {
				if j.Op != "convert" || j.State != "Queued" {
					t.Fatal("auto", j)
				}
				if _, err := os.Stat(filepath.Join(base, target)); !os.IsNotExist(err) {
					t.Fatal("early publish")
				}
				app.arrStep()
				input = filepath.Join(base, "Show/test.mp4")
			} else {
				if j.Op != "scan" {
					t.Fatal("unnecessary encoding")
				}
				input = filepath.Join(base, target)
			}
			if j.State != "Complete" {
				t.Fatal("import", j)
			}
			if _, err := os.Stat(input); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(base, stage)); !os.IsNotExist(err) {
				t.Fatal("stage retained")
			}
		}
	}
	job.Op = "convert"
	if os.Getenv("RESUME_TEST") != "" {
		for i, phase := range []string{"Encoding", "Verifying", "Receiving"} {
			t.Run("reconnect "+phase, func(t *testing.T) {
				c := cfg
				if phase == "Verifying" {
					c.Finished = finished
				}
				j := job
				j.Worker = c.Address
				j.Attempt = strings.Repeat(string(rune('A'+i)), 26)
				j.State = "Checking"
				dir := t.TempDir()
				app := new(App)
				app.arr.dir = dir
				app.arr.Config = c
				app.arr.Jobs = []arrJob{j}
				if !app.arr.reserve(&j) {
					t.Fatal("reserve")
				}
				sub, drop := context.WithCancel(ctx)
				defer drop()
				var id string
				_, partial, _ := c.call(sub, j, func(p arrResponse) {
					if id == "" && (p.State == phase || phase == "Verifying" && strings.HasPrefix(p.Detail, "Verifying video")) {
						id = p.JobID
						drop()
					}
				})
				if partial != "" {
					os.Remove(filepath.Join(base, partial))
				}
				if id == "" {
					t.Fatal("phase missing", phase)
				}
				// No source path remains for a second encode. Only reattachment can succeed.
				if err := os.Rename(f, f+".away"); err != nil {
					t.Fatal(err)
				}
				defer os.Rename(f+".away", f)
				restored := new(App)
				restored.arr.loop = true
				restored.startArr(dir)
				saved := restored.arr.Jobs[0]
				if saved.State != "Queued" || saved.Attempt != j.Attempt || saved.Worker != c.Address {
					t.Fatal("lost worker binding")
				}
				for n := 0; n < 2; n++ {
					res, file, err := c.call(ctx, saved, func(arrResponse) {})
					if err != nil || res.State != "Ready" || res.JobID != id || file == "" {
						t.Fatal("replay", res, err)
					}
					os.Remove(filepath.Join(base, file))
					if n == 1 && res.File != "" {
						os.Remove(filepath.Join(finished, res.File))
					}
				}
				if !c.controlAttempt(attemptAction{Token: j.Attempt, Action: "ack"}) {
					t.Fatal("ack")
				}
				res, _, _ := c.call(ctx, saved, func(arrResponse) {})
				if res.State != "Failed" {
					t.Fatal("output survived acknowledgement", res)
				}
			})
		}
	}
	x, tmp, e := cfg.call(ctx, job, func(arrResponse) {})
	if e != nil || x.State != "Ready" {
		t.Fatal(e, x)
	}
	if os.Getenv("SHARED_TEST") != "" {
		shared := cfg
		shared.SharedRoot = workspace
		if err := shared.discover(ctx); err != nil {
			t.Fatal(err)
		}
		if check, _, err := shared.call(ctx, arrJob{Op: "test"}, nil); err != nil || check.State != "Connected" {
			t.Fatal(check, err)
		}
		shared.Finished = base
		if check, _, _ := shared.call(ctx, arrJob{Op: "test"}, nil); check.State == "Connected" {
			t.Fatal("wrong mapping accepted")
		}
		shared.Finished = finished
		staged, local, err := shared.call(ctx, job, func(arrResponse) {})
		if err != nil || staged.State != "Ready" || staged.File == "" {
			t.Fatal(staged, err)
		}
		if _, err = os.Stat(filepath.Join(finished, staged.File)); err != nil {
			t.Fatal(err)
		}
		tmp, x = local, staged
	}
	if e = arrSwap(job, tmp, x, func(string, os.FileInfo) error { return nil }); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(filepath.Join(base, "sample.mp4")); e != nil {
		t.Fatal(e)
	}
	job.Backup = ".arr-test.bak"
	if !job.cleanupOriginal() {
		t.Fatal("original cleanup failed")
	}
	if _, e = os.Stat(filepath.Join(base, ".arr-test.bak")); !os.IsNotExist(e) {
		t.Fatal("original retained", e)
	}
}

func TestOptionalWorker(t *testing.T) {
	a := &App{}
	dir := t.TempDir()
	a.startArr(dir)
	a.arrNew("missing", "missing")
	for _, op := range []string{"linked", "status", "scan"} {
		out := httptest.NewRecorder()
		a.arrAction(out, httptest.NewRequest("POST", "/", nil), arrCommand{Op: op})
		if op == "scan" && out.Code != 400 || op != "scan" && !strings.Contains(out.Body.String(), `"Linked":false`) {
			t.Fatal(out.Body.String())
		}
	}
	files, _ := os.ReadDir(dir)
	if a.arr.loop || a.arr.Config.Auto || len(a.arr.Jobs) != 0 || len(files) != 0 {
		t.Fatal("unconfigured client activated conversion")
	}
}

func TestBrowserRegistration(t *testing.T) {
	a := &App{}
	a.arr.dir = t.TempDir()
	invoke := func(address string) *httptest.ResponseRecorder {
		out := httptest.NewRecorder()
		a.arrAction(out, httptest.NewRequest("POST", "/", nil), arrCommand{Op: "register", Config: arrConfig{Address: address}})
		return out
	}
	if invoke("http://worker").Code != 400 {
		t.Fatal("insecure registration")
	}
	res := invoke("https://worker:8790")
	if res.Code != 200 || a.arr.pending == "" || strings.Contains(res.Body.String(), a.arr.pending) || !strings.Contains(res.Body.String(), "Digest") {
		t.Fatal("invalid handshake")
	}
	out := httptest.NewRecorder()
	a.arrAction(out, httptest.NewRequest("POST", "/", nil), arrCommand{Op: "save", Certificate: "wrong", Digest: "invalid", Config: arrConfig{Address: "https://worker:8790"}})
	if out.Code != 400 || a.arr.Config.Pair != "" {
		t.Fatal("unverified client")
	}
}

func TestOpenTranscoderSettings(t *testing.T) {
	out := httptest.NewRecorder()
	a := &App{}
	a.startArr(t.TempDir())
	r := httptest.NewRequest("POST", "/api", strings.NewReader(`{"Action":"transcoder","Transcoder":{"Op":"status"}}`))
	r.Header.Set("Content-Type", "application/json")
	a.api(out, r)
	if out.Code != 200 || !strings.Contains(out.Body.String(), `"Linked":false`) {
		t.Fatal(out.Code, out.Body.String())
	}
}

func TestLocalVideoAudio(t *testing.T) {
	for _, tool := range []string{"ffprobe", "ffmpeg"} {
		if _, e := exec.LookPath(tool); e != nil {
			t.Skip(e)
		}
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "video.mp4")
	if b, e := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=size=320x240", "-f", "lavfi", "-i", "sine", "-t", "0.3", "-c:v", "mpeg4", "-c:a", "aac", "-ac", "2", path).CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	st, e := os.Stat(path)
	if e != nil {
		t.Fatal(e)
	}
	j := arrJob{arrItem: arrItem{Base: dir, Path: "video.mp4", Size: st.Size(), Modified: st.ModTime().UnixNano()}}
	m := localInspection(context.Background(), j)
	if m == nil || m.Audio != "aac" || m.AudioProfile != "LC" || m.Channels != 2 || m.Height != 240 || m.Tracks != 2 {
		t.Fatal(m)
	}
	j.Size++
	if localInspection(context.Background(), j) != nil {
		t.Fatal("changed source accepted")
	}
}

func TestVideoRules(t *testing.T) {
	app := new(App)
	app.arr.dir = t.TempDir()
	app.arr.Config = arrConfig{Pair: "key", Address: "worker"}
	rules := conversionRules{Source: "modern", MinimumHeight: 1440, VideoOnly: true}
	w := httptest.NewRecorder()
	app.arrAction(w, httptest.NewRequest("POST", "/", nil), arrCommand{Op: "rules", Rules: rules, Config: arrConfig{Auto: true}})
	if w.Code != 200 || !reflect.DeepEqual(app.arr.Rules, rules) || app.arr.stagePath("x.mp4") == "" {
		t.Fatal(w.Body.String())
	}
	if app.arr.stagePath("x.m4a") != "" {
		t.Fatal("audio staged")
	}
	app.arr.Config.Disabled = true
	if app.arr.stagePath("x.mp4") != "" {
		t.Fatal("disabled worker")
	}
	var o outputSpec
	o.Video.Codec = "hevc"
	for _, tc := range []struct {
		codec  string
		height int
		want   bool
	}{{"av1", 2160, true}, {"vp9", 1440, true}, {"av1", 1080, false}, {"h264", 2160, false}} {
		if rules.allows(sourceMedia{Video: tc.codec, Height: tc.height}, &o) != tc.want {
			t.Fatal(tc)
		}
	}
	o.Video.Codec = "copy"
	if rules.allows(sourceMedia{Video: "av1", Height: 2160}, &o) {
		t.Fatal("copy")
	}
	if (conversionRules{Source: "invalid"}).valid() {
		t.Fatal("invalid codec")
	}
}

func TestPodcastConversionScope(t *testing.T) {
	a, _ := reliabilityFixture(t)
	for _, kind := range []string{"Audio", "Video"} {
		a.channels[0].Kind = kind
		a.channels[0].Episodes[0].File = "old/episode.mp4"
		got := a.arrItems("", "")
		if (len(got) == 1) != (kind == "Video") {
			t.Fatal(kind, got)
		}
	}
}

func TestOrderedProfiles(t *testing.T) {
	m := sourceMedia{Video: "av1", Width: 3840, Height: 2160, Duration: 60, Tracks: 1, PixelFormat: "yuv420p"}
	j := arrJob{AutoConvert: true, Profile: conversionProfile{}.effective(), arrItem: arrItem{Base: "/library", Path: "Movies/v.mkv"}}
	j.Rules.Entries = []videoRule{{Folder: "/library/Movie", Preset: "compact"}, {Source: "modern", MinimumHeight: 2160, Preset: "universal"}, {Source: "av1", Preset: "apple"}}
	o, _ := j.plan(m)
	if o == nil || o.Video.Codec != "h264" || j.Profile.Preset != "universal" {
		t.Fatal(o)
	}
	m.Height = 1080
	if o, _ = j.plan(m); o == nil || o.Video.Codec != "hevc" {
		t.Fatal(o)
	}
	m.Video = "vp9"
	if o, _ = j.plan(m); o != nil {
		t.Fatal(o)
	}
	j.Rules.Entries[0].Preset = "unknown"
	if j.Rules.valid() {
		t.Fatal("invalid preset")
	}
}

func TestWorkerRejection(t *testing.T) {
	for _, tc := range []struct {
		code       int
		body, want string
	}{
		{404, "", "/v2/job"}, {405, "", "/v2/job"}, {403, "Client permission denied", "convert permission"}, {403, "Invalid root or file", "media-video-creator"}, {403, "private data", "Access denied"},
	} {
		got := workerRejection(tc.code, strings.NewReader(tc.body), "convert", "media-video-creator")
		if !strings.Contains(got, tc.want) || strings.Contains(got, "private data") {
			t.Fatal(got)
		}
	}
}

func TestActivityTracksFinishedJob(t *testing.T) {
	a := &App{}
	a.arr.dir = t.TempDir()
	a.arr.Jobs = []arrJob{{ID: "active", State: "Encoding"}, {ID: "finished", State: "Complete"}}
	for id, want := range map[string]string{"": "active", "finished": "finished", "missing": ""} {
		w := httptest.NewRecorder()
		a.arrAction(w, httptest.NewRequest("POST", "/", nil), arrCommand{Op: "activity", ID: id})
		var result struct{ Jobs []arrJob }
		if json.Unmarshal(w.Body.Bytes(), &result) != nil || (want == "" && len(result.Jobs) != 0) || (want != "" && (len(result.Jobs) != 1 || result.Jobs[0].ID != want)) {
			t.Fatal(w.Body.String())
		}
	}
}
