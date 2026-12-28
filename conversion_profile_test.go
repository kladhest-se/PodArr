package main

import "testing"

func TestProfileDecisions(t *testing.T) {
	p := conversionProfile{}.effective()
	m := sourceMedia{Video: "hevc", Tag: "hvc1", Width: 1920, Height: 1080, Duration: 60, Audio: "aac", AudioProfile: "LC", Channels: 2, Tracks: 2, PixelFormat: "yuv420p", Container: "mov,mp4"}
	if o, _ := p.decide(m, "episode.mp4"); o != nil {
		t.Fatal("compatible")
	}
	if o, _ := p.decide(m, "episode.mkv"); o == nil || o.Audio.Codec != "copy" || o.Video.Codec != "copy" {
		t.Fatal("remux")
	}
	m.Audio = "opus"
	if o, _ := p.decide(m, "episode.mkv"); o == nil || o.Audio.Codec != "aac" || o.Video.Codec != "copy" {
		t.Fatal("audio")
	}
	p = conversionProfile{Preset: "universal"}.effective()
	if o, _ := p.decide(m, "episode.mkv"); o == nil || o.Video.Codec != "h264" || o.Video.Tag != "avc1" {
		t.Fatal("universal")
	}
	m.Tracks++
	if o, _ := p.decide(m, "episode.mkv"); o != nil {
		t.Fatal("extra track")
	}
	m.Tracks--
	m.Transfer = "smpte2084"
	if o, _ := p.decide(m, "episode.mkv"); o != nil {
		t.Fatal("HDR")
	}
}
