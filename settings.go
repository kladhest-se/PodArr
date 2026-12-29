package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

type LibrarySettings struct {
	Root, Folder, File, Season string
	Parallel, Keep             int
	Monitor, Seasons           bool
}
type PodcastProfile struct {
	ID                  string
	Name, Kind, Convert string
	Bitrate, Height     int
}

type Settings struct {
	Profiles                                                   []PodcastProfile
	AudioProfile, VideoProfile                                 string
	YouTubeCache, YouTubeLookupGap, AppleCache, AppleLookupGap *int `json:",omitempty"`
	YouTubeDelay                                               *int
	SetPermissions, NoYouTube                                  bool
	FolderMode, FileMode, MediaUser, MediaGroup                string
	AddedServices                                              map[string]bool
	BackupKeep                                                 int
	PeakRate, PeakStart, PeakEnd                               int
	Bitrate, PlayedDays, ExpireDays, ShowLimitMB               int
	DailyBackup, RemovePlayed, EmbedArt                        bool
	Convert                                                    string
	Retries, LimitKB, ReserveMB, StartHour, EndHour, PerHost   int
	Sidecars, Staging                                          bool

	Audio, Video                                                             LibrarySettings
	Minutes, Height                                                          int
	Name, Country, Language, Home                                            string
	Compact, HideArt, HideDuration, Pause, NoSR, NoApple, NoGPodder, NoIndex bool
	Revision                                                                 int
}

func (s Settings) library(kind string) LibrarySettings {
	if kind == "Video" {
		return s.Video
	}
	return s.Audio
}
func (a *App) defaults() Settings {
	base, _ := filepath.Abs(a.media.Name())
	if dir, e := filepath.EvalSymlinks(base); e == nil {
		base = dir
	}
	lib := func(k string) LibrarySettings {
		return LibrarySettings{Monitor: true, Root: filepath.Join(base, k), Season: "Season {season}", Folder: "{show} [{id}]", File: "{title} [{id}]", Parallel: 1}
	}
	return Settings{FolderMode: "775", Name: "PodArr", Country: "SE", Home: "Audio", Minutes: 60, Audio: lib("Audio"), Video: lib("Video")}
}
func (a *App) loadSettings() error {
	a.prefs = a.defaults()
	a.prefs.applyLookups()
	if _, e := a.db.Exec("CREATE TABLE IF NOT EXISTS settings(id INTEGER PRIMARY KEY,data BLOB)"); e != nil {
		return e
	}
	var b []byte
	e := a.db.QueryRow("SELECT data FROM settings WHERE id=1").Scan(&b)
	if e == sql.ErrNoRows {
		key, secret := indexKeys()
		a.prefs.NoIndex = key == "" || secret == ""
		return a.prefs.applyProfiles()
	}
	if e != nil {
		return e
	}
	if err := json.Unmarshal(b, &a.prefs); err != nil {
		return err
	}
	if a.prefs.validLookups() {
		a.prefs.applyLookups()
	}
	return a.prefs.applyProfiles()
}
func inside(base, path string) bool {
	return path == base || strings.HasPrefix(path, base+string(os.PathSeparator))
}
func (a *App) bases() []string {
	paths := roots(a.media.Name(), os.Getenv("PODARR_DSM") == "1")
	base := filepath.Dir(a.defaults().Audio.Root)
	if !slices.Contains(paths, base) {
		paths = append(paths, base)
	}
	return paths
}
func (a *App) splitRoot(path string) (string, string, error) {
	if filepath.IsAbs(path) && filepath.Clean(path) == path {
		for _, base := range a.bases() {
			if !inside(base, path) {
				continue
			}
			rel, e := filepath.Rel(base, path)
			if e != nil {
				break
			}
			if rel != "." {
				for _, part := range strings.Split(rel, "/") {
					if !allowedName(part) {
						return "", "", errors.New("Choose a visible subfolder")
					}
				}
			}
			return base, rel, nil
		}
	}
	return "", "", errors.New("Choose an absolute path inside a media share available to PodArr")
}
func (a *App) prepareRoot(path string) error {
	base, rel, e := a.splitRoot(path)
	if e != nil {
		return e
	}
	r, e := os.OpenRoot(base)
	if e != nil {
		return e
	}
	defer r.Close()
	if rel != "." {
		for _, name := range strings.Split(rel, "/") {
			if e = r.Mkdir(name, 0755); e != nil && !os.IsExist(e) {
				return e
			}
			f, e := r.Lstat(name)
			if e != nil || !f.IsDir() {
				return errors.New("Folder must be a real directory")
			}
			r, e = r.OpenRoot(name)
			if e != nil {
				return e
			}
			defer r.Close()
		}
	}
	probe := ".podarr-" + rand.Text()
	file, e := r.OpenFile(probe, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return fmt.Errorf("Check write permission on %s", path)
	}
	file.Close()
	defer r.Remove(probe)
	if e = r.Link(probe, probe+".link"); e != nil {
		return errors.New("The folder must support hard links")
	}
	return r.Remove(probe + ".link")
}
func (a *App) channelRoot(base string) (*os.Root, error) {
	if base == "" {
		return a.media.OpenRoot(".")
	}
	info, e := os.Lstat(base)
	if e != nil || !info.IsDir() {
		return nil, errors.New("Media share unavailable")
	}
	return os.OpenRoot(base)
}

