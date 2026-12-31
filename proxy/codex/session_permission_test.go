package codex

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionPermissionFollowsHostAndIsolatedByThread(t *testing.T) {
	var live LiveProgress
	a, b := Thread{ID: "a"}, Thread{ID: "b"}
	live.ObservePermissionReply(json.RawMessage(`{"thread":{"id":"a"},"activePermissionProfile":{"id":":danger-full-access"}}`))
	if live.SessionPermission(a, false) != "full" || live.SessionPermission(b, false) != "" {
		t.Fatal("wrong reply scope")
	}
	for _, tc := range []struct{ raw, mode string }{
		{`{"sandboxPolicy":{"type":"workspaceWrite"}}`, "workspace-write"},
		{`{"activePermissionProfile":{"id":":read-only"}}`, "read-only"},
		{`{"sandboxPolicy":{"type":"dangerFullAccess"}}`, "full"},
		{`{"activePermissionProfile":{"id":"private-label"},"sandboxPolicy":{"type":"dangerFullAccess"}}`, "custom"},
		{`{"activePermissionProfile":{"id":":danger-full-access"}}`, "full"},
		{`{}`, ""},
	} {
		live.Observe("thread/settings/updated", json.RawMessage(`{"threadId":"a","threadSettings":`+tc.raw+`}`))
		if got := live.SessionPermission(a, false); got != tc.mode {
			t.Fatalf("got %q want %q", got, tc.mode)
		}
	}
	live.ObservePermissionReply(json.RawMessage(`{"thread":{"id":"a"},"sandbox":{"type":"dangerFullAccess"}}`))
	live.Observe("thread/closed", json.RawMessage(`{"threadId":"a"}`))
	if live.SessionPermission(a, false) != "" {
		t.Fatal("closed session leaked")
	}
}

func TestSessionPermissionReopen(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CODEX_HOME", root)
	sessions := filepath.Join(root, "sessions")
	if err := os.Mkdir(sessions, 0700); err != nil {
		t.Fatal(err)
	}
	th := Thread{ID: "demo", Path: filepath.Join(sessions, "rollout-demo.jsonl")}
	header := `{"type":"session_meta","payload":{"id":"demo"}}` + "\n"
	turn := `{"timestamp":"2026-01-01T01:00:00Z","type":"turn_context","payload":{"active_permission_profile":{"id":":danger-full-access"}}}` + "\n"
	write := func(body string) {
		if err := os.WriteFile(th.Path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var live LiveProgress
	write(header + turn + strings.Repeat("x", 3<<20) + "\n")
	if live.SessionPermission(th, true) != "full" || live.SessionPermission(th, false) != "" {
		t.Fatal("local permission did not survive reopen or leaked to remote")
	}
	live.Observe("thread/settings/updated", json.RawMessage(`{"threadId":"demo","threadSettings":{"sandboxPolicy":{"type":"readOnly"}}}`))
	if live.SessionPermission(th, true) != "read-only" {
		t.Fatal("old turn overrode host")
	}
	fresh := new(LiveProgress)
	write(header + turn + `{"type":"turn_context","payload":{"sandbox_policy":{"type":"workspace-write"}}}` + "\n")
	if fresh.SessionPermission(th, true) != "workspace-write" {
		t.Fatal("did not use latest turn")
	}
	write(strings.Replace(header, "demo", "other", 1) + turn)
	if fresh.SessionPermission(th, true) != "" {
		t.Fatal("wrong file identity")
	}
}
