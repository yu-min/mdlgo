//go:build darwin

package main

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

const termGet = syscall.TIOCGETA
const termSet = syscall.TIOCSETA

func claudeRunning() bool {
	b, e := exec.Command("/bin/ps", "-axo", "uid=,comm=").Output()
	if e != nil {
		return true
	}
	uid := strconv.Itoa(os.Getuid())
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && f[0] == uid && strings.Contains(strings.ToLower(f[1]), "claude") {
			return true
		}
	}
	return false
}