var token = regexp.MustCompile(`\{[a-z]+\}`)

func checkPattern(s string, folder bool) error {
	if strings.TrimSpace(s) == "" || len(s) > 200 || strings.ContainsAny(s, "/\\:*?\"<>|\n\r\x00") || strings.ContainsAny(token.ReplaceAllString(s, ""), "{}") {
		return errors.New("Enter a single name with valid tokens and no path separators")
	}
	for _, v := range token.FindAllString(s, -1) {
		if v == "{show}" || v == "{id}" || v == "{kind}" {
			continue
		}
		if !folder && slices.Contains([]string{"{title}", "{date}", "{season}", "{episode}", "{number}", "{format}"}, v) {
			continue
		}
		return fmt.Errorf("Unsupported token %s", v)
	}
	if folder && !strings.Contains(s, "{show}") && !strings.Contains(s, "{id}") {
		return errors.New("Folder names need {show} or {id}")
	}
	if !folder && !strings.Contains(s, "{title}") && !strings.Contains(s, "{id}") && !strings.Contains(s, "{number}") {
		return errors.New("File names need {title}, {number} or {id}")
	}
	return nil
}
func formatted(pattern string, c *Channel, v *Episode) string {
	id := c.ID
	fields := map[string]string{"{show}": safe(c.Title), "{kind}": c.Kind}
	if v != nil {
		id = v.ID
		fields["{title}"] = safe(v.Title)
		fields["{date}"] = safe(v.Date)
		fields["{season}"] = fmt.Sprintf("%02d", v.Season)
		fields["{episode}"] = fmt.Sprintf("%02d", v.Episode)
		fields["{number}"] = fmt.Sprintf("S%02dE%02d", v.Season, v.Episode)
		fields["{format}"] = v.Ext
	}
	fields["{id}"] = id
	name := strings.Trim(token.ReplaceAllStringFunc(pattern, func(t string) string { return fields[t] }), " .@#")
	if name == "" {
		return id
	}
	if len(name) > 208 {
		for len(name) > 175 {
			_, n := utf8.DecodeLastRuneInString(name)
			name = name[:len(name)-n]
		}
		name += " [" + id + "]"
	}
	return name
}
func checkSeason(l LibrarySettings) error {
	if !l.Seasons {
		return nil
	}
	if !strings.Contains(l.Season, "{season}") || strings.ContainsAny(l.Season, "/\\:*?\"<>|\r\n\x00") || len(l.Season) > 128 || strings.ContainsAny(strings.NewReplacer("{season}", "", "{show}", "", "{kind}", "").Replace(l.Season), "{}") {
		return errors.New("Season folder needs {season} and supports {show} and {kind}")
	}
	return nil
}
func namedFile(lib LibrarySettings, c *Channel, v Episode) string {
	yt := strings.TrimPrefix(v.URL, "https://www.youtube.com/watch?v=")
	video := c.Kind == "Video" && v.Provider == "YouTube" && youtubeID.MatchString(yt)
	if video {
		if lib.File == "" {
			lib.File = "{title} [{id}]"
		}
		v.Season = max(1, v.Season)
		if v.Episode <= 0 {
			for i := range c.Episodes {
				if c.Episodes[i].ID == v.ID {
					v.Episode = len(c.Episodes) - i
					break
				}
			}
		}
		if v.Episode > 0 && !strings.Contains(lib.File, "{number}") && !strings.Contains(lib.File, "{episode}") {
			lib.File = "{number} - " + lib.File
		}
		v.ID = yt
	} else if lib.File == "" {
		return dest(c, v)
	}
	dir := c.Folder
	if (c.SeasonMode == "on" || c.SeasonMode == "" && lib.Seasons) && v.Season > 0 {
		dir = filepath.Join(dir, formatted(lib.Season, c, &v))
	}
	name := formatted(lib.File, c, &v)
	if video && !strings.Contains(name, "["+yt+"]") {
		name += " [" + yt + "]"
	}
	return filepath.Join(dir, name+"."+v.Ext)
}
func (a *App) chooseFile(c *Channel, v Episode) string {
	name := namedFile(a.prefs.library(c.Kind), c, v)
	alt := func() string { return strings.TrimSuffix(name, "."+v.Ext) + " [" + v.ID + "]." + v.Ext }
	for _, ep := range c.Episodes {
		if ep.ID != v.ID && strings.EqualFold(name, ep.File) {
			return alt()
		}
	}
	if r, e := a.channelRoot(c.Base); e == nil {
		defer r.Close()
		if _, e = r.Lstat(name); e == nil {
			return alt()
		}
	}
	return name
}
func (s Settings) validate() error {
	if !s.validLookups() {
		return errors.New("Choose 0–1440 cache minutes and 0–10 seconds between lookups")
	}
	if s.YouTubeDelay != nil && (*s.YouTubeDelay < 0 || *s.YouTubeDelay > 3600) {
		return errors.New("Choose 0 to 3600 seconds between YouTube downloads")
	}
	if s.SetPermissions {
		if _, _, err := s.mediaMode(); err != nil {
			return err
		}
	}
	if s.BackupKeep < 0 || s.BackupKeep > 365 {
		return errors.New("Choose 0–365 daily backups")
	}
	if !slices.Contains([]int{0, 64, 96, 128, 160, 192, 256, 320}, s.Bitrate) || s.PlayedDays < 0 || s.PlayedDays > 36500 || s.ExpireDays < 0 || s.ExpireDays > 36500 || s.ShowLimitMB < 0 || s.ShowLimitMB > 100000000 {
		return errors.New("Invalid audio bitrate or cleanup limit")
	}
	if !slices.Contains([]string{"", "mp3", "aac", "m4a"}, s.Convert) {
		return errors.New("invalid conversion format")
	}
	if !validPeak(s.PeakRate, s.PeakStart, s.PeakEnd) || s.Retries < 0 || s.Retries > 8 || s.LimitKB < 0 || s.LimitKB > 1000000 || s.ReserveMB < 0 || s.ReserveMB > 100000000 || s.StartHour < 0 || s.EndHour < 0 || s.StartHour > 23 || s.EndHour > 23 || s.PerHost < 0 || s.PerHost > 12 {
		return errors.New("Check download limits and hours")
	}

	if strings.TrimSpace(s.Name) == "" || len(s.Name) > 60 || s.Minutes < 5 || s.Minutes > 1440 || !slices.Contains([]int{0, 360, 480, 720, 1080, 1440, 2160}, s.Height) || !slices.Contains([]string{"Audio", "Video", "Queue", "Downloads", "Home", "Library", "Wanted", "Calendar", "Listen"}, s.Home) || !slices.Contains([]string{"SE", "NO", "DK", "FI", "US", "GB", "DE", "CA", "AU"}, s.Country) || !slices.Contains([]string{"", "sv", "en", "fi", "no", "da", "de", "fr"}, s.Language) {
		return errors.New("Check the general and profile settings")
	}
	if inside(s.Audio.Root, s.Video.Root) || inside(s.Video.Root, s.Audio.Root) {
		return errors.New("Choose separate audio and video paths without nesting")
	}
	for _, l := range []LibrarySettings{s.Audio, s.Video} {
		if l.Parallel < 1 || l.Parallel > 6 || !slices.Contains([]int{0, 5, 10, 25, 50}, l.Keep) {
			return errors.New("Check download limits")
		}
		if e := checkSeason(l); e != nil {
			return e
		}
		if e := checkPattern(l.Folder, true); e != nil {
			return e
		}
		if e := checkPattern(l.File, false); e != nil {
			return e
		}
	}
	return nil
}

