package codex

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowFromNotification(t *testing.T) {
	var live LiveProgress
	live.Observe("thread/tokenUsage/updated", json.RawMessage(`{"threadId":"a","tokenUsage":{"last":{"totalTokens":93000},"total":{"totalTokens":903000},"modelContextWindow":260000}}`))
	if got := live.ContextWindow(Thread{ID: "a"}, false); got == nil || *got != (ContextWindow{93000, 260000}) {
		t.Fatalf("last request = %#v", got)
	}
	if got := live.ContextWindow(Thread{ID: "b"}, false); got != nil {
		t.Fatal("other thread")
	}
	live.Observe("thread/tokenUsage/updated", json.RawMessage(`{"threadId":"a","tokenUsage":{"modelContextWindow":1000}}`))
	if live.ContextWindow(Thread{ID: "a"}, false) != nil {
		t.Fatal("missing count should be unknown")
	}
}

const windowEvent = `{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"total_tokens":45},"total_token_usage":{"total_tokens":55555},"model_context_window":100}}}`

func TestWindowOnReopen(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CODEX_HOME", root)
	dir := filepath.Join(root, "sessions")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	var live LiveProgress
	thread := Thread{ID: "a", Path: filepath.Join(dir, "rollout-a.jsonl")}
	data := `{"type":"session_meta","payload":{"id":"a"}}` + "\n" + windowEvent + "\n"
	if err := os.WriteFile(thread.Path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if got := live.ContextWindow(thread, true); got == nil || *got != (ContextWindow{45, 100}) {
		t.Fatalf("reopened = %#v", got)
	}
	if live.ContextWindow(thread, false) != nil {
		t.Fatal("remote cannot select local files")
	}
	other := Thread{ID: "b", Path: filepath.Join(dir, "rollout-b.jsonl")}
	if err := os.WriteFile(other.Path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if live.ContextWindow(other, true) != nil {
		t.Fatal("wrong session header")
	}
	outside := filepath.Join(root, "outside-a.jsonl")
	if err := os.Rename(thread.Path, outside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, thread.Path); err != nil {
		t.Skip(err)
	}
	if live.ContextWindow(thread, true) != nil {
		t.Fatal("link outside sessions")
	}
}

func TestWindowTailBoundaries(t *testing.T) {
	for _, padding := range []int{0, 32700, 65536, 220000} {
		data := windowEvent + "\n" + strings.Replace(windowEvent, "45", "64", 1) + "\n" + strings.Repeat("x", padding) + "\n" + `{"partial":`
		if got := lastWindow(strings.NewReader(data), int64(len(data))); got == nil || got.Used != 64 {
			t.Fatalf("padding %d: %#v", padding, got)
		}
	}
	data := windowEvent + "\n" + strings.Repeat("x", 3<<20)
	if lastWindow(strings.NewReader(data), int64(len(data))) != nil {
		t.Fatal("unbounded scan")
	}
}
