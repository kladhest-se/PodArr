package main

import (
	"context"
	"net/http"
	"time"
)

// Save the assignment before the first POST, including the window before the
// worker can send a job ID. Never route an ambiguous submission to a second host.
func (q *arrQueue) reserve(job *arrJob) bool {
	q.Lock()
	defer q.Unlock()
	for i := range q.Jobs {
		j := &q.Jobs[i]
		if j.ID != job.ID || j.State == "Cancelled" {
			continue
		}
		j.Attempt = job.Attempt
		j.Worker = job.Worker
		return q.save() == nil
	}
	return false
}

type attemptAction struct {
	Worker, Token, Action string
	sending               bool
	retry                 time.Time
}

// Persist acknowledgements alongside the completed queue entry. A restart
// between import and the worker receiving the ACK must not leak a large MP4.
func (q *arrQueue) release(j *arrJob, action string) {
	if j.Attempt == "" {
		return
	}
	q.Actions = append(q.Actions, attemptAction{Worker: j.Worker, Token: j.Attempt, Action: action})
	j.Attempt = ""
}

// Called under the queue lock after persistence. Network I/O runs unlocked.
func (q *arrQueue) flushActions() {
	for i := range q.Actions {
		item := &q.Actions[i]
		cfg := q.worker(item.Worker)
		if cfg == nil || item.sending || time.Now().Before(item.retry) {
			continue
		}
		item.sending = true
		go func(c arrConfig, a attemptAction) {
			ok := c.controlAttempt(a)
			q.Lock()
			defer q.Unlock()
			for i := range q.Actions {
				if q.Actions[i].Token != a.Token {
					continue
				}
				if ok {
					q.Actions = append(q.Actions[:i], q.Actions[i+1:]...)
					q.save()
				} else {
					q.Actions[i].sending = false
					q.Actions[i].retry = time.Now().Add(12 * time.Second)
				}
				break
			}
		}(*cfg, *item)
	}
}
func (c arrConfig) controlAttempt(a attemptAction) bool {
	client, key, err := c.client()
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", c.Address+"/v1/jobs/attempt", nil)
	if err != nil {
		return false
	}
	req.Header.Set("X-Transcode-Client", c.clientID())
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("X-Brokkr-Attempt", a.Token)
	req.Header.Set("X-Brokkr-Action", a.Action)
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 204 || resp.StatusCode == 404 || resp.StatusCode == 405
}
