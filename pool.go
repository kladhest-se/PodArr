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
	Busy                                  bool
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
	req.Header.Set("X-Transcode-Client", arrName)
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
		go func() { replies <- response{i, c.capacity(ctx, j)} }()
	}
	statuses := make([]workerStatus, len(pool))
	for range pool {
		r := <-replies
		statuses[r.i] = r.s
	}
	return statuses
}

func chooseWorker(statuses []workerStatus) int {
	best := -1
	for i, s := range statuses {
		if !s.Busy && s.FreeSlots > 0 && (best < 0 || s.FreeSlots > statuses[best].FreeSlots) {
			best = i
		}
	}
	return best
}
