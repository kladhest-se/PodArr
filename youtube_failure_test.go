package main

import (
	"context"
	"os/exec"
	"strings"
	"testing"
)

func TestYTFailureMessages(t *testing.T) {
	for input, want := range map[string]string{"HTTP Error 429": "rate limited", "Sign in to confirm": "sign-in", "No JavaScript runtime": "Deno", "Video unavailable": "unavailable", "unclassified": "exit"} {
		message := ytTestFailure(context.Background(), &exec.ExitError{Stderr: []byte(input + " private-token"), ProcessState: nil})
		if !strings.Contains(message, want) || strings.Contains(message, "private-token") {
			t.Fatal(message)
		}
	}
}
