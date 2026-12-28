package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWorkerChoice(t *testing.T) {
	a := new(App)
	a.arr.dir = t.TempDir()
	a.arr.Config = arrConfig{Address: "https://first", Pair: "private-primary"}
	a.arr.Pool = []arrConfig{{Address: "https://second", Pair: "private-other"}}
	for _, op := range []string{"status", "capacity", "removeWorker"} {
		out := httptest.NewRecorder()
		a.arrAction(out, httptest.NewRequest("POST", "/", nil), arrCommand{Op: op, ID: "https://second"})
		if out.Code != 200 || strings.Contains(out.Body.String(), "private-") {
			t.Fatal(op)
		}
	}
	if len(a.arr.Pool) != 0 {
		t.Fatal("worker removal")
	}
}

func TestRemoteAdmission(t *testing.T) {
	pool := []arrConfig{{Address: "first", Priority: 10}, {Address: "second", Priority: 20}}
	status := []workerStatus{{Parallel: 1, FreeSlots: 1}, {Parallel: 8, FreeSlots: 8}}
	if routeWorker(pool, status) != 0 {
		t.Fatal("priority")
	}
	status[0] = workerStatus{Busy: true, Parallel: 1}
	if routeWorker(pool, status) != 1 {
		t.Fatal("free server")
	}
	status[1] = workerStatus{Busy: true, Parallel: 8}
	if routeWorker(pool, status) != 0 {
		t.Fatal("busy servers must still queue")
	}
	status[0].Paused = true
	if routeWorker(pool, status) != 1 {
		t.Fatal("paused")
	}
	status[1].Parallel = 0
	if routeWorker(pool, status) != 0 {
		t.Fatal("unreachable")
	}
	pool[0].Disabled = true
	if routeWorker(pool, status) != -1 {
		t.Fatal("disabled")
	}
}
func TestPromoteWorker(t *testing.T) {
	a := new(App)
	a.arr.dir = t.TempDir()
	a.arr.Config = arrConfig{Address: "first", Pair: "private-primary", Auto: true}
	a.arr.Pool = []arrConfig{{Address: "second", Pair: "private-secondary", Priority: 5}}
	for _, cmd := range []arrCommand{{Op: "toggleWorker", ID: "second", Config: arrConfig{Disabled: true}}, {Op: "removeWorker", ID: "first"}} {
		out := httptest.NewRecorder()
		a.arrAction(out, httptest.NewRequest("POST", "/", nil), cmd)
		if out.Code != 200 || strings.Contains(out.Body.String(), "private-") {
			t.Fatal(cmd.Op)
		}
	}
	c := a.arr.Config
	if !c.Auto || !c.Disabled || c.Pair != "private-secondary" || c.Priority != 5 || len(a.arr.Pool) != 0 {
		t.Fatal("promotion lost settings")
	}
}
