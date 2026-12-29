package main

// Zero values preserve existing automatic jobs and allow all profile decisions.
type conversionRules struct {
	AvailableOnly bool
	MinimumHeight int
	Source        string
	VideoOnly     bool
}

func (r conversionRules) valid() bool {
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
	if !r.valid() || m.Height < r.MinimumHeight || r.VideoOnly && o.Video.Codec == "copy" {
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
