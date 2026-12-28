package main

import (
	"crypto/rand"
	"errors"
	"sync"
	"time"
)

type addResult struct {
	Token, ID, Error string
	Done             bool
}
type addQueue struct {
	mu    sync.Mutex
	jobs  map[string]addResult
	slots chan struct{}
}

func (q *addQueue) status(token string) addResult {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, job := range q.jobs {
		if job.Token == token {
			return job
		}
	}
	return addResult{Done: true, Error: "Scan status expired. Check the library before retrying."}
}

// Keep network work independent of the requesting browser and the library lock.
func (q *addQueue) submit(key string, prepare func(string) (string, error), run func(string) (Channel, error)) (addResult, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.jobs == nil {
		q.jobs = make(map[string]addResult)
		q.slots = make(chan struct{}, 2)
	}
	if j, ok := q.jobs[key]; ok && !j.Done {
		return j, nil
	}
	pending := 0
	for _, j := range q.jobs {
		if !j.Done {
			pending++
		}
	}
	if pending >= 32 {
		return addResult{}, errors.New("Scan queue full. Try again shortly.")
	}
	j := addResult{Token: rand.Text()}
	id, err := prepare(j.Token)
	if err != nil {
		return addResult{}, err
	}
	j.ID = id
	q.jobs[key] = j
	go func(token string) {
		q.slots <- struct{}{}
		defer func() { <-q.slots }()
		c, err := run(token)
		result := addResult{Token: token, ID: c.ID, Done: true}
		if err != nil {
			result.Error = err.Error()
		}
		q.mu.Lock()
		delete(q.jobs, key)
		q.jobs[token] = result
		q.mu.Unlock()
		time.AfterFunc(15*time.Minute, func() { q.mu.Lock(); delete(q.jobs, token); q.mu.Unlock() })
	}(j.Token)
	return j, nil
}

func (a *App) markScanFailed(token string) {
	a.Lock()
	defer a.Unlock()
	for i := range a.channels {
		c := &a.channels[i]
		if c.InitialScan == token {
			c.InitialScan = "failed"
			a.save()
			return
		}
	}
}
