package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWorkerChoice(t *testing.T) {
	pool := []workerStatus{{Busy: true, FreeSlots: 6}, {FreeSlots: 1}, {FreeSlots: 3}}
	if chooseWorker(pool) != 2 || chooseWorker(pool[:1]) != -1 {
		t.Fatal("capacity")
	}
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
