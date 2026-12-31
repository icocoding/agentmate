package codex

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestDesktopHandoffWaitsForUnloading(t *testing.T) {
	var handoffs DesktopHandoffs
	defer handoffs.Close()
	thread := Thread{ID: "original", CWD: "/project", Path: "/session", Status: ThreadStatus{Type: "idle"}}
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	locks := filepath.Join(home, "thread-writer-locks")
	if err := os.Mkdir(locks, 0700); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(locks, thread.ID+".lock")
	if err := os.WriteFile(lock, nil, 0600); err != nil {
		t.Fatal(err)
	}
	var released atomic.Bool
	var unsubscribed atomic.Int32
	opened := make(chan string, 1)
	call := func(_ context.Context, method string, params, reply any) error {
		switch method {
		case "thread/queue/list":
			return json.Unmarshal([]byte(`{"data":[]}`), reply)
		case "thread/unsubscribe":
			unsubscribed.Add(1)
			return json.Unmarshal([]byte(`{"status":"unsubscribed"}`), reply)
		case "thread/read":
			current := thread
			if released.Load() {
				current.Status.Type = "notLoaded"
			}
			data, _ := json.Marshal(map[string]Thread{"thread": current})
			return json.Unmarshal(data, reply)
		default:
			return errors.New("unexpected RPC")
		}
	}
	open := func(_ context.Context, id string) error {
		opened <- id
		return nil
	}
	for range 2 {
		if err := handoffs.start(context.Background(), call, thread, open); err != nil {
			t.Fatal(err)
		}
	}
	if handoffs.Status(thread.ID) != "opening" || unsubscribed.Load() != 1 {
		t.Fatal("duplicate or missing unsubscribe")
	}
	select {
	case <-opened:
		t.Fatal("opened before unloading")
	case <-time.After(20 * time.Millisecond):
	}
	released.Store(true)
	select {
	case <-opened:
		t.Fatal("opened while the original writer lock still existed")
	case <-time.After(1100 * time.Millisecond):
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	select {
	case id := <-opened:
		if id != thread.ID {
			t.Fatalf("wrong thread %q", id)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("did not open after unloading")
	}
}

func TestDesktopHandoffRejectsForeignID(t *testing.T) {
	var handoffs DesktopHandoffs
	err := handoffs.Start(context.Background(), nil, Thread{ID: "remote:another_host:ticket"})
	if !errors.Is(err, ErrDesktopUnavailable) {
		t.Fatalf("unexpected error: %v", err)
	}
}
