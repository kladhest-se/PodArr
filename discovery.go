package main

import (
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var publishers = map[string]struct{ country, domain, artist string }{
	"Yle": {"FI", "yle.fi", "yle"}, "UR": {"SE", "ur.se", "utbildningsradion"}, "NRK": {"NO", "nrk.no", "nrk"}, "DR": {"DK", "dr.dk", "dr"},
	"Podme": {"SE", "podme.com", "podme"}, "Podplay": {"SE", "podplaystudio.com", "podplay"}, "Acast": {"", "acast.com", "acast"},
	"SoundCloud": {"", "soundcloud.com", "soundcloud"}, "BBC": {"GB", "bbci.co.uk", "bbc"}, "NPR": {"US", "npr.org", "npr"},
	"NASA": {"US", "nasa.gov", "nasa"}, "TWiT": {"US", "twit.tv", "twit"},
}

func publisher(h podcastHit) string {
	u, e := url.Parse(h.FeedURL)
	if e != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if strings.HasSuffix(host, ".sr.se") {
		return "Sveriges Radio"
	}
	for name, p := range publishers {
		if host == p.domain || strings.HasSuffix(host, "."+p.domain) {
			return name
		}
	}
	artist := strings.ToLower(h.ArtistName)
	for name, p := range publishers {
		if artist == p.artist || strings.HasPrefix(artist, p.artist+" ") || name == "NASA" && strings.Contains(artist, "(nasa)") {
			return name
		}
	}
	return ""
}
func feedKey(raw string) string {
	u, e := url.Parse(raw)
	if e != nil {
		return raw
	}
	if u.Hostname() == "rss.pdrl.fm" {
		parts := strings.SplitN(strings.TrimPrefix(u.Path, "/"), "/", 3)
		if len(parts) == 3 && parts[1] == "feeds.twit.tv" {
			return "https://feeds.twit.tv/" + parts[2]
		}
	}
	u.Fragment = ""
	u.Host = strings.ToLower(u.Host)
	return u.String()
}
func unique(groups [][]podcastHit) []podcastHit {
	out := []podcastHit{}
	seen := map[string]int{}
	for _, hits := range groups {
		for _, h := range hits {
			u, e := url.Parse(h.FeedURL)
			if e != nil || u.Hostname() == "" || u.User != nil || u.Scheme != "https" && u.Scheme != "http" {
				continue
			}
			if !strings.HasPrefix(h.ArtworkURL100, "https://") {
				h.ArtworkURL100 = ""
			}
			k := feedKey(h.FeedURL)
			if i, ok := seen[k]; ok {
				if out[i].ArtworkURL100 == "" {
					out[i].ArtworkURL100 = h.ArtworkURL100
				}
				if out[i].Language == "" {
					out[i].Language = h.Language
				}
				if out[i].PrimaryGenreName == "" {
					out[i].PrimaryGenreName = h.PrimaryGenreName
				}
				if !strings.Contains(out[i].Source, h.Source) {
					out[i].Source += " · " + h.Source
				}
				continue
			}
			seen[k] = len(out)
			out = append(out, h)
		}
	}
	return out
}
func charts(ctx context.Context, q command) ([]podcastHit, error) {
	cc := strings.ToLower(q.Country)
	if !regexp.MustCompile("^[a-z]{2}$").MatchString(cc) {
		return nil, errors.New("Choose a region")
	}
	genre := ""
	if q.Genre != "" {
		if !regexp.MustCompile("^[0-9]{4}$").MatchString(q.Genre) {
			return nil, errors.New("Invalid category")
		}
		genre = "/genre=" + q.Genre
	}
	r, e := appleMetadata(ctx, "https://itunes.apple.com/"+cc+"/rss/toppodcasts/limit=50"+genre+"/json", 2<<20)
	if e != nil {
		return nil, e
	}

	var doc struct {
		Feed struct {
			Entry []struct {
				ID struct {
					Attributes struct {
						ID string `json:"im:id"`
					}
				}
			}
		}
	}
	if json.Unmarshal(r, &doc) != nil {
		return nil, errors.New("Chart unavailable")
	}
	var ids []string
	for _, item := range doc.Feed.Entry {
		if id := item.ID.Attributes.ID; id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return []podcastHit{}, nil
	}
	res, e := appleMetadata(ctx, "https://itunes.apple.com/lookup?country="+cc+"&id="+url.QueryEscape(strings.Join(ids, ",")), 4<<20)
	if e != nil {
		return nil, e
	}

	var data struct{ Results []podcastHit }
	if e = json.Unmarshal(res, &data); e != nil {
		return nil, e
	}
	var out []podcastHit
	for i, id := range ids {
		for _, h := range data.Results {
			if strconv.FormatInt(h.CollectionID, 10) == id && h.FeedURL != "" {
				h.Rank = i + 1
				out = append(out, h)
				break
			}
		}
	}
	return out, nil
}
func indexKeys() (string, string) {
	k, s := os.Getenv("PODARR_INDEX_KEY"), os.Getenv("PODARR_INDEX_SECRET")
	if os.Getenv("PODARR_DSM") == "1" {
		for name, dst := range map[string]*string{"index-key": &k, "index-secret": &s} {
			if b, err := os.ReadFile(os.Getenv("PODARR_DATA") + "/" + name); err == nil {
				*dst = strings.TrimSpace(string(b))
			}
		}
	}
	return k, s
}
func openDirectory(ctx context.Context, term string, index bool) ([]podcastHit, error) {
	var r *http.Response
	var e error
	if index {
		k, s := indexKeys()
		if k == "" || s == "" {
			return nil, errors.New("Configure Podcast Index credentials first (see README)")
		}
		req, _ := http.NewRequestWithContext(ctx, "GET", "https://api.podcastindex.org/api/1.0/search/byterm?max=30&q="+url.QueryEscape(term), nil)
		stamp := strconv.FormatInt(time.Now().Unix(), 10)
		req.Header.Set("X-Auth-Date", stamp)
		req.Header.Set("X-Auth-Key", k)
		req.Header.Set("User-Agent", "PodArr/0.1")
		req.Header.Set("Authorization", fmt.Sprintf("%x", sha1.Sum([]byte(k+s+stamp))))
		cl := *client
		cl.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		r, e = cl.Do(req)
	} else {
		r, e = get(ctx, "https://gpodder.net/search.json?q="+url.QueryEscape(term))
	}
	if e != nil {
		return nil, e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, errors.New(r.Status)
	}
	type entry struct {
		Title, URL, Author, Image, LogoURL string
		Logo                               string `json:"logo_url"`
		Language                           string
	}
	var data struct{ Feeds []entry }
	dec := json.NewDecoder(io.LimitReader(r.Body, 4<<20))
	if index {
		e = dec.Decode(&data)
	} else {
		e = dec.Decode(&data.Feeds)
	}
	if e != nil || data.Feeds == nil {
		return nil, errors.New("Directory unavailable")
	}
	var hits []podcastHit
	for _, v := range data.Feeds {
		if v.Image == "" {
			v.Image = v.Logo
		}
		hits = append(hits, podcastHit{CollectionName: v.Title, ArtistName: v.Author, ArtworkURL100: v.Image, FeedURL: v.URL, Language: v.Language})
	}
	return hits, nil
}
func discover(ctx context.Context, q command) ([]podcastHit, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second+2*max(currentPolicy().gap, currentPolicy().appleGap))
	defer cancel()
	q.Query = strings.TrimSpace(q.Query)
	if q.Directory == "Featured" && q.Kind == "Video" && q.Query == "" {
		return featured(q, "Featured"), nil
	}
	if q.Directory != "Charts" && (len([]rune(q.Query)) < 2 || len([]rune(q.Query)) > 150 || strings.Contains(q.Query, "://")) {
		return nil, errors.New("Enter a podcast name of 2–150 characters")
	}
	dirs := []string{q.Directory}
	if q.Directory == "YouTube" {
		dirs = []string{"YouTube channels", "YouTube playlists"}
	}
	if q.Directory == "All" {
		dirs = []string{"Featured"}
		if !q.prefs.NoYouTube && (q.Kind == "Video" || q.Kind == "Both") {
			dirs = append(dirs, "YouTube channels", "YouTube playlists")
		}
		if !q.prefs.NoApple {
			dirs = append(dirs, "Apple")
		}
		if !q.prefs.NoGPodder {
			dirs = append(dirs, "gPodder")
		}
		if q.Kind != "Video" && !q.prefs.NoSR {
			dirs = append(dirs, "SR")
		}
		if k, s := indexKeys(); k != "" && s != "" && !q.prefs.NoIndex {
			dirs = append(dirs, "Podcast Index")
		}
	}
	type result struct {
		i    int
		hits []podcastHit
		err  error
	}
	done := make(chan result, len(dirs))
	for i, d := range dirs {
		go func() {
			var hits []podcastHit
			var err error
			label := d
			switch d {
			case "YouTube channels":
				hits, err = channelSearch(ctx, q.Query)
			case "YouTube playlists":
				hits, err = youtubeSearch(ctx, q.Query)
			case "SR":
				hits, err = searchSR(ctx, q.Query)
				label = "Sveriges Radio"
			case "Charts":
				hits, err = charts(ctx, q)
				label = "Apple Charts"
			case "Podcast Index", "gPodder":
				hits, err = openDirectory(ctx, q.Query, d == "Podcast Index")
			case "Featured":
			default:
				cc := q.Country
				p, filter := publishers[d]
				if p.country != "" {
					cc = p.country
				}
				hits, err = searchApple(ctx, q.Query, cc)
				label = "Apple Podcasts"
				if filter {
					var keep []podcastHit
					for _, h := range hits {
						if publisher(h) == d {
							keep = append(keep, h)
						}
					}
					hits = keep
				}
			}
			if d == "Featured" || d == "TWiT" || d == "Yle" || d == "NASA" {
				hits = append(hits, featured(q, d)...)
				if q.Kind == "Both" && (d == "Featured" || d == "TWiT") {
					video := q
					video.Kind = "Video"
					hits = append(hits, featured(video, d)...)
				}
			}
			for j := range hits {
				h := &hits[j]
				if h.Source == "" {
					h.Source = label
					if name := publisher(*h); name != "" && name != label {
						h.Source += " · " + name
					}
				}
			}
			done <- result{i, hits, err}
		}()
	}
	groups := make([][]podcastHit, len(dirs))
	var failure error
collect:
	for range dirs {
		var res result
		select {
		case res = <-done:
		case <-ctx.Done():
			failure = ctx.Err()
			break collect
		}
		groups[res.i] = res.hits
		if res.err != nil {
			failure = res.err
		}
	}
	if (q.Kind == "Both" || q.Kind == "Video") && len(groups) > 1 {
		var blended []podcastHit
		for rank := 0; ; rank++ {
			before := len(blended)
			for _, group := range groups {
				if rank < len(group) {
					blended = append(blended, group[rank])
				}
			}
			if len(blended) == before {
				break
			}
		}
		groups = [][]podcastHit{blended}
	}
	hits := unique(groups)
	if len(hits) == 0 && failure != nil && q.Directory == "Podcast Index" {
		return nil, errors.New("Podcast Index unavailable. Check your API key and secret in PodArr settings files.")
	}
	if len(hits) == 0 && failure != nil && q.Directory != "All" {
		return nil, fmt.Errorf("%s unavailable. Try another directory or paste a feed link", q.Directory)
	}
	return hits, nil
}
func featured(q command, d string) []podcastHit {
	var hits []podcastHit
	add := func(provider, title, raw string) {
		if (d == "Featured" || provider == d) && strings.Contains(strings.ToLower(title+" "+provider), strings.ToLower(q.Query)) {
			hits = append(hits, podcastHit{CollectionName: title, Source: provider, ArtistName: provider, FeedURL: raw})
		}
	}
	if strings.Contains(strings.ToLower(q.Query), "jpl") {
		add("NASA", "NASA JPL Audio and Video", "https://www.jpl.nasa.gov/feeds/podcasts/")
	}
	if q.Kind != "Video" {
		add("Yle", "Nyhetspodden", "https://feeds.yle.fi/areena/v1/series/1-50277880.rss")
	}
	for slug, title := range map[string]string{"sn": "Security Now", "twit": "This Week in Tech", "mbw": "MacBreak Weekly", "ww": "Windows Weekly"} {
		if q.Kind == "Video" {
			slug += "_video_hd"
			title += " (HD video)"
		}
		add("TWiT", title, "https://feeds.twit.tv/"+slug+".xml")
	}
	return hits
}

