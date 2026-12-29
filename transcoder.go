package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

type arrItem struct {
	Channel, Episode, Title, Base, Path string
	Size, Modified                      int64
}
type arrProgress struct {
	Verifier                       string
	Encoder                        string
	Fallback, HardwareDecode       bool
	Duration, Position, FPS, Speed float64
	Bytes                          int64
}
type arrJob struct {
	Stats, VerifyStats                                     *arrProgress
	EncodedAt, VerifyAt, ReceiveAt, FinishedAt, ResultSize int64
	FallbackReason                                         string
	Attempt                                                string
	Rules                                                  conversionRules
	Target                                                 string `json:",omitempty"`
	Output                                                 *outputSpec
	AutoConvert                                            bool
	Profile                                                conversionProfile
	JobID                                                  string
	Position                                               int
	Worker                                                 string
	retryAt                                                time.Time
	arrItem
	ID, Op, State, Detail string
	Percent               int
	VerificationSeen      bool
	Backup                string
	Expires               int64
}
type arrConfig struct {
	SharedRoot, WorkerID, SourceAliases string
	ClientID                            string `json:",omitempty"`
	Name                                string
	Priority                            int
	Disabled                            bool

	Finished              string
	Address, Pair, Prefix string
	Auto                  bool
}
type arrCommand struct {
	Rules               conversionRules
	Profile             conversionProfile
	Certificate, Digest string
	Op, ID              string
	Config              arrConfig
}
type arrQueue struct {
	Actions         []attemptAction
	Rules           conversionRules
	Profile         conversionProfile
	pending, origin string
	deadline        time.Time
	sync.Mutex
	loop   bool
	dir    string
	Config arrConfig
	Jobs   []arrJob
	Paused bool
	Pool   []arrConfig
	active map[string]context.CancelFunc
}

func (j *arrJob) cleanupOriginal() bool {
	if root, e := os.OpenRoot(j.Base); e == nil {
		st, e := root.Lstat(j.Backup)
		if e == nil && st.Mode().IsRegular() && st.ModTime().UnixNano() == j.Modified && st.Size() == j.Size && filepath.Base(j.Backup) == ".arr-"+j.ID+".bak" && root.Remove(j.Backup) == nil {
			j.Backup = ""
			j.Expires = 0
			j.Detail = strings.TrimSuffix(j.Detail, " · Original cleanup pending")
		}
		root.Close()
	}
	return j.Backup == ""
}

type arrResponse struct {
	discardOutput         bool // local decision, never supplied by the worker
	Progress              *arrProgress
	Media                 *sourceMedia
	JobID                 string
	Position              int
	File                  string
	State, Detail, Digest string
	Size                  int64
	Height, Percent       int
}

var workerClientID = regexp.MustCompile("^[a-z][a-z0-9_-]{0,62}$")

func (c arrConfig) clientID() string {
	parts := strings.Split(c.Pair, ".")
	if len(parts) != 3 || !workerClientID.MatchString(parts[0]) || len(parts[2]) < 32 {
		return ""
	}
	return parts[0]
}
func (c arrConfig) client() (*http.Client, string, error) {
	u, e := url.Parse(c.Address)
	parts := strings.Split(c.Pair, ".")
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" || len(parts) != 3 || !workerClientID.MatchString(parts[0]) || len(parts[2]) < 32 || (c.Prefix != "" && !filepath.IsAbs(c.Prefix)) {
		return nil, "", errors.New("Check HTTPS URL and client API key")
	}
	der, e := base64.RawURLEncoding.DecodeString(parts[1])
	if e != nil {
		return nil, "", errors.New("Invalid certificate")
	}
	cert, e := x509.ParseCertificate(der)
	if e != nil || len(cert.DNSNames) != 1 || (cert.DNSNames[0] != "brokkrmedia" && cert.DNSNames[0] != "transcodejetty" && cert.DNSNames[0] != "arrtranscoder") {
		return nil, "", errors.New("Invalid certificate")
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	transport := &http.Transport{DisableKeepAlives: true, ResponseHeaderTimeout: 2 * time.Minute, TLSHandshakeTimeout: 10 * time.Second, TLSClientConfig: &tls.Config{ServerName: cert.DNSNames[0], RootCAs: pool, MinVersion: tls.VersionTLS13}}
	return &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, parts[2], nil
}
func localWait() arrResponse {
	return arrResponse{State: "Waiting", Detail: "No reachable worker · queued locally · automatic retry in 12s"}
}

// Reject malformed responses, but treat excessive growth like a profile skip.
// The worker still owns the output, so discard it without staging it locally.
func (j arrJob) checkOutputSize(x *arrResponse) error {
	if j.Op != "convert" {
		return errors.New("Unexpected conversion output for " + j.Op)
	}
	if x.Size <= 0 {
		return fmt.Errorf("Worker reported empty or invalid output (%d bytes)", x.Size)
	}
	if j.Size <= 0 {
		return fmt.Errorf("Invalid source size (%d bytes)", j.Size)
	}
	const margin = 100 << 20
	if (x.Size-margin-1)/10 >= j.Size {
		x.State = "Skipped"
		x.discardOutput = true
		x.Detail = fmt.Sprintf("Output %.1f MiB exceeds safety limit (10× source %.1f MiB + 100 MiB) · original retained", float64(x.Size)/(1<<20), float64(j.Size)/(1<<20))
	}
	return nil
}

