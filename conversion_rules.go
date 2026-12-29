package main

import (
	"fmt"
	"path/filepath"
)

// Zero values preserve existing automatic jobs and allow all profile decisions.
type conversionRules struct {
	Entries       []videoRule
	AvailableOnly bool
	MinimumHeight int
	Source        string
	VideoOnly     bool
}

func (r conversionRules) validFilter() bool {
	switch r.Source {
	case "", "modern", "av1", "vp9", "h264", "hevc":
	default:
		return false
	}
	switch r.MinimumHeight {
	case 0, 720, 1080, 1440, 2160:
		return true
	}
	return false
}

func (r conversionRules) allows(m sourceMedia, o *outputSpec) bool {
	return r.matches(m) && (!r.VideoOnly || o.Video.Codec != "copy")
}

func (r conversionRules) matches(m sourceMedia) bool {
	if !r.validFilter() || m.Height < r.MinimumHeight {
		return false
	}
	if r.Source == "modern" {
		return m.Video == "av1" || m.Video == "vp9"
	}
	return r.Source == "" || r.Source == m.Video
}

func (q *arrQueue) automaticEnabled() bool {
	return q.Config.Auto && len(q.enabledWorkers()) > 0 && !(q.Rules.AvailableOnly && q.Paused)
}

type videoRule struct {
	Folder, Source, Preset string
	MinimumHeight          int
	VideoOnly              bool
}

func (r conversionRules) valid() bool {
	if !r.validFilter() || len(r.Entries) > 32 {
		return false
	}
	for _, v := range r.Entries {
		if v.Folder != "" && !filepath.IsAbs(v.Folder) {
			return false
		}
		switch v.Preset {
		case "", "apple", "universal", "compact":
		default:
			return false
		}
		if !(conversionRules{Source: v.Source, MinimumHeight: v.MinimumHeight}).validFilter() {
			return false
		}
	}
	return true
}

func (j *arrJob) plan(m sourceMedia) (*outputSpec, string) {
	path := j.libraryPath()
	if !j.AutoConvert {
		return j.Profile.decide(m, path)
	}
	entries := j.Rules.Entries
	if len(entries) == 0 {
		entries = []videoRule{{Source: j.Rules.Source, MinimumHeight: j.Rules.MinimumHeight, VideoOnly: j.Rules.VideoOnly}}
	}
	for i, v := range entries {
		if v.Folder != "" {
			rel, err := filepath.Rel(v.Folder, filepath.Join(j.Base, path))
			if err != nil || !filepath.IsLocal(rel) {
				continue
			}
		}
		filter := conversionRules{Source: v.Source, MinimumHeight: v.MinimumHeight}
		if !filter.matches(m) {
			continue
		}
		if v.Preset != "" {
			j.Profile = conversionProfile{Preset: v.Preset}.effective()
		}
		o, detail := j.Profile.decide(m, path)
		if v.VideoOnly && o != nil && o.Video.Codec == "copy" {
			return nil, "Outside automatic conversion rules · original retained"
		}
		return o, fmt.Sprintf("Rule %d · %s", i+1, detail)
	}
	return nil, "Outside automatic conversion rules · original retained"
}
