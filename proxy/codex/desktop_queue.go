package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"time"
)

var desktopThreadID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

type desktopQueueRequest struct {
	Action string `json:"action"`
	Thread string `json:"thread"`
	Path   string `json:"path"`
	Title  string `json:"title"`
	Turn   string `json:"turn,omitempty"`
	Text   string `json:"text,omitempty"`
}

// SteerDesktopQueue probes the local Desktop or asks it to steer an existing
// queue row. The caller must check the native history before reporting success.
func SteerDesktopQueue(ctx context.Context, thread Thread, turn, text string) (string, string) {
	if runtime.GOOS != "darwin" || thread.Originator != "Codex Desktop" ||
		thread.Status.Type != "notLoaded" || !desktopThreadID.MatchString(thread.ID) ||
		!filepath.IsAbs(thread.Path) || thread.Name == "" {
		return "unavailable", ""
	}
	executable, err := os.Executable()
	if err != nil {
		return "unavailable", ""
	}
	helper := filepath.Join(filepath.Dir(executable), "agma-codex-desktop-steer")
	info, err := os.Lstat(helper)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 {
		return "unavailable", ""
	}
	action := "probe"
	if turn != "" {
		action = "steer"
	}
	body, err := json.Marshal(desktopQueueRequest{
		Action: action, Thread: thread.ID, Path: thread.Path, Title: thread.Name, Turn: turn, Text: text,
	})
	if err != nil {
		return "unavailable", ""
	}
	deadline, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	command := exec.CommandContext(deadline, helper)
	command.Stdin = bytes.NewReader(body)
	output, err := command.Output()
	var answer struct{ Status, Turn string }
	if err != nil || json.Unmarshal(output, &answer) != nil {
		if turn != "" {
			return "uncertain", ""
		}
		return "unavailable", ""
	}
	return answer.Status, answer.Turn
}
