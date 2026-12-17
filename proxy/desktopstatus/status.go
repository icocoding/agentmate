// Package desktopstatus detects running desktop host applications.
package desktopstatus

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Match GUI bundle IDs exactly. Background CLI processes and Electron
// helpers can stay alive when the desktop app is closed.
func Apps(list string) (int, int) {
	codex, dsh := 0, 0
	valid := false
	for _, line := range strings.Split(list, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, `bundleID="`) {
			continue
		}
		valid = true
		switch line {
		case `bundleID="com.openai.codex"`:
			codex = 1
		case `bundleID="com.deepseek.dsh"`:
			dsh = 1
		}
	}
	if !valid {
		return -1, -1
	}
	return codex, dsh
}

func Running(ctx context.Context) (int, int) {
	if runtime.GOOS != "darwin" {
		return -1, -1
	}
	probe, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(probe, "/usr/bin/lsappinfo", "list").Output()
	if err != nil {
		return -1, -1
	}
	return Apps(string(out))
}
