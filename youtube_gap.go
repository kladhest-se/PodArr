package main

import (
	"fmt"
	"time"
)

func youtubeDelay(seconds *int) time.Duration {
	if seconds == nil || *seconds < 0 || *seconds > 3600 {
		return 2 * time.Minute
	}
	return time.Duration(*seconds) * time.Second
}
func youtubeWait(after, now time.Time) string {
	if !now.Before(after) {
		return ""
	}
	seconds := (after.Sub(now) + time.Second - 1) / time.Second
	return fmt.Sprintf("YouTube cooldown · %d:%02d", seconds/60, seconds%60)
}
