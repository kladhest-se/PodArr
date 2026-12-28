package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type libraryQuery struct {
	series                      map[string]string
	Server, Library, User, Kind string
	Offset                      int
}
type remoteFolder struct {
	ID, Name, Kind string
	Paths          []string
}
type remoteUser struct{ ID, Name string }
type remoteItem struct {
	meta     mediaIdentity
	parent   string
	page     int
	Path, ID string
	Played   bool
	Seconds  float64
}
type remoteIndex struct {
	Base, Machine, Version string
	Libraries              []remoteFolder
	Users                  []remoteUser
	Items                  []remoteItem
	Next                   int
}

var indexID = regexp.MustCompile("^[a-zA-Z0-9_-]{1,128}$")

func (q libraryQuery) lookup(ctx context.Context, address, token string) (remoteIndex, error) {
	var result remoteIndex
	base, err := url.Parse(address)
	plex := q.Server == "Plex"
	if err != nil || base.Host == "" || base.User != nil || (base.Scheme != "http" && base.Scheme != "https") || (!plex && q.Server != "Jellyfin") {
		return result, errors.New("configure the selected server in Connections first")
	}
	if !plex && token == "" {
		token = base.Query().Get("api_key")
	}
	if token == "" {
		return result, errors.New("missing server token")
	}
	base.RawQuery = ""
	base.Fragment = ""
	base.ForceQuery = false
	result.Base = strings.TrimRight(base.String(), "/")
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(path string, data any) error {
		req, e := http.NewRequestWithContext(ctx, "GET", result.Base+path, nil)
		if e != nil {
			return errors.New("invalid server address")
		}
		req.Header.Set("Accept", "application/json")
		if plex {
			req.Header.Set("X-Plex-Token", token)
		} else {
			req.Header.Set("X-Emby-Token", token)
		}
		res, e := client.Do(req)
		if e != nil {
			return errors.New("could not reach media server")
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return errors.New("media server returned " + res.Status)
		}
		if json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(data) != nil {
			return errors.New("invalid or oversized media server response")
		}
		return nil
	}
	if q.Library == "" {
		if plex {
			var list struct {
				MediaContainer struct {
					Directory []struct {
						Key, Title, Type string
						Location         []struct{ Path string }
					}
				}
			}
			if err = get("/library/sections", &list); err != nil {
				return result, err
			}
			for _, d := range list.MediaContainer.Directory {
				f := remoteFolder{ID: d.Key, Name: d.Title, Kind: d.Type}
				for _, l := range d.Location {
					f.Paths = append(f.Paths, l.Path)
				}
				result.Libraries = append(result.Libraries, f)
			}
			var identity struct {
				MediaContainer struct{ MachineIdentifier, Version string }
			}
			if get("/identity", &identity) == nil {
				result.Machine = identity.MediaContainer.MachineIdentifier
				result.Version = identity.MediaContainer.Version
			}
		} else {
			var list []struct {
				ItemID, Name, CollectionType string
				Locations                    []string
			}
			if err = get("/Library/VirtualFolders", &list); err != nil {
				return result, err
			}
			for _, d := range list {
				result.Libraries = append(result.Libraries, remoteFolder{d.ItemID, d.Name, d.CollectionType, d.Locations})
			}
			err = get("/Users", &result.Users)
			if err == nil {
				var info struct{ Version string }
				if get("/System/Info/Public", &info) == nil {
					result.Version = info.Version
				}
			}
		}
		return result, err
	}
	if !indexID.MatchString(q.Library) || (!plex && !indexID.MatchString(q.User)) || q.Offset < 0 || q.Offset > 100000 {
		return result, errors.New("invalid library, user or page")
	}
	start := strconv.Itoa(q.Offset)
	count, total := 0, 0
	if plex {
		typ := map[string]string{"show": "4", "movie": "1", "artist": "10"}[q.Kind]
		path := "/library/sections/" + q.Library + "/all?X-Plex-Container-Start=" + start + "&X-Plex-Container-Size=200"
		if typ != "" {
			path += "&type=" + typ
		}
		path += "&includeGuids=1"
		if q.series != nil && q.Offset == 0 && q.Kind == "show" {
			// Episode GUIDs identify episodes, so resolve the parent series separately.
			for start := 0; start <= 100000; {
				var shows struct {
					MediaContainer struct {
						TotalSize int
						Metadata  []struct {
							RatingKey string
							Primary   string `json:"guid"`
							Guid      []struct{ ID string }
						}
					}
				}
				if get("/library/sections/"+q.Library+"/all?type=2&includeGuids=1&X-Plex-Container-Size=200&X-Plex-Container-Start="+strconv.Itoa(start), &shows) != nil {
					break
				}
				for _, show := range shows.MediaContainer.Metadata {
					for _, g := range show.Guid {
						if id, ok := strings.CutPrefix(g.ID, "tvdb://"); ok {
							q.series[show.RatingKey] = id
						}
					}
				}
				n := len(shows.MediaContainer.Metadata)
				start += n
				if n == 0 || start >= shows.MediaContainer.TotalSize {
					break
				}
			}
		}
		var page struct {
			MediaContainer struct {
				TotalSize int
				Metadata  []struct {
					Title, Type, GrandparentRatingKey, FeedURL, EpisodeGuid string
					Year, Index, ParentIndex                                int
					Duration                                                float64
					Primary                                                 string                `json:"guid"`
					Guids                                                   []struct{ ID string } `json:"Guid"`
					RatingKey                                               string
					ViewCount                                               int
					ViewOffset                                              float64
					Media                                                   []struct{ Part []struct{ File string } }
				}
			}
		}
		if err = get(path, &page); err != nil {
			return result, err
		}
		count = len(page.MediaContainer.Metadata)
		total = page.MediaContainer.TotalSize
		for _, m := range page.MediaContainer.Metadata {
			meta := mediaIdentity{Title: m.Title, Seconds: m.Duration / 1000}
			if m.Year > 0 {
				meta.Year = strconv.Itoa(m.Year)
			}
			if m.Type == "episode" {
				meta.episode(q.series[m.GrandparentRatingKey], m.ParentIndex, m.Index)
			}
			if m.Type == "movie" {
				for _, g := range m.Guids {
					if id, ok := strings.CutPrefix(g.ID, "tmdb://"); ok {
						meta.movie(id, "")
					}
					if id, ok := strings.CutPrefix(g.ID, "imdb://"); ok {
						meta.movie("", id)
					}
				}
			}
			if m.EpisodeGuid != "" {
				meta.podcast(m.FeedURL, key(strings.TrimSpace(m.EpisodeGuid)))
			}
			before := len(result.Items)
			for _, media := range m.Media {
				for _, p := range media.Part {
					if p.File != "" {
						result.Items = append(result.Items, remoteItem{meta, "", q.Offset, p.File, m.RatingKey, m.ViewCount > 0, m.ViewOffset / 1000})
					}
				}
			}
			if before == len(result.Items) && indexID.MatchString(m.RatingKey) {
				result.Items = append(result.Items, remoteItem{meta, "", q.Offset, "", m.RatingKey, m.ViewCount > 0, m.ViewOffset / 1000})
			}
		}
	} else {
		var page struct {
			TotalRecordCount int
			Items            []struct {
				Path, ID, Type, Name, SeriesID, FeedURL, EpisodeGuid string
				IndexNumber, ParentIndexNumber                       *int
				ProductionYear                                       int
				RunTimeTicks                                         float64
				ProviderIds                                          map[string]string
				UserData                                             *struct {
					Played                bool
					PlaybackPositionTicks float64
				}
			}
		}
		if err = get("/Users/"+q.User+"/Items?ParentId="+q.Library+"&Recursive=true&Fields=Path,ProviderIds&IncludeItemTypes=Movie,Episode,Audio,AudioBook,Video,Series&EnableUserData=true&Limit=200&StartIndex="+start, &page); err != nil {
			return result, err
		}
		count = len(page.Items)
		total = page.TotalRecordCount
		for _, m := range page.Items {
			if m.Type == "Series" && q.series == nil {
				continue
			}
			if m.Type == "Series" && q.series != nil {
				q.series[m.ID] = m.ProviderIds["Tvdb"]
				continue
			}
			if m.UserData != nil && (m.Path != "" || indexID.MatchString(m.ID)) {
				meta := mediaIdentity{Title: m.Name, Seconds: m.RunTimeTicks / 1e7}
				if m.ProductionYear > 0 {
					meta.Year = strconv.Itoa(m.ProductionYear)
				}
				if m.Type == "Movie" {
					meta.movie(m.ProviderIds["Tmdb"], m.ProviderIds["Imdb"])
				}
				if m.Type == "Episode" && m.SeriesID != "" && m.IndexNumber != nil && m.ParentIndexNumber != nil {
					meta.season = *m.ParentIndexNumber
					meta.number = *m.IndexNumber
				}
				if m.EpisodeGuid != "" {
					meta.podcast(m.FeedURL, key(strings.TrimSpace(m.EpisodeGuid)))
				}
				result.Items = append(result.Items, remoteItem{meta, m.SeriesID, q.Offset, m.Path, m.ID, m.UserData.Played, m.UserData.PlaybackPositionTicks / 1e7})
			}
		}
	}
	if count > 0 && q.Offset+count < total {
		result.Next = q.Offset + count
	}
	return result, nil
}

func validPeak(rate, start, end int) bool {
	return rate >= 0 && rate <= 1000000 && start >= 0 && start < 24 && end >= 0 && end < 24
}

// Apply the lower cap when the transfer starts, including windows spanning midnight.
func peakLimit(current, rate, start, end, hour int) int {
	active := start < end && hour >= start && hour < end || start > end && (hour >= start || hour < end)
	if active && rate > 0 && (current == 0 || current > rate) {
		return rate
	}
	return current
}