func (c arrConfig) call(ctx context.Context, j arrJob, progress func(arrResponse)) (arrResponse, string, error) {
	var x arrResponse
	fail := func(s string) (arrResponse, string, error) { return arrResponse{}, "", errors.New(s) }
	client, key, e := c.client()
	if e != nil {
		return fail(e.Error())
	}
	rel, _ := c.sourcePath(j)
	share, path, _ := strings.Cut(rel, "/")
	if j.Op != "test" && (!filepath.IsLocal(rel) || path == "") {
		return fail("File outside the configured media root")
	}
	probe := ""
	if c.Finished != "" && j.Op == "test" {
		if !filepath.IsAbs(c.Finished) {
			return fail("Use an fully qualified output path")
		}
		folder, err := os.OpenRoot(c.Finished)
		if err != nil {
			return fail("Cannot open finished folder")
		}
		defer folder.Close()
		probe = rand.Text()
		f, err := folder.OpenFile(".probe-"+probe, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return fail("Cannot write to finished folder")
		}
		defer folder.Remove(".probe-" + probe)
		_, err = f.WriteString(probe)
		if f.Close() != nil || err != nil || folder.Chmod(".probe-"+probe, 0644) != nil {
			return fail("Cannot write folder probe")
		}
	}
	payload := map[string]any{"Shared": c.Finished != "", "Probe": probe, "Op": j.Op, "Root": share, "Path": path, "Size": j.Size, "Modified": j.Modified}
	endpoint := "/v1/job"
	if j.Profile.Preset != "" {
		endpoint = "/v2/job"
		if j.Op == "convert" {
			if j.Output == nil {
				return fail("Scan this file before converting")
			}
			payload["Output"] = j.Output
		}
	}
	b, _ := json.Marshal(payload)
	req, e := http.NewRequestWithContext(ctx, "POST", c.Address+endpoint, bytes.NewReader(b))
	if e != nil {
		return fail("Invalid server URL")
	}

	req.Header.Set("X-Transcode-Client", c.clientID())
	req.Header.Set("X-Arr-Version", "0.1-0091")
	if len(j.Title) > 0 && len(j.Title) <= 1024 {
		req.Header.Set("X-Arr-Title", base64.RawURLEncoding.EncodeToString([]byte(j.Title)))
	}
	if j.Op == "convert" && j.Attempt != "" {
		req.Header.Set("X-Brokkr-Attempt", j.Attempt)
	}
	req.Header.Set("X-Arr-Client", c.clientID()) // Legacy worker
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	r, e := client.Do(req)
	if e != nil {
		var certErr *tls.CertificateVerificationError
		if (j.AutoConvert || j.Attempt != "") && ctx.Err() == nil && !errors.As(e, &certErr) {
			return localWait(), "", nil
		}
		return fail("Worker unreachable or certificate mismatch")
	}
	defer r.Body.Close()
	if endpoint == "/v2/job" && (r.StatusCode == 404 || r.StatusCode == 403 || r.StatusCode == 405) {
		return fail(workerRejection(r.StatusCode, r.Body, j.Op, share))
	}
	if j.AutoConvert && (r.StatusCode == 502 || r.StatusCode == 503 || r.StatusCode == 504 || r.StatusCode == 429) {
		return localWait(), "", nil
	}
	if r.StatusCode != 200 {
		return fail(fmt.Sprintf("Worker rejected request (HTTP %d)", r.StatusCode))
	}
	reader := bufio.NewReaderSize(r.Body, 16384)
	for {
		line, e := reader.ReadSlice('\n')
		x = arrResponse{}
		if e != nil && j.Attempt != "" && ctx.Err() == nil && r.Header.Get("X-Brokkr-Resume") == "1" {
			return localWait(), "", nil
		}
		if e != nil || json.Unmarshal(line, &x) != nil {
			return fail("Worker disconnected")
		}
		if x.State != "Encoding" {
			break
		}
		progress(x)
	}
	if probe != "" && x.State == "Connected" && x.File != probe {
		return fail("Worker does not support shared folders")
	}
	if j.Profile.Preset != "" && j.Op == "scan" && x.State == "Inspected" && x.Media == nil {
		return fail("Worker returned no media metadata")
	}
	if x.State != "Ready" {
		return x, "", nil
	}
	if err := j.checkOutputSize(&x); err != nil || x.discardOutput {
		return x, "", err
	}
	var source io.Reader = reader
	if c.Finished != "" {
		if !strings.HasPrefix(x.File, "brokkr-") || !strings.HasSuffix(x.File, ".mp4") || filepath.Base(x.File) != x.File {
			return fail("Invalid finished filename")
		}
		folder, err := os.OpenRoot(c.Finished)
		if err != nil {
			return fail("Cannot open finished folder")
		}
		defer folder.Close()
		st, err := folder.Lstat(x.File)
		if err != nil || !st.Mode().IsRegular() || st.Size() != x.Size {
			return fail("Finished file missing or changed")
		}
		finished, err := folder.Open(x.File)
		if err != nil {
			return fail("Cannot read finished video")
		}
		defer finished.Close()
		source = finished
	}
	progress(arrResponse{State: "Receiving", Size: x.Size, JobID: x.JobID, Detail: "Receiving MP4"})
	root, e := os.OpenRoot(j.Base)
	if e != nil {
		return fail("Storage unavailable")
	}
	defer root.Close()
	tmp := filepath.Join(filepath.Dir(j.Path), ".arr-"+rand.Text()+".part")
	f, e := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return fail("Cannot stage output")
	}
	h := sha256.New()
	writer := io.MultiWriter(f, h)
	for received := int64(0); received < x.Size; {
		var n int64
		n, e = io.CopyN(writer, source, min(int64(4<<20), x.Size-received))
		if e != nil {
			break
		}
		received += n
		progress(arrResponse{State: "Receiving", Size: x.Size, JobID: x.JobID, Percent: min(99, int(100*received/x.Size)), Detail: "Receiving MP4"})
	}
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil && c.Finished == "" && ctx.Err() == nil && j.Attempt != "" && r.Header.Get("X-Brokkr-Resume") == "1" && (errors.Is(e, io.ErrUnexpectedEOF) || errors.Is(e, io.EOF)) {
		root.Remove(tmp)
		return localWait(), "", nil
	}
	if e != nil || ce != nil || hex.EncodeToString(h.Sum(nil)) != x.Digest {
		root.Remove(tmp)
		return fail("Transfer verification failed")
	}
	return x, tmp, nil
}
func (q *arrQueue) save() error {
	b, e := json.Marshal(q)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(q.dir, ".arr-config-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), filepath.Join(q.dir, "arrtranscoder.json"))
}
func (a *App) startArr(dir string) {
	q := &a.arr
	q.dir = dir
	b, e := os.ReadFile(filepath.Join(dir, "arrtranscoder.json"))
	if e == nil {
		if json.Unmarshal(b, q) != nil {
			q.Config = arrConfig{}
			q.dir = ""
			return
		}
		for i := range q.Jobs {
			j := &q.Jobs[i]
			switch j.State {
			case "Encoding", "Receiving", "Checking", "Importing":
				j.State = "Queued"
			}
		}
	} else if !os.IsNotExist(e) {
		q.dir = ""
		return
	}
	q.Lock()
	a.startConversionLoopLocked()
	q.Unlock()
}
func (a *App) startConversionLoopLocked() {
	q := &a.arr
	if q.loop || (q.Config.Pair == "" && len(q.Jobs) == 0) {
		return
	}
	q.loop = true
	go func() {
		for {
			time.Sleep(time.Second)
			q.Lock()
			q.flushActions()
			if q.Config.Pair == "" {
				pending := false
				for _, j := range q.Jobs {
					if j.Backup != "" && j.Expires > 0 {
						pending = true
						break
					}
				}
				if !pending {
					q.loop = false
					q.Unlock()
					return
				}
			}
			q.Unlock()
			// Pace submissions without tying them to the number of running conversions.
			for a.dispatch(true) {
				time.Sleep(50 * time.Millisecond)
			}
		}
	}()
}
func (q *arrQueue) add(item arrItem, op string) {
	if !filepath.IsLocal(item.Path) || !arrVideo(item.Path) {
		return
	}
	for i := range q.Jobs {
		j := &q.Jobs[i]
		if j.Base == item.Base && j.Path == item.Path && j.Modified == item.Modified && j.Size == item.Size && j.State != "Cancelled" && j.State != "Failed" {
			if (j.State == "Eligible" || j.State == "Skipped") && j.Profile != q.Profile.effective() {
				j.inspect(q.Profile, op == "convert")
			}
			return
		}
	}
	job := arrJob{ID: rand.Text(), arrItem: item}
	job.inspect(q.Profile, op == "convert")
	if job.AutoConvert {
		job.Rules = q.Rules
	}
	q.Jobs = append(q.Jobs, job)
}
func arrVideo(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".mkv", ".webm", ".mov", ".m4v":
		return true
	}
	return false
}

