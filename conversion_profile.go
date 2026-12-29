package main

import (
	"fmt"
	"path/filepath"
	"strings"
)

type sourceMedia struct {
	Width, Height, Channels                                                      int
	Duration                                                                     float64
	Video, Audio, PixelFormat, Tag, AudioProfile, FrameRate, Container, Transfer string
	Tracks                                                                       int
	Cover                                                                        bool
}
type outputSpec struct {
	Container string
	Video     struct {
		Codec, Tag string
		Quality    int
	}
	Audio struct {
		Codec             string
		Bitrate, Channels int
	}
}

// A profile belongs to the client library, independently of worker selection.
type conversionProfile struct {
	MaxGrowth                   int
	Preset, Video               string
	Quality, Bitrate            int
	CopyCompatible, AllowLarger bool
}

func (p conversionProfile) effective() conversionProfile {
	switch p.Preset {
	case "", "apple":
		return conversionProfile{0, "apple", "hevc", 23, 192, true, true}
	case "universal":
		return conversionProfile{0, "universal", "h264", 20, 192, true, true}
	case "compact":
		return conversionProfile{0, "compact", "hevc", 28, 128, true, false}
	}
	return p
}
func (p conversionProfile) valid() bool {
	return p.MaxGrowth >= 0 && p.MaxGrowth <= 900 && (p.Preset == "apple" || p.Preset == "universal" || p.Preset == "compact" || p.Preset == "custom") && (p.Video == "h264" || p.Video == "hevc") && p.Quality >= 16 && p.Quality <= 32 && p.Bitrate >= 96 && p.Bitrate <= 320
}

func (p conversionProfile) decide(m sourceMedia, path string) (*outputSpec, string) {
	if !p.valid() || m.Video == "" || m.Width <= 0 || m.Height <= 0 || m.Duration <= 0 || m.Cover {
		return nil, "Missing video or duration"
	}
	tracks := 1
	if m.Audio != "" {
		tracks++
	}
	if m.Tracks != tracks {
		return nil, "Multiple tracks or subtitles · original retained"
	}
	if m.Transfer == "smpte2084" || m.Transfer == "arib-std-b67" || strings.Contains(m.PixelFormat, "10") || strings.Contains(m.PixelFormat, "12") {
		return nil, "HDR or high bit depth · original retained"
	}
	o := &outputSpec{Container: "mp4"}
	o.Video.Tag = "hvc1"
	if p.Video == "h264" {
		o.Video.Tag = "avc1"
	}
	o.Video.Codec = p.Video
	o.Video.Quality = p.Quality
	if p.CopyCompatible && m.Video == p.Video && (m.PixelFormat == "yuv420p" || m.PixelFormat == "yuvj420p") {
		o.Video.Codec = "copy"
		o.Video.Quality = 0
	}
	o.Audio.Codec = "copy"
	if m.Audio != "" && (!p.CopyCompatible || m.Audio != "aac" || m.AudioProfile != "LC" || m.Channels > 2) {
		o.Audio.Codec = "aac"
		o.Audio.Channels = 2
		o.Audio.Bitrate = p.Bitrate * 1000
	}
	action := "Encode video"
	if o.Video.Codec == "copy" {
		action = "Convert audio only"
		if o.Audio.Codec == "copy" {
			if strings.EqualFold(filepath.Ext(path), ".mp4") && m.Tag == o.Video.Tag && strings.Contains(m.Container, "mp4") {
				return nil, "Already compatible"
			}
			action = "Remux only"
		}
	}
	detail := fmt.Sprintf("%s · %dp %s → %s", action, m.Height, m.Video, p.Video)
	if m.Audio != "" {
		detail += " · " + m.Audio + " → " + o.Audio.Codec
	}
	return o, detail
}

func (j *arrJob) inspect(p conversionProfile, automatic bool) {
	j.Op = "scan"
	j.Profile = p.effective()
	j.AutoConvert = automatic
	j.Output = nil
	j.State = "Queued"
	j.JobID = ""
	j.Detail = ""
	j.Position = 0
	j.Percent = 0
}
