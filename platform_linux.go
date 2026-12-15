//go:build linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const termGet = syscall.TCGETS
const termSet = syscall.TCSETS

func claudeRunning() bool {
	entries, e := os.ReadDir("/proc")
	if e != nil {
		return true
	}
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == "" || strings.Trim(entry.Name(), "0123456789") != "" {
			continue
		}
		path := filepath.Join("/proc", entry.Name())
		fi, e := os.Stat(path)
		if e != nil || !own(fi) {
			continue
		}
		b, e := os.ReadFile(filepath.Join(path, "comm"))
		if e == nil && strings.HasPrefix(strings.TrimSpace(string(b)), "claude") {
			return true
		}
		b, e = os.ReadFile(filepath.Join(path, "cmdline"))
		if e == nil {
			a := strings.Split(string(b), "\x00")
			for i, v := range a {
				if i > 2 {
					break
				}
				if filepath.Base(v) == "claude" || strings.Contains(v, "@anthropic-ai/claude-code/cli.js") {
					return true
				}
			}
		}
	}
	return false
}