const arrStageDir = ".podarr-transcoding"

func ensureStage(root *os.Root) error {
	if err := root.Mkdir(arrStageDir, 0755); err != nil && !os.IsExist(err) {
		return err
	}
	if st, err := root.Lstat(arrStageDir); err != nil || !st.IsDir() {
		return errors.New("Invalid conversion staging directory")
	}
	return nil
}

// Keep new videos out of the visible library until the profile decision and import.
func (q *arrQueue) stagePath(target string) string {
	q.Lock()
	defer q.Unlock()
	if !q.automaticEnabled() || !arrVideo(target) {
		return ""
	}
	return filepath.Join(arrStageDir, ".arr-incoming-"+rand.Text()+filepath.Ext(target))
}

func (q *arrQueue) enqueueDownload(item arrItem, target string) {
	q.Lock()
	defer q.Unlock()
	j := arrJob{ID: rand.Text(), arrItem: item, Target: target}
	j.inspect(q.Profile, true)
	j.Rules = q.Rules
	q.Jobs = append(q.Jobs, j)
	if q.save() != nil {
		q.Paused = true
		q.Jobs[len(q.Jobs)-1].Detail = "Cannot save queue · staged file retained"
	}
}

func (j arrJob) libraryPath() string {
	if j.Target != "" {
		return j.Target
	}
	return j.Path
}

