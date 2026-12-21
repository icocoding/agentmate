package codex

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// LaunchConfig names the Codex CLI the Proxy starts as `codex app-server`.
// Args are extra options placed before the listen and token options, which
// the Proxy always derives from the App Server URL and token file.
type LaunchConfig struct {
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
}

func (l LaunchConfig) Validate() error {
	if !filepath.IsAbs(l.Command) {
		return errors.New("app_server.launch.command must be an absolute path")
	}
	for _, arg := range l.Args {
		switch arg {
		case "--listen", "--ws-auth", "--ws-token-file":
			return fmt.Errorf("app_server.launch.args must not set %s", arg)
		}
	}
	return nil
}

func (h HostConfig) launchArgs() []string {
	args := append([]string{"app-server"}, h.Launch.Args...)
	return append(args, "--listen", h.URL, "--ws-auth", "capability-token", "--ws-token-file", h.TokenFile)
}

// Supervisor keeps a Proxy-owned App Server running and restarts it after
// the desktop signs in to another account, because the App Server reads the
// saved login only when it starts.
type Supervisor struct {
	Host     HostConfig
	Log      io.Writer
	Interval time.Duration
	// Login reports the saved desktop login; DesktopLogin when nil.
	Login func() (Account, bool)
}

func (s Supervisor) Run(ctx context.Context) {
	interval := s.Interval
	if interval <= 0 {
		interval = 3 * time.Second
	}
	login := s.Login
	if login == nil {
		login = DesktopLogin
	}
	current := func() string {
		account, _ := login()
		return account.ID
	}
	backoff := time.Second
	for ctx.Err() == nil {
		loaded := current()
		started := time.Now()
		child, exited, err := s.start()
		if err != nil {
			s.logf("Codex App Server could not start: %v", err)
		} else {
			reason := s.watch(ctx, exited, interval, loaded, current)
			stopChild(child, exited)
			if reason != "" {
				s.logf("%s", reason)
			}
			if reason == "Codex login changed; restarting the Codex App Server" {
				backoff = time.Second
				continue
			}
		}
		if time.Since(started) > time.Minute {
			backoff = time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

// watch returns why the running App Server should stop; empty on shutdown.
func (s Supervisor) watch(ctx context.Context, exited <-chan error, interval time.Duration, loaded string, current func() string) string {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	candidate := loaded
	for {
		select {
		case <-ctx.Done():
			return ""
		case err := <-exited:
			return fmt.Sprintf("Codex App Server exited: %v", err)
		case <-ticker.C:
			// Require the same new login twice so a login file that is being
			// rewritten does not cause a restart.
			next := current()
			if next == loaded {
				candidate = loaded
				continue
			}
			if next == candidate {
				return "Codex login changed; restarting the Codex App Server"
			}
			candidate = next
		}
	}
}

func (s Supervisor) start() (*exec.Cmd, <-chan error, error) {
	cmd := exec.Command(s.Host.Launch.Command, s.Host.launchArgs()...)
	cmd.Stdout = io.Discard
	cmd.Stderr = s.Log
	// A separate group keeps terminal signals for the Proxy from reaching
	// the App Server before the Proxy has stopped using it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	s.logf("Codex App Server started (pid %d)", cmd.Process.Pid)
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	return cmd, exited, nil
}

func stopChild(cmd *exec.Cmd, exited <-chan error) {
	select {
	case <-exited:
		return
	default:
	}
	// The App Server finishes on an interrupt; terminate is not always enough.
	_ = cmd.Process.Signal(os.Interrupt)
	select {
	case <-exited:
		return
	case <-time.After(5 * time.Second):
	}
	_ = cmd.Process.Kill()
	<-exited
}

func (s Supervisor) logf(format string, args ...any) {
	if s.Log != nil {
		fmt.Fprintf(s.Log, format+"\n", args...)
	}
}