// Keep the existing download fields in sync with the two selected profiles.
// Older installations have only those fields.
func (s *Settings) applyProfiles() error {
	if s.Profiles == nil && s.AudioProfile == "" && s.VideoProfile == "" {
		s.AudioProfile, s.VideoProfile = "Audio podcasts", "Video podcasts"
		s.Profiles = []PodcastProfile{
			{Name: s.AudioProfile, Kind: "Audio", Convert: s.Convert, Bitrate: s.Bitrate},
			{Name: s.VideoProfile, Kind: "Video", Height: s.Height},
		}
	}
	seen := map[string]bool{}
	audio, video := false, false
	ids := map[string]bool{}
	for i, p := range s.Profiles {
		if p.Kind == "Video" {
			if p.ID == "" {
				// Existing settings may predate IDs. Keep assignments stable across restarts.
				p.ID = key("video-profile:" + p.Name)
				if ids[p.ID] {
					p.ID = rand.Text()
				}
				s.Profiles[i].ID = p.ID
			}
			if ids[p.ID] || len(p.ID) > 80 {
				return errors.New("Invalid video profile ID")
			}
			ids[p.ID] = true
		}
		key := strings.ToLower(p.Name)
		if strings.TrimSpace(p.Name) != p.Name || key == "" || len([]rune(key)) > 80 || seen[key] {
			return errors.New("Choose unique profile names of up to 80 characters")
		}
		seen[key] = true
		switch p.Kind {
		case "Audio":
			if p.Height != 0 || !slices.Contains([]string{"", "mp3", "aac", "m4a"}, p.Convert) || !slices.Contains([]int{0, 64, 96, 128, 160, 192, 256, 320}, p.Bitrate) {
				return errors.New("Check the audio profile format and bitrate")
			}
			if p.Name == s.AudioProfile {
				s.Convert, s.Bitrate, audio = p.Convert, p.Bitrate, true
			}
		case "Video":
			if p.Convert != "" || p.Bitrate != 0 || !slices.Contains([]int{0, 360, 480, 720, 1080, 1440, 2160}, p.Height) {
				return errors.New("Check the video profile resolution")
			}
			if p.Name == s.VideoProfile {
				s.Height, video = p.Height, true
			}
		default:
			return errors.New("Choose an audio or video profile")
		}
	}
	if !audio || !video {
		return errors.New("Select a default profile for both audio and video")
	}
	return nil
}