func (a *App) arrNew(channel, episode string) {
	q := &a.arr
	q.Lock()
	enabled := q.automaticEnabled()
	q.Unlock()
	if !enabled {
		return
	}
	items := a.arrItems(channel, episode)
	q.Lock()
	defer q.Unlock()
	if q.automaticEnabled() {
		for _, item := range items {
			q.add(item, "convert")
		}
		if q.save() != nil {
			q.Paused = true
		}
	}
}
func (a *App) arrAction(w http.ResponseWriter, req *http.Request, c arrCommand) {
	q := &a.arr
	if q.dir == "" {
		http.Error(w, "Cannot read BrokkrMedia queue", 503)
		return
	}
	if c.Op == "routePreview" {
		var folders, early, after []string
		a.Lock()
		for _, c := range a.channels {
			base := c.Base
			if c.Kind != "Video" {
				continue
			}
			if base == "" && a.media != nil {
				base = a.media.Name()
			}
			if filepath.IsAbs(base) {
				folders = append(folders, filepath.Join(base, c.Folder))
			}
		}

		var cfg connectionConfig
		if b, err := os.ReadFile(filepath.Join(a.data, "connect.json")); err == nil && json.Unmarshal(b, &cfg) == nil {
			if cfg.Plex != "" {
				after = append(after, "Plex")
			}
			if cfg.Jellyfin != "" && cfg.JellyfinToken != "" {
				after = append(after, "Jellyfin")
			}
		}

		a.Unlock()
		slices.Sort(folders)
		json.NewEncoder(w).Encode(map[string]any{"Folders": slices.Compact(folders), "Download": early, "Import": after})
		return
	}
	var items []arrItem
	if c.Op == "scan" {
		q.Lock()
		linked := q.Config.Pair != ""
		q.Unlock()
		if linked {
			items = a.arrItems("", "")
		}
	}
	q.Lock()
	defer q.Unlock()
	fail := func(s string) { http.Error(w, s, 400) }
	previousRules := q.Rules
	previousProfile := q.Profile
	previous := q.Config
	previousPool := slices.Clone(q.Pool)
	var statuses []workerStatus
	note := ""
	switch c.Op {
	case "register":
		address := strings.TrimRight(strings.TrimSpace(c.Config.Address), "/")
		u, e := url.Parse(address)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			fail("Enter the HTTPS worker address")
			return
		}
		if len(q.active) > 0 {
			fail("Pause conversions first")
			return
		}
		q.pending = rand.Text() + rand.Text()
		q.origin = address
		q.deadline = time.Now().Add(5 * time.Minute)
		json.NewEncoder(w).Encode(map[string]string{"Digest": fmt.Sprintf("%x", sha256.Sum256([]byte(q.pending))), "ID": arrName})
		return
	case "original":
		var job arrJob
		for i := range q.Jobs {
			j := &q.Jobs[i]
			if j.ID == c.ID && j.Target != "" && (j.State == "Failed" || j.State == "Cancelled") && q.active[j.ID] == nil {
				job = *j
				j.State = "Importing"
				break
			}
		}
		if job.ID == "" {
			fail("Wait for the remote job to stop before importing")
			return
		}
		q.Unlock()
		err := a.arrInstall(job, job.Path, arrResponse{Size: job.Size})
		q.Lock()
		for i := range q.Jobs {
			j := &q.Jobs[i]
			if j.ID != job.ID {
				continue
			}
			if err != nil {
				j.State = "Failed"
				j.Detail = err.Error()
				break
			}
			j.State = "Complete"
			q.release(j, "cancel")
			j.Detail = "Imported original"
			j.Percent = 100
			j.Backup = filepath.Join(filepath.Dir(job.Path), ".arr-"+job.ID+".bak")
			j.Expires = time.Now().Unix()
			j.cleanupOriginal()
			break
		}
	case "activity":
		type server struct{ Address, Name string }
		var servers []server
		for _, cfg := range append([]arrConfig{q.Config}, q.Pool...) {
			servers = append(servers, server{cfg.Address, cfg.Name})
		}
		var jobs []arrJob
		for _, j := range q.Jobs {
			if c.ID != "" && c.ID == j.ID {
				jobs = append(jobs, j)
				break
			}
			if c.ID != "" {
				continue
			}
			switch j.State {
			case "Complete", "Eligible", "Skipped":
				continue
			case "Failed", "Cancelled":
				if j.Target == "" {
					continue
				}
			}
			jobs = append(jobs, j)
		}
		json.NewEncoder(w).Encode(map[string]any{"Linked": q.Config.Pair != "", "Servers": servers, "Jobs": jobs, "Paused": q.Paused})
		return
	case "linked":
		json.NewEncoder(w).Encode(map[string]bool{"Linked": q.Config.Pair != ""})
		return
	case "status":
	case "capacity":
		if q.Config.Pair == "" {
			fail("Connect a worker first")
			return
		}
		pool := append([]arrConfig{q.Config}, q.Pool...)
		q.Unlock()
		statuses = poolStatus(req.Context(), pool, arrJob{Op: "convert"})
		q.Lock()
	case "profile":
		if !c.Profile.valid() {
			fail("Invalid conversion profile")
			return
		}
		q.Profile = c.Profile.effective()
	case "rules":
		if !c.Rules.valid() {
			fail("Invalid video conversion rules")
			return
		}
		if c.Config.Auto && q.Config.Pair == "" {
			fail("Connect a worker first")
			return
		}
		q.Rules = c.Rules
		q.Config.Auto = c.Config.Auto
	case "automatic":
		if q.Config.Pair == "" {
			fail("Connect a worker first")
			return
		}
		q.Config.Auto = c.Config.Auto
	case "toggleWorker":
		target := q.worker(c.ID)
		if target == nil {
			fail("Worker not found")
			return
		}
		target.Disabled = c.Config.Disabled
	case "removeWorker":
		if len(q.active) > 0 {
			fail("Pause conversions first")
			return
		}
		if q.Config.Address == c.ID {
			if len(q.Pool) == 0 {
				q.Config = arrConfig{}
				q.Paused = true
			} else {
				auto := q.Config.Auto
				q.Config = q.Pool[0]
				q.Config.Auto = auto
				q.Pool = q.Pool[1:]
			}
			break
		}
		for i, worker := range q.Pool {
			if worker.Address == c.ID {
				q.Pool = append(q.Pool[:i:i], q.Pool[i+1:]...)
				break
			}
		}
	case "createWorker", "test", "save", "addWorker":
		if c.Op == "createWorker" {
			if q.Config.Pair != "" {
				fail("Worker list changed. Reload the page.")
				return
			}
			c.Op = "save"
		}
		cfg := c.Config
		cfg.WorkerID, cfg.SourceAliases = "", ""
		if cfg.Priority < 0 || cfg.Priority > 100 {
			fail("Check priority (1–100)")
			return
		}
		if c.ID != "" && q.worker(c.ID) == nil {
			fail("Worker no longer exists")
			return
		}
		cfg.Address = strings.TrimRight(strings.TrimSpace(cfg.Address), "/")
		cfg.ClientID = ""
		cfg.Pair = strings.TrimSpace(cfg.Pair)
		if c.Certificate != "" {
			if q.pending == "" || q.origin != cfg.Address || time.Now().After(q.deadline) || c.Digest != fmt.Sprintf("%x", sha256.Sum256([]byte(q.pending))) {
				fail("Registration expired. Connect again.")
				return
			}
			cfg.Pair = arrName + "." + c.Certificate + "." + q.pending
		}
		if cfg.Pair == "" {
			saved := q.worker(cfg.Address)
			if saved == nil || c.Op == "addWorker" || c.ID != "" && c.ID != cfg.Address {
				fail("Pair this worker separately")
				return
			}
			cfg.Pair = saved.Pair
		}
		ctx, cancel := context.WithTimeout(req.Context(), 15*time.Second)
		defer cancel()
		q.Unlock()
		e := cfg.discover(ctx)
		var x arrResponse
		if e == nil {
			x, _, e = cfg.call(ctx, arrJob{Op: "test"}, nil)
		}
		q.Lock()
		if e != nil {
			fail(e.Error())
			return
		}
		if x.State != "Connected" {
			if x.Detail != "" {
				fail(x.Detail)
			} else {
				fail("Test failed")
			}
			return
		}
		note = cfg.Name + " · " + x.Detail
		if cfg.Finished != "" {
			note += " · " + cfg.Finished
		}
		if c.Op == "save" || c.Op == "addWorker" {
			if len(q.active) > 0 || q.Config != previous || !slices.Equal(q.Pool, previousPool) || c.Certificate != "" && cfg.Pair != arrName+"."+c.Certificate+"."+q.pending {
				fail("Worker settings changed or queue active. Pause and retry.")
				return
			}
			for _, other := range q.Pool {
				if other.Address == cfg.Address && c.ID != other.Address {
					fail("Worker already paired")
					return
				}
			}
		}
		if c.Op == "save" && c.ID != "" {
			if cfg.Address == q.Config.Address && c.ID != cfg.Address {
				fail("Worker already paired")
				return
			}
			saved := q.worker(c.ID)
			cfg.Auto = saved.Auto
			*saved = cfg
			q.pending = ""
		} else if c.Op == "addWorker" {
			if q.Config.Pair == "" || q.Config.Address == cfg.Address {
				fail("Use a different worker address.")
				return
			}
			q.Pool = append(q.Pool, cfg)
			q.pending = ""
		} else if c.Op == "save" {
			if len(q.active) > 0 {
				fail("Pause active conversion before changing server")
				return
			}
			if q.Config.Pair == "" && len(q.Jobs) == 0 {
				q.Paused = false
			}
			q.Config = cfg
			q.pending = ""
		}
	case "disconnect":
		if len(q.active) > 0 {
			fail("Pause first")
			return
		}
		q.pending = ""
		q.Config = arrConfig{}
		q.Pool = nil
		q.Paused = true
	case "scan":
		if q.Config.Pair == "" {
			fail("Connect a worker first")
			return
		}
		for _, item := range items {
			q.add(item, "scan")
		}
	case "pause":
		q.Paused = true
		for _, cancel := range q.active {
			cancel()
		}
	case "resume":
		q.Paused = false
	case "convert", "cancel", "retry", "first":
		for i := range q.Jobs {
			j := &q.Jobs[i]
			if j.ID != c.ID && !(c.ID == "all" && c.Op == "convert") {
				continue
			}
			switch c.Op {
			case "convert":
				if j.State == "Eligible" {
					if j.Output == nil || j.Profile != q.Profile.effective() {
						j.inspect(q.Profile, true)
						j.Rules = conversionRules{}
					} else {
						j.Op = "convert"
						j.State = "Queued"
						j.JobID = ""
					}
				}
			case "cancel":
				if j.State == "Importing" || j.State == "Complete" {
					continue
				}
				if j.State == "Queued" || j.State == "Waiting" || q.active[j.ID] != nil {
					j.State = "Cancelled"
					q.release(j, "cancel")
					if q.active[j.ID] != nil {
						q.active[j.ID]()
					}
				}
			case "retry":
				if (j.State == "Failed" || j.State == "Cancelled") && q.active[j.ID] == nil {
					j.FinishedAt = 0
					j.ReceiveAt = 0
					if j.Attempt == "" {
						j.Stats, j.VerifyStats = nil, nil
						j.FallbackReason = ""
						j.EncodedAt, j.VerifyAt, j.ResultSize = 0, 0, 0
						j.JobID = ""
						j.Worker = ""
					}
					j.Percent = 0
					j.VerificationSeen = false
					j.Position = 0
					j.retryAt = time.Time{}
					j.State = "Queued"
					j.Detail = ""
				}
			case "first":
				if j.State == "Queued" || j.State == "Waiting" {
					job := *j
					copy(q.Jobs[1:i+1], q.Jobs[:i])
					q.Jobs[0] = job
				}
				break
			}
		}
	default:
		fail("Unknown command")
		return
	}
	if c.Op != "capacity" && c.Op != "status" && c.Op != "test" && q.save() != nil {
		q.Paused = true
		q.Config = previous
		q.Rules = previousRules
		q.Profile = previousProfile
		q.Pool = previousPool
		fail("Cannot save queue")
		return
	}
	q.flushActions()
	if c.Op == "save" {
		a.startConversionLoopLocked()
	}
	cfg := q.Config
	cfg.ClientID = cfg.clientID()
	cfg.Pair = ""
	var addresses []string
	var servers []arrConfig
	if q.Config.Pair != "" {
		servers = append([]arrConfig{q.Config}, q.Pool...)
		for i := range servers {
			servers[i].ClientID = servers[i].clientID()
			servers[i].Pair = ""
			servers[i].Priority = servers[i].rank()
		}
	}
	for _, other := range q.Pool {
		addresses = append(addresses, other.Address)
	}
	json.NewEncoder(w).Encode(map[string]any{"Rules": q.Rules, "Profile": q.Profile.effective(), "Servers": servers, "Workers": addresses, "Capacity": statuses, "Config": cfg, "Linked": q.Config.Pair != "", "Jobs": q.Jobs, "Paused": q.Paused, "Note": note})
}
func (a *App) arrStep() { a.dispatch(false) }
func (a *App) dispatch(async bool) bool {
	q := &a.arr
	q.Lock()
	for i := range q.Jobs {
		j := &q.Jobs[i]
		if j.Backup != "" && j.Expires > 0 && time.Now().Unix() >= j.Expires {
			if j.cleanupOriginal() {
				q.save()
			}
		}
	}
	pool := q.enabledWorkers()
	if q.Paused || len(pool) == 0 {
		q.Unlock()
		return false
	}
	var job arrJob
	scanning := 0
	for _, j := range q.Jobs {
		if j.Op == "scan" && j.Profile.Preset != "" && q.active[j.ID] != nil {
			scanning++
		}
	}
nextJob:
	for _, j := range q.Jobs {
		if (j.Op == "scan" && j.Profile.Preset != "" && scanning >= 2) || q.active[j.ID] != nil || time.Now().Before(j.retryAt) {
			continue
		}
		if j.State == "Queued" || j.State == "Waiting" {
			for _, other := range q.Jobs {
				if q.active[other.ID] != nil && other.Base == j.Base && other.Path == j.Path {
					continue nextJob
				}
			}
			job = j
			break
		}
	}
	if job.ID == "" {
		q.Unlock()
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
	if q.active == nil {
		q.active = map[string]context.CancelFunc{}
	}
	q.active[job.ID] = cancel
	q.Unlock()
	run := func() { defer cancel(); a.runRemoteJob(ctx, job, pool) }
	if async {
		go run()
	} else {
		run()
	}
	return true
}
func (a *App) runRemoteJob(ctx context.Context, job arrJob, pool []arrConfig) {
	q := &a.arr
	update := func(x arrResponse) {
		q.Lock()
		defer q.Unlock()
		for i := range q.Jobs {
			j := &q.Jobs[i]
			if j.ID == job.ID && j.State != "Cancelled" {
				j.State = x.State
				j.Worker = job.Worker
				j.Percent = x.Percent
				now := time.Now().Unix()
				if x.Size > 0 {
					j.ResultSize = x.Size
				}
				if x.State == "Receiving" && j.ReceiveAt == 0 {
					j.ReceiveAt = now
				}
				if x.State == "Encoding" {
					if strings.HasPrefix(x.Detail, "Verifying video and audio · ") {
						if j.VerifyAt == 0 {
							j.VerifyAt = now
						}
						j.VerifyStats = x.Progress
					} else {
						if strings.Contains(x.Detail, "CPU fallback") {
							j.FallbackReason = x.Detail
							j.VerifyAt = 0
							j.VerifyStats = nil
							j.VerificationSeen = false
							j.EncodedAt = 0
						}
						if j.EncodedAt == 0 {
							j.EncodedAt = now
						}
						if x.Progress != nil {
							j.Stats = x.Progress
						}
					}
				}
				if x.State == "Encoding" && strings.HasPrefix(x.Detail, "Verifying video and audio · ") {
					j.VerificationSeen = true
				}
				j.Position = x.Position
				if x.JobID != "" && j.JobID != x.JobID {
					j.JobID = x.JobID
					// The persisted attempt already protects the gap before the first response.
					if j.Attempt != "" {
						q.save()
					}
				}
				if x.Detail != "" {
					j.Detail = x.Detail
				}
				break
			}
		}
	}
	var x arrResponse
	var tmp string
	var e error
	var cfg arrConfig
	local := job.Op == "scan" && job.Profile.Preset != "" && job.State != "Waiting"
	if local {
		job.Worker = ""
		update(arrResponse{State: "Checking", Detail: "Inspecting locally with ffprobe"})
		if media := localInspection(ctx, job); media != nil {
			x = arrResponse{State: "Inspected", Media: media}
		}
	}
	if x.Media == nil && ctx.Err() == nil {
		// Waiting jobs retry the same server to retain their position in its queue.
		index := -1
		if job.Attempt == "" && len(pool) == 1 && !job.AutoConvert {
			index = 0
		} else if job.State == "Waiting" || job.Attempt != "" {
			for i, c := range pool {
				if c.Address == job.Worker {
					index = i
					break
				}
			}
		}
		if index < 0 && job.Attempt == "" {
			job.Worker = ""
			update(arrResponse{State: "Checking", Detail: "Checking worker capacity"})
			index = routeWorker(pool, poolStatus(ctx, pool, job))
		}
		if index < 0 {
			x = localWait()
		} else if ctx.Err() == nil {
			cfg = pool[index]
			job.Worker = cfg.Address
			update(arrResponse{State: "Checking", Detail: "Submitting to BrokkrMedia"})
			if job.Op == "convert" && job.Attempt == "" {
				job.Attempt = rand.Text()
			}
			if job.Attempt != "" && !q.reserve(&job) {
				e = errors.New("Cannot save conversion assignment")
			} else {
				x, tmp, e = cfg.call(ctx, job, update)
			}
			if x.State == "Waiting" && (x.Detail == "Queue full" || x.Detail == localWait().Detail && job.JobID == "" && job.Attempt == "") {
				job.Worker = ""
			}
		}
	}
	if tmp != "" {
		defer func() {
			if r, err := os.OpenRoot(job.Base); err == nil {
				defer r.Close()
				r.Remove(tmp)
			}
		}()
	}
	q.Lock()
	var decision *outputSpec
	if e == nil && x.State == "Inspected" && job.Op == "scan" && x.Media != nil {
		decision, x.Detail = job.plan(*x.Media)
		if job.Worker == "" {
			x.Detail = "Local scan · " + x.Detail
		} else {
			x.Detail = "Remote scan · " + x.Detail
		}
		x.State = "Eligible"
		if decision == nil {
			x.State = "Skipped"
		}
	}
	if tmp != "" && job.Profile.Preset != "" && x.Size > job.Size && (!job.Profile.AllowLarger || job.Profile.MaxGrowth > 0 && float64(x.Size-job.Size)*100 > float64(job.Size)*float64(job.Profile.MaxGrowth)) {
		x.State = "Skipped"
		x.Detail = "Output larger than source · original retained"
	}
	original := job.Target != "" && x.State == "Skipped"
	if ctx.Err() == nil && e == nil && (original || tmp != "" && x.State != "Skipped") {
		for i := range q.Jobs {
			if q.Jobs[i].ID == job.ID {
				q.Jobs[i].State = "Importing"
			}
		}
		q.Unlock()
		if original {
			input := x
			input.Size = job.Size
			e = a.arrInstall(job, job.Path, input)
		} else {
			e = a.arrInstall(job, tmp, x)
		}
		q.Lock()
		if e == nil {
			if tmp != "" && cfg.Finished != "" && x.File != "" {
				if folder, err := os.OpenRoot(cfg.Finished); err == nil {
					if folder.Remove(x.File) != nil {
						x.Detail += " · Finished copy retained"
					}
					folder.Close()
				}
			}
			if x.State != "Skipped" || original {
				x.State = "Complete"
				x.Percent = 100
			}
		}
	}
	for i := range q.Jobs {
		j := &q.Jobs[i]
		if j.ID != job.ID {
			continue
		}
		if x.State == "Complete" && (tmp != "" || original) && e == nil {
			j.Backup = filepath.Join(filepath.Dir(job.Path), ".arr-"+job.ID+".bak")
			j.Expires = time.Now().Unix()
			if !j.cleanupOriginal() {
				x.Detail += " · Original cleanup pending"
			}
		} else if j.State == "Cancelled" {
			break
		} else if q.Paused || ctx.Err() == context.Canceled {
			x.State = "Queued"
			x.Detail = "Paused"
		} else if ctx.Err() != nil {
			x.State = "Failed"
			x.Detail = ctx.Err().Error()
		} else if e != nil {
			x.State = "Failed"
			x.Detail = e.Error()
		}
		if x.State == "Eligible" && decision != nil {
			j.Profile = job.Profile
			j.Output = decision
			if job.AutoConvert {
				j.Op = "convert"
				job.Worker = ""
				x.Position = 0
				x.Percent = 0
				x.State = "Queued"
				j.JobID = ""
				x.JobID = ""
			}
		}
		j.State = x.State
		if job.Worker == "" {
			j.Attempt = ""
		}
		j.Worker = job.Worker
		if x.State == "Complete" || x.State == "Skipped" {
			if x.discardOutput {
				q.release(j, "cancel")
			} else {
				q.release(j, "ack")
			}
		}
		if x.State == "Cancelled" {
			q.release(j, "cancel")
		}
		if x.State == "Waiting" {
			j.retryAt = time.Now().Add(12 * time.Second)
		}
		j.Detail = x.Detail
		j.Percent = x.Percent
		if x.State != "Waiting" {
			j.FinishedAt = time.Now().Unix()
		}
		j.Position = x.Position
		if x.JobID != "" {
			j.JobID = x.JobID
		}
		break
	}
	delete(q.active, job.ID)

	if q.save() != nil {
		q.Paused = true
	} else {
		q.flushActions()
	}
	q.Unlock()

}

func arrSwap(j arrJob, tmp string, x arrResponse, commit func(string, os.FileInfo) error) error {
	root, e := os.OpenRoot(j.Base)
	if e != nil {
		return e
	}
	defer root.Close()
	st, e := root.Lstat(j.Path)
	if e != nil || !st.Mode().IsRegular() || st.ModTime().UnixNano() != j.Modified || st.Size() != j.Size {
		return errors.New("Original changed during conversion")
	}
	fresh, e := root.Lstat(tmp)
	if e != nil || !fresh.Mode().IsRegular() || fresh.Size() != x.Size {
		return errors.New("Staged copy missing")
	}
	if e = root.Chmod(tmp, st.Mode().Perm()&0666); e != nil {
		return e
	}
	target := strings.TrimSuffix(j.libraryPath(), filepath.Ext(j.libraryPath())) + ".mp4"
	if tmp == j.Path || strings.EqualFold(filepath.Ext(j.libraryPath()), ".mp4") {
		target = j.libraryPath()
	}
	backup := filepath.Join(filepath.Dir(j.Path), ".arr-"+j.ID+".bak")
	if e = root.Link(j.Path, backup); e != nil {
		return errors.New("Cannot retain original backup")
	}
	if target == j.Path {
		e = root.Rename(tmp, target)
	} else {
		e = root.Link(tmp, target)
		if e == nil {
			if e = root.Remove(j.Path); e != nil {
				root.Remove(target)
			}
		}
	}
	if e != nil {
		root.Remove(backup)
		return errors.New("Cannot install MP4. Check permissions and naming conflicts")
	}
	if e = commit(target, fresh); e != nil {
		if target == j.Path {
			root.Rename(backup, j.Path)
		} else if root.Link(backup, j.Path) == nil {
			root.Remove(target)
			root.Remove(backup)
		}
		return errors.New("Library update failed. Check original and backup")
	}
	return nil
}

const arrName = "podarr"

func (a *App) arrItems(channel, episode string) []arrItem {
	a.Lock()
	defer a.Unlock()
	var list []arrItem
	for _, c := range a.channels {
		if channel != "" && c.ID != channel || c.Kind != "Video" {
			continue
		}
		base := c.Base
		if base == "" {
			base = a.media.Name()
		}
		for _, v := range c.Episodes {
			if episode != "" && v.ID != episode || v.Status != "Downloaded" || !arrVideo(v.File) || v.Managed == 0 {
				continue
			}
			list = append(list, arrItem{c.ID, v.ID, c.Title + " · " + v.Title, base, v.File, v.Size, v.Managed})
		}
	}
	return list
}
func (a *App) arrInstall(j arrJob, tmp string, x arrResponse) error {
	a.Lock()
	defer a.Unlock()
	c := a.find(j.Channel)
	if c == nil {
		return errors.New("Podcast removed")
	}
	base := c.Base
	if base == "" {
		base = a.media.Name()
	}
	v := c.episode(j.Episode)
	if v == nil || base != j.Base || v.File != j.libraryPath() || v.Managed != j.Modified || (j.Target == "" && v.Status != "Downloaded" || j.Target != "" && v.Status != "Processing") {
		return errors.New("Library item changed")
	}
	if j.Target != "" {
		root, err := os.OpenRoot(base)
		if err != nil {
			return err
		}
		defer root.Close()
		if err = root.MkdirAll(filepath.Dir(j.Target), 0755); err != nil {
			return err
		}
	}
	return arrSwap(j, tmp, x, func(path string, st os.FileInfo) error {
		old := *v
		v.Status = "Downloaded"
		v.File = path
		v.Size = st.Size()
		v.Received = v.Size
		v.Managed = st.ModTime().UnixNano()
		if err := a.save(); err != nil {
			*v = old
			return err
		}
		a.syncWorker.dirty.Store(true)
		if j.Target != "" && a.prefs.Sidecars {
			if r, err := a.channelRoot(c.Base); err == nil {
				sidecar(r, c, v)
				r.Close()
			}
		}
		if j.Target != "" && a.prune(c) {
			a.save()
		}
		go a.notifyMedia(c.Title+" · "+v.Title, "Downloaded", c.Kind)
		return nil
	})
}

// Only show known worker errors. Proxy responses may contain private data.
func workerRejection(code int, body io.Reader, op, root string) string {
	prefix := fmt.Sprintf("BrokkrMedia %s · HTTP %d · ", op, code)
	if code == 404 || code == 405 {
		return prefix + "POST /v2/job unavailable. Update BrokkrMedia or check the proxy route."
	}
	msg, _ := io.ReadAll(io.LimitReader(body, 128))
	switch strings.TrimSpace(string(msg)) {
	case "Client permission denied":
		return prefix + "Check this client's " + op + " permission under Clients."
	case "Invalid root or file":
		return prefix + "Check the source mapping for " + root + " and the file extension."
	}
	return prefix + "Access denied. Check the worker and proxy logs."
}
