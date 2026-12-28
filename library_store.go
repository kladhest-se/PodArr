package main

import (
	"crypto/sha256"
	"database/sql"

	"encoding/json"
	"fmt"
	"log"
	"path/filepath"
)

func (a *App) loadLibrary() error {
	_, err := a.db.Exec(`
 CREATE TABLE IF NOT EXISTS access_keys(scope TEXT PRIMARY KEY,token TEXT);
 CREATE TABLE IF NOT EXISTS events(stamp TEXT,title TEXT,status TEXT);
 CREATE TABLE IF NOT EXISTS shows(id TEXT PRIMARY KEY, title TEXT, position INTEGER, data BLOB);
 CREATE TABLE IF NOT EXISTS seasons(show_id TEXT, number INTEGER, PRIMARY KEY(show_id,number));
 CREATE TABLE IF NOT EXISTS episodes(show_id TEXT,id TEXT,season INTEGER,episode INTEGER,status TEXT,position INTEGER,data BLOB,PRIMARY KEY(show_id,id));
 CREATE INDEX IF NOT EXISTS episode_status ON episodes(status,show_id);
`)
	if err != nil {
		return err
	}
	a.hashes = map[string][32]byte{}
	rows, err := a.db.Query("SELECT data FROM shows ORDER BY position")
	if err != nil {
		return err
	}
	defer rows.Close()
	index := map[string]int{}
	for rows.Next() {
		var c Channel
		var b []byte
		if err = rows.Scan(&b); err != nil {
			return err
		}
		if err = json.Unmarshal(b, &c); err != nil {
			return err
		}
		index[c.ID] = len(a.channels)
		a.channels = append(a.channels, c)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	rows, err = a.db.Query("SELECT show_id,data FROM episodes ORDER BY show_id,position")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var b []byte
		var v Episode
		if err = rows.Scan(&id, &b); err != nil {
			return err
		}
		if err = json.Unmarshal(b, &v); err != nil {
			return err
		}
		i, ok := index[id]
		if !ok {
			return fmt.Errorf("orphaned episode %s", v.ID)
		}
		a.channels[i].Episodes = append(a.channels[i].Episodes, v)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, c := range a.channels {
		a.hashes[c.ID] = fingerprint(c)
	}
	return nil
}
func fingerprint(c Channel) [32]byte {
	b, e := json.Marshal(c)
	if e != nil {
		panic(e)
	}
	return sha256.Sum256(b)
}
func (a *App) save() error {
	err := a.writeLibrary()
	if err != nil && !a.unsaved {
		log.Printf("Library save failed: %v", err)
	}
	a.unsaved = err != nil
	return err
}

const saveWarning = "Library changes could not be saved. Check database storage and retry."

func (a *App) persist(fail func(string)) bool {
	if a.save() != nil {
		fail(saveWarning)
		return false
	}
	return true
}

// Progress updates run under the library mutex. Keep the full-show cache
// dirty so the next regular save also includes any other in-memory edits.
func (a *App) saveProgress(c *Channel, v *Episode) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	result, err := a.db.Exec("UPDATE episodes SET data=? WHERE show_id=? AND id=?", data, c.ID, v.ID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("episode not stored")
	}
	a.hashes[c.ID] = [32]byte{}
	return nil
}
func (a *App) writeLibrary() error {
	tx, e := a.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	return a.commitLibrary(tx, a.channels)
}

// Caller holds the library lock. Publish the new list only after both
// settings and library rows have committed. No media paths are modified.
func (a *App) commitRoots(tx *sql.Tx, roots func(Channel) (string, string)) error {
	kept := make([]Channel, 0, len(a.channels))
	for _, c := range a.channels {
		old, next := roots(c)
		if filepath.Clean(old) == filepath.Clean(next) {
			kept = append(kept, c)
			continue
		}
		for _, v := range c.Episodes {
			if v.Status == "Downloading" {
				return fmt.Errorf("Wait for the download in %s to finish or stop it before changing the root folder", c.Title)
			}
		}
	}
	if len(kept) == len(a.channels) {
		return tx.Commit()
	}
	if err := a.commitLibrary(tx, kept); err != nil {
		return err
	}
	a.channels = kept
	return nil
}

func (a *App) commitLibrary(tx *sql.Tx, channels []Channel) error {
	var e error
	next := map[string][32]byte{}
	for pos, c := range channels {
		h := fingerprint(c)
		next[c.ID] = h
		if a.hashes[c.ID] == h {
			continue
		}
		videos := c.Episodes
		c.Episodes = nil
		b, e := json.Marshal(c)
		if e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT OR REPLACE INTO shows VALUES(?,?,?,?)", c.ID, c.Title, pos, b); e != nil {
			return e
		}
		for _, table := range []string{"seasons", "episodes"} {
			if _, e = tx.Exec("DELETE FROM "+table+" WHERE show_id=?", c.ID); e != nil {
				return e
			}
		}
		for i, v := range videos {
			b, e = json.Marshal(v)
			if e != nil {
				return e
			}
			if _, e = tx.Exec("INSERT OR IGNORE INTO seasons VALUES(?,?)", c.ID, v.Season); e != nil {
				return e
			}
			if _, e = tx.Exec("INSERT INTO episodes VALUES(?,?,?,?,?,?,?)", c.ID, v.ID, v.Season, v.Episode, v.Status, i, b); e != nil {
				return e
			}
		}
	}
	for id := range a.hashes {
		if _, ok := next[id]; !ok {
			for _, table := range []string{"seasons", "episodes"} {
				if _, e = tx.Exec("DELETE FROM "+table+" WHERE show_id=?", id); e != nil {
					return e
				}
			}
			if _, e = tx.Exec("DELETE FROM shows WHERE id=?", id); e != nil {
				return e
			}
		}
	}
	if e = tx.Commit(); e == nil {
		a.hashes = next
	}
	return e
}
