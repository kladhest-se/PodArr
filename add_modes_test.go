package main

import "testing"

func TestAddMonitoring(t *testing.T) {
	for mode, want := range map[string]string{"Future": "", "Off": "", "All": "ab", "Missing": "", "1": "b", "5": "ab", "10": "ab", "25": "ab", "50": "ab", "Since": "b", "Seasons": "b"} {
		c := Channel{Episodes: []Episode{{ID: "a", Date: "2025-01-01", Season: 1, Status: "Available"}, {ID: "b", Date: "2026-01-01", Season: 2, Status: "Available"}}}
		q := command{Policy: mode}
		if mode == "Since" {
			q.Criterion = "2025-06-01"
		}
		if mode == "Seasons" {
			q.Criterion = "2"
		}
		if err := c.addPolicy(q, LibrarySettings{}); err != nil {
			t.Fatal(err)
		}
		applyRules(&c)
		got := ""
		for _, v := range c.Episodes {
			if v.Status == "Queued" {
				got += v.ID
			}
		}
		if got != want || c.Monitor != (mode != "Off") {
			t.Errorf("%s queued %q, wanted %q", mode, got, want)
		}
	}
	for _, mode := range []string{"Invalid", "Since", "Seasons"} {
		if err := (command{Policy: mode}).checkPolicy(); err == nil {
			t.Errorf("accepted %s without valid criterion", mode)
		}
	}
}
