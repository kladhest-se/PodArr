package main

import (
	"encoding/json"
	"io"
	"testing"
	"time"
)

func TestLibraryActivity(t *testing.T) {
	a, _ := reliabilityFixture(t)
	a.data = t.TempDir()
	if err := a.reportTables(); err != nil {
		t.Fatal(err)
	}
	a.recordTask("sample", time.Now(), true)
	for i := 0; i < 2; i++ {
		h, err := a.reports(syncRequest{Op: "reports"})
		if err != nil || len(h.Samples) != 1 || len(h.Tasks) != 1 || h.Tasks[0].Outcome != "Failed" {
			t.Fatal(h, err)
		}
	}
	if _, err := a.reports(syncRequest{Op: "restoreSnapshot", Key: "../bad"}); err == nil {
		t.Fatal("invalid snapshot accepted")
	}
}
func TestEarlierEpisodes(t *testing.T) {
	a, c := reliabilityFixture(t)
	if !a.extras(command{Action: "previous", ID: c.ID, Episode: "02"}, json.NewEncoder(io.Discard), func(msg string) { t.Fatal(msg) }) {
		t.Fatal("command not handled")
	}
	if c.Episodes[0].Played || !c.Episodes[1].Played || !c.Episodes[1].RemotePlayed || c.Episodes[1].LastPlayed != 0 {
		t.Fatal("incorrect bulk playback state")
	}
}
