package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Export an explicit public subset. Never serialize Channel, playback state or source URLs.
type plexSeries struct {
	ID, Title, Summary, Poster, Art, Studio string
	Episodes                                []plexEpisode
}
type plexEpisode struct {
	ID, Title, Summary, Date, Thumb string
	Season, Index, Seconds          int
}

var plexPunctuation = regexp.MustCompile(`[^\pL\pN]+`)
var plexNumber = regexp.MustCompile("(?i)S([0-9]{1,4})E([0-9]{1,6})")
var plexSource = regexp.MustCompile("^(UC[A-Za-z0-9_-]{22}|(PL|UU|OLAK5uy_|FL|RD)[A-Za-z0-9_-]{10,100})$")

func publicImage(raw string) string {
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	}
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return ""
	}
	for _, host := range []string{".ytimg.com", ".ggpht.com", ".googleusercontent.com"} {
		if strings.HasSuffix(u.Hostname(), host) {
			u.RawQuery = ""
			u.Fragment = ""
			return u.String()
		}
	}
	return ""
}

func (a *App) plexSnapshot() []plexSeries {
	a.Lock()
	defer a.Unlock()
	out := []plexSeries{}
	for _, c := range a.channels {
		if c.Kind != "Video" {
			continue
		}
		u, err := url.Parse(c.Source)
		if err != nil {
			continue
		}
		id := u.Query().Get("list")
		if id == "" {
			id = strings.TrimSuffix(strings.TrimPrefix(u.Path, "/channel/"), "/videos")
		}
		show := plexSeries{ID: id, Title: c.Title, Studio: c.Author, Summary: c.Description, Poster: publicImage(c.Art), Art: publicImage(c.VideoBanner)}
		for i, v := range c.Episodes {
			vid, ok := strings.CutPrefix(v.URL, ytPrefix)
			if !ok || !youtubeID.MatchString(vid) || v.Status != "Downloaded" || v.Provider != "YouTube" {
				continue
			}
			n := v.Episode
			if n <= 0 {
				n = len(c.Episodes) - i
			}
			show.addEpisode(plexEpisode{ID: vid, Title: v.Title, Summary: v.Description, Date: v.Date, Thumb: v.Art, Season: max(1, v.Season), Index: n}, v.File)
		}

		if len(show.Episodes) > 0 {
			out = append(out, show)
		}
	}
	return out
}
func (s *plexSeries) addEpisode(ep plexEpisode, file string) {
	if ep.Title == "" {
		return
	}
	if !plexSource.MatchString(s.ID) {
		s.ID = fmt.Sprintf("yt_%x", sha256.Sum256([]byte(strings.TrimSpace(plexPunctuation.ReplaceAllString(strings.ToLower(s.Title), " ")))))
	}
	if m := plexNumber.FindStringSubmatch(filepath.Base(file)); m != nil {
		ep.Season, _ = strconv.Atoi(m[1])
		ep.Index, _ = strconv.Atoi(m[2])
	}
	if _, err := time.Parse(time.DateOnly, ep.Date); err != nil {
		ep.Date = ""
	}
	ep.Thumb = publicImage(ep.Thumb)
	if ep.Thumb == "" {
		ep.Thumb = "https://i.ytimg.com/vi/" + ep.ID + "/hqdefault.jpg"
	}
	s.Episodes = append(s.Episodes, ep)
}
func writePlexSnapshot(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".arr-export-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(0640)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func (a *App) exportPlex() {
	dir := os.Getenv("ARR_METADATA_DIR")
	if dir == "" {
		return
	}
	path := filepath.Join(dir, "podarr.json")
	var last [32]byte
	for {
		data, err := json.Marshal(a.plexSnapshot())
		sum := sha256.Sum256(data)
		if _, statErr := os.Stat(path); err == nil && (sum != last || os.IsNotExist(statErr)) {
			err = writePlexSnapshot(path, data)
			if err == nil {
				last = sum
				log.Print("Published ", path)
			}
		}
		if err != nil {
			log.Print("Metadata export: ", err)
		}
		time.Sleep(30 * time.Second)
	}
}
