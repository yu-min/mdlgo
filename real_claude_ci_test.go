package main

import (
	"os"
	"testing"
)

func TestRealClaudeExecutable(t *testing.T) {
	want := os.Getenv("MDLGO_CI_REAL_CLAUDE")
	if want == "" {
		t.Skip("explicit isolated real executable CI only")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	path, err := safeClaude()
	if err != nil {
		t.Fatal(err)
	}
	got, err := installedRelease(path, home)
	if err != nil || got != want {
		t.Fatalf("real Claude version %q, want %q: %v", got, want, err)
	}
	t.Logf("PASS MDLGo validated actual Claude executable and read version %s", got)
}