// Compare with the last chart fetched on an earlier UTC date.
func (a *App) chartMovement(q command, hits []podcastHit) error {
	if len(hits) == 0 {
		return nil
	}
	a.Lock()
	defer a.Unlock()
	if _, e := a.db.Exec("CREATE TABLE IF NOT EXISTS charts(region TEXT,genre TEXT,day TEXT,ranks BLOB,PRIMARY KEY(region,genre,day))"); e != nil {
		return e
	}
	today := time.Now().UTC().Format("2006-01-02")
	var raw []byte
	previous := map[int64]int{}
	e := a.db.QueryRow("SELECT ranks FROM charts WHERE region=? AND genre=? AND day<? ORDER BY day DESC LIMIT 1", q.Country, q.Genre, today).Scan(&raw)
	if e == nil {
		if err := json.Unmarshal(raw, &previous); err != nil {
			return err
		}
	} else if e != sql.ErrNoRows {
		return e
	}
	ranks := map[int64]int{}
	for i, h := range hits {
		ranks[h.CollectionID] = h.Rank
		movement := fmt.Sprintf("#%d", h.Rank)
		if before := previous[h.CollectionID]; before > h.Rank {
			movement += fmt.Sprintf(" ↑%d", before-h.Rank)
		} else if before > 0 && before < h.Rank {
			movement += fmt.Sprintf(" ↓%d", h.Rank-before)
		}
		hits[i].Source = movement + " · " + h.Source
	}
	raw, e = json.Marshal(ranks)
	if e != nil {
		return e
	}
	if _, e = a.db.Exec("INSERT OR REPLACE INTO charts VALUES(?,?,?,?)", q.Country, q.Genre, today, raw); e != nil {
		return e
	}
	_, e = a.db.Exec("DELETE FROM charts WHERE region=? AND genre=? AND day NOT IN (SELECT day FROM charts WHERE region=? AND genre=? ORDER BY day DESC LIMIT 2)", q.Country, q.Genre, q.Country, q.Genre)
	return e
}
