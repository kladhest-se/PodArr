package main

import (
	"database/sql"
	"errors"
	"sync"
	"time"
)

var developmentOnly = errors.New("Development builds may change the database. Returning to Stable or the bundled app is disabled.")

// A new SPK can reset the overlay slot. Keep the channel guard with the database.
func developmentGuard(db *sql.DB, ref string) (bool, error) {
	if commitID.MatchString(ref) {
		_, err := db.Exec("CREATE TABLE IF NOT EXISTS development_channel (id INTEGER PRIMARY KEY)")
		return true, err
	}
	var locked bool
	err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='development_channel')").Scan(&locked)
	return locked, err
}

var updateProgress struct {
	sync.Mutex
	lines []string
}

func updateStep(step string) {
	updateProgress.Lock()
	defer updateProgress.Unlock()
	updateProgress.lines = append(updateProgress.lines, time.Now().Format("15:04:05")+"  "+step)
}
func updateSnapshot() []string {
	updateProgress.Lock()
	defer updateProgress.Unlock()
	return append([]string{}, updateProgress.lines...)
}
