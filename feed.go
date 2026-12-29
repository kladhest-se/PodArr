package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Channel struct {
	VideoBanner                                           string `json:",omitempty"`
	CollectionID                                          int64  `json:",omitempty"`
	InitialScan                                           string `json:",omitempty"`
	NextCheck                                             int64  `json:",omitempty"`
	Favorite, Pinned                                      bool
	Collection, RedirectHost                              string
	Refreshed                                             int64
	RefreshFailed                                         bool
	ArtVersion                                            int64
	VideoProfileID                                        string
	DisplayTitle, CustomArt                               string
	Added                                                 int64
	DirectoryArt                                          string
	SeasonMode                                            string
	Author, Description, Tags, Policy, Criterion, Exclude string

	Base                                 string
	Keep                                 int
	Language                             string
	ID, Title, Source, Kind, Folder, Art string
	Monitor                              bool
	Episodes                             []Episode
}
type Episode struct {
	Stage                                   string `json:",omitempty"`
	RemotePlayed                            bool
	ManagedFolder, SidecarKey               string
	ResumePending                           bool
	DownloadSeconds                         int64
	Quality                                 int
	PlayLength                              float64
	LastPlayed                              int64
	Art                                     string
	Hold, Skipped, Arrival                  bool
	Conversion                              string
	Wanted                                  bool
	Description, Type, Transcript, Chapters string
	Played, Stop                            bool
	Position                                float64
	Rate, RetryAt                           int64
	Attempts                                int

	Provider                                                 string
	Managed                                                  int64
	ID, Title, URL, Date, Duration, Ext, Status, File, Error string
	Season, Episode                                          int
	Size, Received, Queued                                   int64
}

func key(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s)))[:24] }

var appleID = regexp.MustCompile(`/id([0-9]+)/?$`)
var types = map[string]string{
	"audio/mpeg": "mp3", "audio/mp3": "mp3", "audio/mp4": "m4a", "audio/x-m4a": "m4a", "audio/aac": "aac", "audio/ogg": "ogg", "audio/wav": "wav", "audio/flac": "flac", "audio/opus": "opus", "audio/webm": "weba",
	"video/mp4": "mp4", "video/x-m4v": "m4v", "video/webm": "webm", "video/quicktime": "mov", "video/x-matroska": "mkv",
}

func format(raw, typ string) (string, string) {
	typ = strings.ToLower(strings.TrimSpace(strings.Split(typ, ";")[0]))
	if typ == "" || typ == "application/octet-stream" {
		u, err := url.Parse(raw)
		if err != nil {
			return "", ""
		}
		ext := strings.TrimPrefix(strings.ToLower(path.Ext(u.Path)), ".")
		for t, x := range types {
			if x == ext {
				typ = t
				break
			}
		}
	}
	ext := types[typ]
	if ext == "" {
		return "", ""
	}
	if strings.HasPrefix(typ, "audio/") {
		return "Audio", ext
	}
	return "Video", ext
}

// Check the actual dial address on every connection, including redirects.
func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() {
		return false
	}
	for _, block := range []string{"0.0.0.0/8", "100.64.0.0/10", "198.18.0.0/15", "240.0.0.0/4", "64:ff9b::/96", "2002::/16", "fec0::/10"} {
		if netip.MustParsePrefix(block).Contains(ip) {
			return false
		}
	}
	return true
}

var client = &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: 20 * time.Second, TLSHandshakeTimeout: 10 * time.Second,
	DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil || port != "443" && port != "80" {
			return nil, errors.New("use a public HTTP or HTTPS address on a standard port")
		}
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
		d := net.Dialer{Timeout: 8 * time.Second}
		for _, ip := range ips {
			if public(ip) {
				conn, e := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if e == nil {
					return conn, nil
				}
			}
		}
		return nil, errors.New("cannot reach public host")
	}}}

