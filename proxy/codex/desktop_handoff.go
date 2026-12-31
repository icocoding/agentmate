package codex

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

var desktopUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

var ErrDesktopUnavailable = errors.New("local Codex Desktop cannot open this thread")

// DesktopHandoffs lives on the owning Proxy. The phone's RPC may time out
// well before Codex finishes unloading the last subscriber's conversation.
type DesktopHandoffs struct {
	mu   sync.Mutex
	jobs map[string]*desktopHandoff
}

type desktopHandoff struct {
	status  string
	cancel  context.CancelFunc
	request string
}

func writerPath(id string) string {
	return filepath.Join(localCodexHome(), "thread-writer-locks", id+".lock")
}

// The lock belongs to the original writer whenever this host reports notLoaded
// but another local process has the same conversation open.
func ExecutionHost(thread Thread) string {
	if runtime.GOOS != "darwin" || !desktopUUID.MatchString(thread.ID) || thread.Ephemeral ||
		thread.Parent != "" || thread.AttachedTo != "" || !filepath.IsAbs(thread.Path) {
		return ""
	}
	if thread.Status.Type != "notLoaded" {
		return "proxy"
	}
	_, err := os.Stat(writerPath(thread.ID))
	if err == nil {
		return "desktop"
	}
	if errors.Is(err, os.ErrNotExist) {
		return "available"
	}
	return ""
}

func (d *DesktopHandoffs) Status(id string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if job := d.jobs[id]; job != nil {
		return job.status
	}
	return ""
}

func (d *DesktopHandoffs) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, job := range d.jobs {
		job.cancel()
	}
}

// The native rollout must belong to this Mac's Codex profile. Never open a
// URL from a phone or use a remote thread ticket as a Desktop identifier.
func (d *DesktopHandoffs) Start(ctx context.Context, call Call, thread Thread) error {
	if !canOpenDesktop(thread) {
		return ErrDesktopUnavailable
	}
	return d.start(ctx, call, thread, openDesktopThread)
}

func canOpenDesktop(thread Thread) bool {
	return ExecutionHost(thread) != "" &&
		localObservation(thread, func(io.ReaderAt, int64) *bool { return new(bool) }) != nil
}

// A fresh thread has no durable rollout until its first turn or a title is
// saved. Name it before unloading so Desktop can open the same native ID.
func (d *DesktopHandoffs) Send(ctx context.Context, call Call, thread Thread, request string, input []map[string]any, title string) error {
	if ExecutionHost(thread) == "" {
		return ErrDesktopUnavailable
	}
	if title != "" {
		name := []rune(strings.Join(strings.Fields(title), " "))
		if len(name) == 0 {
			name = []rune("Agma")
		}
		if err := call(ctx, "thread/name/set", map[string]string{
			"threadId": thread.ID, "name": string(name[:min(len(name), 80)]),
		}, &struct{}{}); err != nil {
			return err
		}
	}
	if !canOpenDesktop(thread) {
		return ErrDesktopUnavailable
	}
	return d.begin(ctx, call, thread, request, func(ctx context.Context, id string) error {
		if err := openDesktopThread(ctx, id); err != nil {
			return err
		}
		// Wait for the new owner before submitting. Adding to an idle queue
		// while the original host is still loaded would run it there.
		deadline, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		for {
			if _, err := os.Stat(writerPath(id)); err == nil {
				current, err := Read(deadline, call, id)
				if err != nil || current.Status.Type != "notLoaded" || current.CWD != thread.CWD {
					return ErrDesktopUnavailable
				}
				return Enqueue(deadline, call, id, request, input)
			} else if !errors.Is(err, os.ErrNotExist) {
				return err
			}
			select {
			case <-deadline.Done():
				return deadline.Err()
			case <-time.After(250 * time.Millisecond):
			}
		}
	})
}

// Delivery reports the state of this request only. An unknown result after
// a restart must be reconciled against history, never submitted again.
func (d *DesktopHandoffs) Delivery(id, request string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if job := d.jobs[id]; job != nil && job.request == request {
		return job.status
	}
	return ""
}

func openDesktopThread(ctx context.Context, id string) error {
	return exec.CommandContext(ctx, "/usr/bin/open", "-b", "com.openai.codex", "codex://threads/"+id).Run()
}

func (d *DesktopHandoffs) start(ctx context.Context, call Call, thread Thread, open func(context.Context, string) error) error {
	return d.begin(ctx, call, thread, "", open)
}

func (d *DesktopHandoffs) begin(ctx context.Context, call Call, thread Thread, request string, open func(context.Context, string) error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if job := d.jobs[thread.ID]; job != nil && job.status == "opening" {
		if job.request != request {
			return ErrLeaveBusy
		}
		return nil
	}
	if err := LeaveThread(ctx, call, thread); err != nil {
		return err
	}
	if d.jobs == nil {
		d.jobs = make(map[string]*desktopHandoff)
	}
	wait, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	job := &desktopHandoff{status: "opening", cancel: cancel, request: request}
	d.jobs[thread.ID] = job
	go func() {
		defer cancel()
		status := waitForDesktop(wait, call, thread, open)
		d.mu.Lock()
		job.status = status
		d.mu.Unlock()
		time.AfterFunc(2*time.Minute, func() {
			d.mu.Lock()
			defer d.mu.Unlock()
			if d.jobs[thread.ID] == job {
				delete(d.jobs, thread.ID)
			}
		})
	}()
	return nil
}

func waitForDesktop(ctx context.Context, call Call, thread Thread, open func(context.Context, string) error) string {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		current, err := Read(ctx, call, thread.ID)
		if err != nil || current.CWD != thread.CWD || filepath.Base(current.Path) != filepath.Base(thread.Path) {
			return "failed"
		}
		switch current.Status.Type {
		case "notLoaded":
			// An already unloaded thread may be owned by Desktop itself.
			// For a handoff, wait for the previous writer's lock to disappear.
			if thread.Status.Type != "notLoaded" {
				_, err := os.Stat(writerPath(thread.ID))
				if err == nil {
					break
				}
				if !errors.Is(err, os.ErrNotExist) {
					return "failed"
				}
			}
			if ctx.Err() != nil {
				return "failed"
			}
			if err := open(ctx, thread.ID); err != nil {
				if UnknownOutcome(err) {
					return "uncertain"
				}
				return "failed"
			}
			return "opened"
		case "active":
			return "busy"
		}
		select {
		case <-ctx.Done():
			return "timeout"
		case <-ticker.C:
		}
	}
}

func (c *Client) SendDesktop(ctx context.Context, d *DesktopHandoffs, thread Thread, request string, input []map[string]any, title string) error {
	if c.remote != nil || !c.Connected() {
		return ErrDesktopUnavailable
	}
	if err := d.Send(ctx, c.conn.call, thread, request, input, title); err != nil {
		return err
	}
	delete(c.conn.watched, thread.ID)
	return nil
}

func (c *Client) OpenDesktop(ctx context.Context, d *DesktopHandoffs, thread Thread) error {
	if c.remote != nil || !c.Connected() {
		return ErrDesktopUnavailable
	}
	// Pin the original connection. A worker must never reconnect or close
	// the shared client while it is serving another conversation.
	if err := d.Start(ctx, c.conn.call, thread); err != nil {
		return err
	}
	delete(c.conn.watched, thread.ID)
	return nil
}
