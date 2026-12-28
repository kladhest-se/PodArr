package main

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBackgroundAdd(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	db, err := sql.Open("sqlite", filepath.Join(dir, "podarr.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &App{db: db, data: dir, media: root}
	a.prefs = a.defaults()
	if err := a.loadLibrary(); err != nil {
		t.Fatal(err)
	}
	// Hold the worker so no provider can finish while the browser waits.
	a.adds.jobs = make(map[string]addResult)
	a.adds.slots = make(chan struct{}, 1)
	a.adds.slots <- struct{}{}
	request := func(action, body string) addResult {
		r := httptest.NewRequest("POST", "/api/"+action, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.api(w, r)
		var j addResult
		if json.Unmarshal(w.Body.Bytes(), &j) != nil || action == "add" && w.Code != 202 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		return j
	}
	body := `{"Action":"add","Background":true,"Title":"LGR","Query":"LGR","Kind":"Audio","ID":"LGR","URL":"https://podcasts.apple.com/invalid"}`
	start := time.Now()
	j := request("add", body)
	if j.Done || j.Token == "" || request("add", body).Token != j.Token || time.Since(start) > time.Second {
		t.Fatal(j)
	}
	var row []byte
	if err := a.db.QueryRow("SELECT data FROM shows WHERE id=? AND title='LGR'", j.ID).Scan(&row); err != nil || !strings.Contains(string(row), j.Token) {
		t.Fatal(err, string(row))
	}
	<-a.adds.slots
	for i := 0; i < 200; i++ {
		result := request("add-status", `{"Action":"add-status","ID":"`+j.Token+`"}`)
		if result.Done {
			if len(a.channels) != 1 || a.channels[0].InitialScan != "failed" {
				t.Fatal("failed item missing")
			}
			if result.Error == "" || result.Token != j.Token {
				t.Fatal(result)
			}
			return
		}
		time.Sleep(time.Millisecond * 10)
	}
	t.Fatal("job did not finish")
}

func TestBackgroundVideoFuture(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	db, err := sql.Open("sqlite", filepath.Join(dir, "podarr.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &App{db: db, data: dir, media: root}
	a.prefs = a.defaults()
	if err := a.loadLibrary(); err != nil {
		t.Fatal(err)
	}
	// Hold the worker so no provider can finish while the browser waits.
	a.adds.jobs = make(map[string]addResult)
	a.adds.slots = make(chan struct{}, 1)
	a.adds.slots <- struct{}{}
	request := func(action, body string) addResult {
		r := httptest.NewRequest("POST", "/api/"+action, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.api(w, r)
		var j addResult
		if json.Unmarshal(w.Body.Bytes(), &j) != nil || action == "add" && w.Code != 202 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		return j
	}

	job := request("add", `{"Action":"add","Background":true,"Kind":"Video","Query":"Podcast","Policy":"Future","URL":"https://vimeo.com/sample.mp4"}`)
	if a.find(job.ID) == nil {
		t.Fatal("missing seed")
	}
	<-a.adds.slots
	for i := 0; i < 200; i++ {
		if r := a.adds.status(job.Token); r.Done {
			c := a.find(job.ID)
			if r.Error != "" || c == nil || c.InitialScan != "" || len(c.Episodes) != 1 || c.Episodes[0].Status != "Available" {
				t.Fatal(r, c)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("scan timeout")
}