func get(ctx context.Context, raw string) (*http.Response, error) {
	r, err := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if err != nil || r.URL.User != nil || r.URL.Host == "" || r.URL.Scheme != "https" && r.URL.Scheme != "http" {
		return nil, errors.New("enter a public RSS or Apple Podcasts URL")
	}
	r.Header.Set("User-Agent", "PodArr/0.1")
	res, err := client.Do(r)
	if err == nil && (res.StatusCode == 502 || res.StatusCode == 503 || res.StatusCode == 504) && res.Header.Get("Retry-After") == "" {
		res.Body.Close()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(750 * time.Millisecond):
		}
		res, err = client.Do(r.Clone(ctx))
	}
	if err != nil {
		return nil, err
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, errors.New(res.Status)
	}
	return res, nil
}
func lookup(ctx context.Context, raw string) (string, error) {
	u, e := url.Parse(raw)
	if e != nil {
		return "", e
	}
	if !strings.EqualFold(u.Hostname(), "podcasts.apple.com") {
		return raw, nil
	}
	m := appleID.FindStringSubmatch(u.Path)
	if m == nil {
		return "", errors.New("use the Apple Podcasts show link")
	}
	endpoint := "https://itunes.apple.com/lookup?id=" + m[1]
	if cc := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")[0]; len(cc) == 2 {
		endpoint += "&country=" + url.QueryEscape(cc)
	}
	r, e := appleMetadata(ctx, endpoint, 2<<20)
	if e != nil {
		return "", e
	}

	var data struct{ Results []struct{ FeedURL string } }
	if json.Unmarshal(r, &data) != nil || len(data.Results) == 0 || data.Results[0].FeedURL == "" {
		return "", errors.New("Apple returned no public feed. Paste the publisher RSS link instead")
	}
	return data.Results[0].FeedURL, nil
}
func feed(ctx context.Context, raw, kind string) (Channel, error) {
	return feedWithDetection(ctx, raw, kind, false)
}
func feedWithDetection(ctx context.Context, raw, kind string, auto bool) (Channel, error) {
	timeout := 35 * time.Second
	if _, link := videoSource(strings.TrimSpace(raw)); link != "" && kind == "Video" {
		timeout = 10 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	raw = strings.TrimSpace(raw)
	if c, ok := publicLink(raw, kind); ok {
		return c, nil
	}
	if m := regexp.MustCompile(`^https://(?:areena|arenan)\.yle\.fi/(?:audio/)?(1-[0-9]+)/?(?:[?#].*)?$`).FindStringSubmatch(raw); m != nil {
		raw = "https://feeds.yle.fi/areena/v1/series/" + m[1] + ".rss"
	}
	if provider, link := videoSource(strings.TrimSpace(raw)); link != "" {
		return videoPodcast(ctx, provider, link, kind)
	}
	raw, e := lookup(ctx, strings.TrimSpace(raw))
	if e != nil {
		return Channel{}, e
	}
	r, e := get(ctx, raw)
	if e != nil {
		return Channel{}, e
	}
	defer r.Body.Close()
	c, e := parseWithDetection(io.LimitReader(r.Body, 24<<20), raw, kind, auto)
	if r.Request != nil && r.Request.URL.String() != raw {
		c.RedirectHost = r.Request.URL.Hostname()
	}
	return c, e
}
func parse(reader io.Reader, raw, kind string) (Channel, error) {
	return parseWithDetection(reader, raw, kind, false)
}
func parseWithDetection(reader io.Reader, raw, kind string, auto bool) (Channel, error) {
	type enclosure struct {
		URL    string `xml:"url,attr"`
		Type   string `xml:"type,attr"`
		Length string `xml:"length,attr"`
	}
	var rss struct {
		Language    string `xml:"channel>language"`
		Author      string `xml:"channel>author"`
		Description string `xml:"channel>description"`
		Title       string `xml:"channel>title"`
		Images      []struct {
			Href string `xml:"href,attr"`
			URL  string `xml:"url"`
		} `xml:"channel>image"`
		Items []struct {
			Image struct {
				Href string `xml:"href,attr"`
			} `xml:"image"`
			Description string `xml:"description"`
			Type        string `xml:"episodeType"`
			Transcript  struct {
				URL string `xml:"url,attr"`
			} `xml:"transcript"`
			Chapters struct {
				URL string `xml:"url,attr"`
			} `xml:"chapters"`
			Title     string      `xml:"title"`
			GUID      string      `xml:"guid"`
			Date      string      `xml:"pubDate"`
			Duration  string      `xml:"duration"`
			Season    int         `xml:"season"`
			Number    int         `xml:"episode"`
			Media     []enclosure `xml:"enclosure"`
			Alternate []struct {
				Type    string `xml:"type,attr"`
				Length  string `xml:"length,attr"`
				Sources []struct {
					URI string `xml:"uri,attr"`
				} `xml:"source"`
			} `xml:"alternateEnclosure"`
		} `xml:"channel>item"`
	}
	var c Channel
	if err := xml.NewDecoder(reader).Decode(&rss); err != nil || strings.TrimSpace(rss.Title) == "" {
		return c, errors.New("could not read podcast RSS. Check the feed URL")
	}
	c = Channel{Author: rss.Author, Description: rss.Description, Language: rss.Language, ID: key(raw + "|" + kind), Source: raw, Kind: kind, Title: strings.TrimSpace(rss.Title)}
	for _, img := range rss.Images {
		if img.Href != "" {
			c.Art = img.Href
			break
		}
		if img.URL != "" {
			c.Art = img.URL
		}
	}
	seen := map[string]bool{}
	// Prefer the suggested format for mixed feeds, otherwise use the available format.
	available := map[string]bool{}
	for i := range rss.Items {
		item := &rss.Items[i]
		for _, alt := range item.Alternate {
			for _, src := range alt.Sources {
				item.Media = append(item.Media, enclosure{src.URI, alt.Type, alt.Length})
			}
		}
		if auto {
			for _, media := range item.Media {
				k, _ := format(media.URL, media.Type)
				if u, err := url.Parse(media.URL); err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil {
					available[k] = true
				}
			}
		}
	}
	if auto && !available[kind] {
		if available["Audio"] {
			kind = "Audio"
		} else if available["Video"] {
			kind = "Video"
		} else {
			return c, errors.New("No supported audio or video enclosures in this feed")
		}
		c.Kind = kind
		c.ID = key(raw + "|" + kind)
	}
	for _, item := range rss.Items {
		// Keep URL-based identities stable when the feed has no GUID.
		if kind == "Video" && strings.TrimSpace(item.GUID) != "" && len(item.Media) > 1 {
			rank := func(m enclosure) int {
				_, ext := format(m.URL, m.Type)
				if ext != "mp4" && ext != "m4v" {
					return 2
				}
				if strings.Contains(strings.ToLower(m.Type), "avc") {
					return 0
				}
				return 1
			}
			sort.SliceStable(item.Media, func(i, j int) bool { return rank(item.Media[i]) < rank(item.Media[j]) })
		}
		for _, media := range item.Media {
			k, ext := format(media.URL, media.Type)
			if k != kind {
				continue
			}
			u, err := url.Parse(media.URL)
			if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" || u.User != nil {
				continue
			}
			id := key(strings.TrimSpace(item.GUID))
			if id == key("") {
				id = key(media.URL)
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			v := Episode{Art: item.Image.Href, Description: item.Description, Type: item.Type, Transcript: item.Transcript.URL, Chapters: item.Chapters.URL, ID: id, Title: item.Title, URL: media.URL, Date: item.Date, Duration: item.Duration, Season: item.Season, Episode: item.Number, Ext: ext, Status: "Available"}
			if v.Title == "" {
				v.Title = "Untitled episode"
			}
			fmt.Sscan(media.Length, &v.Size)
			if date, e := http.ParseTime(item.Date); e == nil {
				v.Date = date.Format("2006-01-02")
			} else if date, e := time.Parse(time.RFC1123Z, item.Date); e == nil {
				v.Date = date.Format("2006-01-02")
			}
			c.Episodes = append(c.Episodes, v)
			break
		}
	}
	if len(c.Episodes) == 0 {
		return c, fmt.Errorf("no supported %s enclosures in this feed. Try the other library", strings.ToLower(kind))
	}
	return c, nil
}
