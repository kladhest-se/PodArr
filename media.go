package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var youtubeID = regexp.MustCompile("^[A-Za-z0-9_-]{11}$")
var vimeoID = regexp.MustCompile("^[0-9]{1,14}$")
var playlistID = regexp.MustCompile("^[A-Za-z0-9_-]{10,100}$")

var ytChannel = regexp.MustCompile("^UC[A-Za-z0-9_-]{22}$")
var ytHandle = regexp.MustCompile("^@[[:alnum:]_.-]{1,100}$")

func videoSource(raw string) (string, string) {
	if ytHandle.MatchString(raw) {
		raw = "https://www.youtube.com/" + raw
	}
	u, e := url.Parse(raw)
	if e != nil || u.User != nil || u.Scheme != "https" && u.Scheme != "http" {
		return "", ""
	}
	path := strings.Trim(u.Path, "/")
	switch strings.ToLower(u.Hostname()) {
	case "vimeo.com", "www.vimeo.com", "player.vimeo.com":
		id := strings.TrimPrefix(path, "video/")
		if vimeoID.MatchString(id) {
			return "Vimeo", "https://vimeo.com/" + id
		}
	case "youtu.be", "www.youtube.com", "youtube.com", "music.youtube.com", "m.youtube.com":
		if list := u.Query().Get("list"); playlistID.MatchString(list) {
			return "YouTube", "https://www.youtube.com/playlist?list=" + list
		}
		if u.Hostname() != "youtu.be" {
			parts := strings.Split(path, "/")
			if ytHandle.MatchString(parts[0]) {
				return "YouTube", "https://www.youtube.com/" + parts[0] + "/videos"
			}
			if len(parts) >= 2 && parts[0] == "channel" && ytChannel.MatchString(parts[1]) {
				return "YouTube", "https://www.youtube.com/channel/" + parts[1] + "/videos"
			}
		}
		id := u.Query().Get("v")
		if u.Hostname() == "youtu.be" {
			id = path
		}
		if youtubeID.MatchString(id) {
			return "YouTube", "https://www.youtube.com/watch?v=" + id
		}
	}
	return "", ""
}
func mediaCommand(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "yt-dlp", append([]string{"--ignore-config", "--no-plugin-dirs", "--no-cache-dir", "--no-warnings", "--socket-timeout", "15", "--retries", "1"}, args...)...)
	for _, v := range os.Environ() {
		if strings.HasPrefix(v, "PATH=") || strings.HasPrefix(v, "HOME=") || strings.HasPrefix(v, "TMPDIR=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	return cmd
}
func videoPodcast(ctx context.Context, provider, raw, kind string) (Channel, error) {
	c := Channel{ID: key(raw + "|" + kind), Source: raw, Kind: kind}
	if err := videoToolError(provider); err != nil {
		return c, err
	}
	if provider == "YouTube" {
		if err := youtubeLookups.wait(ctx); err != nil {
			return c, err
		}
	}
	cmd := mediaCommand(ctx, "--flat-playlist", "--playlist-end", "5000", "--dump-single-json", "--", raw)
	type item struct {
		ID, Title, Thumbnail, Channel, Description string
		Thumbnails                                 []mediaThumbnail
		UploadDate                                 string `json:"upload_date"`
		Duration                                   float64
		Live                                       string `json:"live_status"`
		Availability                               string
	}
	var doc struct {
		ChannelID string "json:\"channel_id\""
		item
		Entries []item
	}
	pipe, e := cmd.StdoutPipe()
	if e != nil {
		return c, e
	}
	if e = cmd.Start(); e != nil {
		return c, errors.New("Install yt-dlp to use video links")
	}
	e = json.NewDecoder(io.LimitReader(pipe, 96<<20)).Decode(&doc)
	pipe.Close()
	if cmd.Wait() != nil || e != nil {
		return c, errors.New("Could not read this public video or playlist")
	}
	c.Author, c.Description = doc.Channel, doc.Description
	c.Title = doc.Title
	if provider == "YouTube" && strings.HasSuffix(raw, "/videos") {
		if !ytChannel.MatchString(doc.ChannelID) {
			return c, errors.New("Unable to identify YouTube channel")
		}
		c.Source = "https://www.youtube.com/channel/" + doc.ChannelID + "/videos"
		c.ID = key(c.Source + "|" + kind)
		if doc.Channel != "" {
			c.Title = doc.Channel
		}
	}
	c.Art = mediaArtwork(doc.Thumbnail, doc.Thumbnails)
	if provider == "YouTube" && kind == "Video" {
		for _, thumb := range doc.Thumbnails {
			if strings.Contains(thumb.ID, "banner") && publicImage(thumb.URL) != "" {
				c.VideoBanner = publicImage(thumb.URL)
			}
		}
	}
	entries := doc.Entries
	if entries == nil {
		entries = []item{doc.item}
	}
	seen := map[string]bool{}
	for _, it := range entries {
		if it.Live == "is_live" || it.Live == "is_upcoming" || it.Availability != "" && it.Availability != "public" && it.Availability != "unlisted" || seen[it.ID] || it.Title == "[Private video]" || it.Title == "[Deleted video]" {
			continue
		}
		link := raw
		if provider == "YouTube" {
			if !youtubeID.MatchString(it.ID) {
				continue
			}
			link = "https://www.youtube.com/watch?v=" + it.ID
		} else if !vimeoID.MatchString(it.ID) {
			continue
		}
		ext := "mp4"
		if kind == "Audio" {
			ext = "m4a"
		}
		seen[it.ID] = true
		date, duration := "", ""
		if len(it.UploadDate) == 8 {
			date = it.UploadDate[:4] + "-" + it.UploadDate[4:6] + "-" + it.UploadDate[6:]
		}
		if it.Duration > 0 {
			duration = strconv.Itoa(int(it.Duration)/60) + " min"
		}
		c.Episodes = append(c.Episodes, Episode{Description: it.Description, Date: date, Duration: duration, ID: key(link), Title: it.Title, URL: link, Ext: ext, Status: "Available", Provider: provider})
	}
	if len(c.Episodes) == 0 {
		return c, errors.New("No public episodes available")
	}
	return c, nil
}
func streamVideo(ctx context.Context, v Episode, w io.Writer, height int, total func(int64), dir string) error {
	provider, raw := videoSource(v.URL)
	if provider != v.Provider || raw == "" || raw != v.URL {
		return errors.New("Invalid video link")
	}
	format := podcastFormat(v.Ext, height)
	cmd := mediaCommand(ctx, "--no-playlist", "--progress", "--newline", "--progress-delta", "0.5", "--progress-template", "download:podarr:%(progress.total_bytes)s:%(progress.total_bytes_estimate)s", "-f", format, "-o", "-", "--", raw)
	cleanup, err := ytAttach(cmd, dir, raw)
	if err != nil {
		return err
	}
	defer cleanup()
	cmd.Stdout = w
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	blocked := false
	lines := bufio.NewScanner(stderr)
	for lines.Scan() {
		if provider == "YouTube" && ytChallenge(lines.Text()) {
			blocked = true
		}
		if n := progressTotal(lines.Text()); n > 0 {
			total(n)
		}
	}
	if lines.Err() != nil {
		io.Copy(io.Discard, stderr)
	}
	if cmd.Wait() != nil {
		if blocked {
			return ytBlocked
		}
		return errors.New("No accessible direct MP4 or M4A stream. Check the source and format.")
	}
	return nil
}

func youtubeSearch(ctx context.Context, term string) ([]podcastHit, error) {
	term = strings.TrimSpace(term)
	if len([]rune(term)) < 2 || len([]rune(term)) > 150 {
		return nil, errors.New("Enter a podcast name")
	}
	if err := videoToolError("YouTube"); err != nil {
		return nil, err
	}
	query := term
	// YouTube's playlist-only search filter. Reject video results even if the filter changes.
	target := "https://www.youtube.com/results?search_query=" + url.QueryEscape(query) + "&sp=EgIQAw%253D%253D"
	b, e := youtubeMetadata(ctx, target, "20")
	if e != nil {
		return nil, errors.New("YouTube search failed")
	}
	return playlistHits(b, term)
}
func playlistHits(b []byte, term string) ([]podcastHit, error) {
	var result struct {
		Entries []struct {
			URL, Title, Channel, Uploader, Thumbnail string
			Thumbnails                               []mediaThumbnail
			Count                                    int `json:"playlist_count"`
		}
	}
	if e := json.Unmarshal(b, &result); e != nil {
		return nil, e
	}
	hits := []podcastHit{}
	seen := map[string]bool{}
	for _, v := range result.Entries {
		u, e := url.Parse(v.URL)
		if e != nil || u.Path != "/playlist" || v.Title == "" {
			continue
		}
		provider, link := videoSource(v.URL)
		if provider != "YouTube" || seen[link] || !strings.Contains(link, "/playlist?list=") {
			continue
		}
		seen[link] = true
		if v.Channel == "" {
			v.Channel = v.Uploader
		}
		v.Thumbnail = mediaArtwork(v.Thumbnail, v.Thumbnails)
		hits = append(hits, podcastHit{CollectionName: v.Title, ArtistName: v.Channel, FeedURL: link, ArtworkURL100: v.Thumbnail, TrackCount: v.Count, Source: "YouTube · Playlist"})
	}
	score := func(h podcastHit) int {
		n := 0
		t := strings.ToLower(h.CollectionName)
		q := strings.ToLower(term)
		if t == q || t == q+" podcast" {
			n += 4
		}
		if strings.EqualFold(h.ArtistName, strings.TrimSuffix(q, " podcast")) {
			n += 3
		}
		if strings.Contains(t, "podcast") {
			n++
		}
		if strings.Contains(t, "clips") || strings.Contains(t, "shorts") {
			n -= 5
		}
		return n
	}
	slices.SortStableFunc(hits, func(a, b podcastHit) int { return score(b) - score(a) })
	return hits, nil
}

func publicLink(raw, kind string) (Channel, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Scheme != "https" {
		return Channel{}, false
	}
	host := strings.ToLower(u.Hostname())
	if (host == "vimeo.com" || host == "player.vimeo.com" || strings.HasSuffix(host, ".vimeocdn.com")) && strings.HasSuffix(strings.ToLower(u.Path), ".mp4") && kind == "Video" {
		parts := strings.Split(u.Path, "/")
		title := strings.TrimSuffix(parts[len(parts)-1], ".mp4")
		return Channel{ID: key(raw + "|" + kind), Title: title, Source: raw, Kind: kind, Episodes: []Episode{{ID: key(raw), Title: title, URL: raw, Ext: "mp4", Status: "Available"}}}, true
	}
	return Channel{}, false
}

func progressTotal(line string) int64 {
	if !strings.HasPrefix(line, "podarr:") {
		return 0
	}
	for _, part := range strings.Split(strings.TrimPrefix(line, "podarr:"), ":") {
		if n, err := strconv.ParseInt(part, 10, 64); err == nil && n > 0 {
			return n
		}
	}
	return 0
}
func episodeArt(v Episode) string {
	if v.Provider == "YouTube" {
		id := strings.TrimPrefix(v.URL, "https://www.youtube.com/watch?v=")
		if youtubeID.MatchString(id) {
			return "https://i.ytimg.com/vi/" + id + "/hqdefault.jpg"
		}
	}
	return ""
}

func channelSearch(ctx context.Context, term string) ([]podcastHit, error) {
	if e := videoToolError("YouTube"); e != nil {
		return nil, e
	}
	target := "https://www.youtube.com/results?search_query=" + url.QueryEscape(term) + "&sp=EgIQAg%253D%253D"
	raw, e := youtubeMetadata(ctx, target, "16")
	if e != nil {
		return nil, e
	}
	return channelHits(raw)
}
func channelHits(raw []byte) ([]podcastHit, error) {
	var result struct {
		Entries []struct {
			ID, Title, Channel, Thumbnail string
			ChannelID                     string "json:\"channel_id\""
			Thumbnails                    []mediaThumbnail
		}
	}
	if e := json.Unmarshal(raw, &result); e != nil {
		return nil, e
	}
	var hits []podcastHit
	seen := map[string]bool{}
	for _, v := range result.Entries {
		id := v.ID
		if !ytChannel.MatchString(id) {
			id = v.ChannelID
		}
		if !ytChannel.MatchString(id) || seen[id] {
			continue
		}
		title := v.Channel
		if title == "" {
			title = v.Title
		}
		if title == "" {
			continue
		}
		seen[id] = true
		v.Thumbnail = mediaArtwork(v.Thumbnail, v.Thumbnails)
		hits = append(hits, podcastHit{CollectionName: title, Source: "YouTube · Channel", FeedURL: "https://www.youtube.com/channel/" + id + "/videos", ArtworkURL100: v.Thumbnail})
	}
	return hits, nil
}

type mediaThumbnail struct {
	ID            string
	URL           string
	Width, Height int
}

func mediaArtwork(fallback string, images []mediaThumbnail) string {
	// yt-dlp returns scheme-relative URLs for YouTube channel avatars.
	normalize := func(raw string) string {
		if strings.HasPrefix(raw, "//") {
			raw = "https:" + raw
		}
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return ""
		}
		return u.String()
	}
	art := normalize(fallback)
	best := 0
	for _, t := range images {
		link := normalize(t.URL)
		if link == "" {
			continue
		}
		score := t.Width + 1
		if t.Width > 0 && t.Width == t.Height || strings.Contains(link, "square_thumbnail") {
			score += 10000
		}
		if score > best {
			best = score
			art = link
		}
	}
	return art
}

// stdout downloads need a combined audio and video stream.
func podcastFormat(ext string, height int) string {
	if ext == "m4a" {
		return "bestaudio[ext=m4a][protocol=https]"
	}
	base := "best[ext=mp4][protocol=https]"
	if height > 0 {
		base += "[height<=" + strconv.Itoa(height) + "]"
	}
	return base + "[vcodec^=avc][acodec^=mp4a]/" + base + "[vcodec^=avc]/" + base
}