func (s Settings) videoProfile(id string) (PodcastProfile, bool) {
	for _, p := range s.Profiles {
		if id != "" && p.Kind == "Video" && p.ID == id {
			return p, true
		}
	}
	return PodcastProfile{}, false
}

func (s Settings) videoHeight(c *Channel, v Episode) int {
	if c.Kind == "Video" {
		if v.Quality > 0 {
			return v.Quality
		}
		if p, ok := s.videoProfile(c.VideoProfileID); ok {
			return p.Height
		}
	}
	return s.Height
}

func (a *App) saveSettings(s Settings) error {
	if err := s.applyProfiles(); err != nil {
		return err
	}
	if e := s.validate(); e != nil {
		return e
	}
	a.Lock()
	defer a.Unlock()
	for _, c := range a.channels {
		if c.VideoProfileID != "" {
			if _, ok := s.videoProfile(c.VideoProfileID); !ok {
				return fmt.Errorf("Change the quality profile for %s before removing its profile", c.Title)
			}
		}
	}
	if s.Revision != a.prefs.Revision {
		return errors.New("Settings changed in another window. Reload and try again")
	}
	for _, l := range []LibrarySettings{s.Audio, s.Video} {
		if e := a.prepareRoot(l.Root); e != nil {
			return e
		}
	}
	s.Revision++
	b, e := json.Marshal(s)
	if e != nil {
		return e
	}
	tx, e := a.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("INSERT OR REPLACE INTO settings VALUES(1,?)", b); e != nil {
		return e
	}
	if e = a.commitRoots(tx, func(c Channel) (string, string) {
		return a.prefs.library(c.Kind).Root, s.library(c.Kind).Root
	}); e != nil {
		return e
	}
	a.prefs = s
	s.applyLookups()
	return nil
}
