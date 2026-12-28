package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
)

type workerStatus struct {
	Address                               string
	FreeSlots, Parallel, Running, Waiting int
	Busy, Paused, Benchmarking            bool
	Reason                                string
}

func (c arrConfig) capacity(ctx context.Context, j arrJob) workerStatus {
	bad := workerStatus{Address: c.Address, Busy: true, Reason: "Status unavailable"}
	client, key, err := c.client()
	if err != nil {
		return bad
	}
	params := url.Values{"op": {j.Op}}
	if j.Path != "" {
		rel, err := filepath.Rel(c.Prefix, filepath.Join(j.Base, j.Path))
		alias, _, ok := strings.Cut(rel, "/")
		if err != nil || !ok || !filepath.IsLocal(rel) {
			bad.Reason = "Outside media prefix"
			return bad
		}
		params.Set("root", alias)
	}
	if c.Finished != "" {
		params.Set("shared", "1")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", c.Address+"/v1/status?"+params.Encode(), nil)
	if err != nil {
		return bad
	}
	req.Header.Set("X-Transcode-Client", c.clientID())
	req.Header.Set("Authorization", "Bearer "+key)
	r, err := client.Do(req)
	if err != nil {
		return bad
	}
	defer r.Body.Close()
	var s workerStatus
	if r.StatusCode != 200 || json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&s) != nil || s.Parallel < 1 || s.FreeSlots < 0 || s.FreeSlots > s.Parallel {
		return bad
	}
	s.Address = c.Address
	return s
}

func poolStatus(parent context.Context, pool []arrConfig, j arrJob) []workerStatus {
	ctx, cancel := context.WithTimeout(parent, 6*time.Second)
	defer cancel()
	type response struct {
		i int
		s workerStatus
	}
	replies := make(chan response, len(pool))
	for i, c := range pool {
		if c.Disabled {
			replies <- response{i, workerStatus{Address: c.Address, Busy: true, Reason: "Disabled"}}
			continue
		}
		go func() { replies <- response{i, c.capacity(ctx, j)} }()
	}
	statuses := make([]workerStatus, len(pool))
	for range pool {
		r := <-replies
		statuses[r.i] = r.s
	}
	return statuses
}

func (c arrConfig) rank() int {
	if c.Priority == 0 {
		return 50
	}
	return c.Priority
}

// Caller holds the queue lock.
func (q *arrQueue) worker(address string) *arrConfig {
	if address == "" {
		return nil
	}
	if q.Config.Address == address {
		return &q.Config
	}
	for i := range q.Pool {
		if q.Pool[i].Address == address {
			return &q.Pool[i]
		}
	}
	return nil
}
func (q *arrQueue) enabledWorkers() []arrConfig {
	var pool []arrConfig
	if q.Config.Pair == "" {
		return nil
	}
	if !q.Config.Disabled {
		pool = append(pool, q.Config)
	}
	for _, c := range q.Pool {
		if !c.Disabled {
			pool = append(pool, c)
		}
	}
	return pool
}

// The worker owns admission. Capacity only determines which queue receives a new job.
func routeWorker(pool []arrConfig, status []workerStatus) int {
	best := -1
	tier := func(s workerStatus) int {
		if !s.Busy && s.FreeSlots > 0 {
			return 0
		}
		if s.Paused || s.Benchmarking || s.Reason == "Outside conversion hours" {
			return 2
		}
		return 1
	}
	for i, c := range pool {
		s := status[i]
		if c.Disabled || s.Parallel < 1 {
			continue
		}
		if best < 0 {
			best = i
			continue
		}
		prev := status[best]
		switch {
		case tier(s) != tier(prev):
			if tier(s) < tier(prev) {
				best = i
			}
		case c.rank() != pool[best].rank():
			if c.rank() < pool[best].rank() {
				best = i
			}
		case s.FreeSlots != prev.FreeSlots:
			if s.FreeSlots > prev.FreeSlots {
				best = i
			}
		case s.Waiting < prev.Waiting:
			best = i
		}
	}
	return best
}
