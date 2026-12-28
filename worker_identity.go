package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
)

var workerUUID = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

// Resolve the target over the same pinned TLS connection policy as jobs.
// The configured share is local. A remote worker may only provide a UUID.
func (c *arrConfig) discover(ctx context.Context) error {
	client, key, err := c.client()
	if err != nil {
		return err
	}
	u, _ := url.Parse(c.Address)
	c.Name = u.Hostname()
	req, err := http.NewRequestWithContext(ctx, "GET", c.Address+"/v1/status?identity=1", nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Transcode-Client", c.clientID())
	req.Header.Set("Authorization", "Bearer "+key)
	r, err := client.Do(req)
	if err != nil {
		return errors.New("Worker unreachable or certificate mismatch")
	}
	defer r.Body.Close()
	var info struct {
		Hostname, WorkerID string
		Aliases            []string
	}
	if r.StatusCode == 200 {
		if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&info) != nil {
			return errors.New("Invalid worker identity")
		}
	} else if r.StatusCode != 404 {
		return fmt.Errorf("Worker rejected identity request (HTTP %d)", r.StatusCode)
	}
	if info.WorkerID != "" && !workerUUID.MatchString(info.WorkerID) {
		return errors.New("Invalid worker UUID")
	}
	c.WorkerID = info.WorkerID
	if name := strings.TrimSpace(info.Hostname); name != "" && len(name) <= 253 && !strings.ContainsAny(name, "\r\n") {
		c.Name = name
	} else if c.WorkerID != "" {
		c.Name = c.WorkerID
	}
	// Keep the connection comparable for concurrent settings checks.
	c.SourceAliases = strings.Join(info.Aliases, "\x00")
	if c.SharedRoot == "" {
		return nil
	}
	if !filepath.IsAbs(c.SharedRoot) {
		return errors.New("Enter an absolute local share path")
	}
	if c.WorkerID == "" {
		return errors.New("Update BrokkrMedia to discover the worker UUID for shared delivery")
	}
	root := filepath.Clean(c.SharedRoot)
	if filepath.Base(root) == c.WorkerID {
		root = filepath.Dir(root)
	}
	if root == "/" || workerUUID.MatchString(filepath.Base(root)) {
		return errors.New("Choose the shared data root above the worker UUID")
	}
	c.SharedRoot = root
	c.Finished = filepath.Join(root, c.WorkerID, "finished", c.clientID())
	return nil
}

// Match a worker alias to a complete directory component. Keep existing
// explicit mappings, and use the library basename for older workers.
func (c arrConfig) sourcePath(j arrJob) (string, error) {
	file := filepath.Join(j.Base, j.Path)
	if c.Prefix != "" {
		return filepath.Rel(c.Prefix, file)
	}
	if !filepath.IsAbs(j.Base) || !filepath.IsLocal(j.Path) {
		return "", errors.New("Invalid library path")
	}
	for dir := filepath.Clean(j.Base); dir != "/"; dir = filepath.Dir(dir) {
		if strings.Contains("\x00"+c.SourceAliases+"\x00", "\x00"+filepath.Base(dir)+"\x00") {
			return filepath.Rel(filepath.Dir(dir), file)
		}
	}
	return filepath.Rel(filepath.Dir(j.Base), file)
}
