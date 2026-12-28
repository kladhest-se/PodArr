package main

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"time"
)

// Probe the open file so a replaced path cannot redirect ffprobe outside the root.
func localInspection(ctx context.Context, j arrJob) *sourceMedia {
	root, err := os.OpenRoot(j.Base)
	if err != nil {
		return nil
	}
	defer root.Close()
	st, err := root.Lstat(j.Path)
	if err != nil || !st.Mode().IsRegular() || st.Size() != j.Size || st.ModTime().UnixNano() != j.Modified {
		return nil
	}
	f, err := root.Open(j.Path)
	if err != nil {
		return nil
	}
	defer f.Close()
	if current, e := f.Stat(); e != nil || !os.SameFile(st, current) {
		return nil
	}
	path := "/proc/self/fd/3"
	if runtime.GOOS == "darwin" {
		path = "/dev/fd/3"
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-protocol_whitelist", "file", "-format_whitelist", "matroska,webm,mov,mp4,m4a,3gp,3g2,mj2", "-show_entries", "format=format_name,duration:stream=codec_type,codec_name,codec_tag_string,width,height,pix_fmt,color_transfer,avg_frame_rate,channels,profile:stream_disposition=attached_pic", "-of", "json", "-i", path)
	cmd.ExtraFiles = []*os.File{f}
	data, err := cmd.Output()
	var x struct {
		Format struct {
			Duration string
			Name     string `json:"format_name"`
		}
		Streams []struct {
			Type                    string `json:"codec_type"`
			Codec                   string `json:"codec_name"`
			Tag                     string `json:"codec_tag_string"`
			Pixel                   string `json:"pix_fmt"`
			Transfer                string `json:"color_transfer"`
			Rate                    string `json:"avg_frame_rate"`
			Profile                 string
			Width, Height, Channels int
			Disposition             struct {
				Cover int `json:"attached_pic"`
			}
		}
	}
	if err != nil || json.Unmarshal(data, &x) != nil {
		return nil
	}
	duration, err := strconv.ParseFloat(x.Format.Duration, 64)
	if err != nil || duration <= 0 || math.IsNaN(duration) || math.IsInf(duration, 0) {
		return nil
	}
	m := sourceMedia{Duration: duration, Container: x.Format.Name, Tracks: len(x.Streams)}
	for _, s := range x.Streams {
		switch s.Type {
		case "video":
			m.Video, m.Tag, m.Width, m.Height = s.Codec, s.Tag, s.Width, s.Height
			m.PixelFormat, m.Transfer, m.FrameRate = s.Pixel, s.Transfer, s.Rate
			m.Cover = m.Cover || s.Disposition.Cover != 0
		case "audio":
			m.Audio, m.AudioProfile, m.Channels = s.Codec, s.Profile, s.Channels
		}
	}
	if m.Video == "" || m.Width <= 0 || m.Height <= 0 || m.PixelFormat == "" {
		return nil
	}
	return &m
}
