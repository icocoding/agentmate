package lan

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/icocoding/agentmate/proxy/codex"
	"github.com/icocoding/agentmate/proxy/localstate"
	"github.com/icocoding/agentmate/proxy/session"
)

func TestPairedWatchesUseCurrentConversationGrants(t *testing.T) {
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const threadID = "watched-fixture"
	fixture := &fakeHost{
		threads: map[string]codex.Thread{
			threadID: {ID: threadID, CWD: project, Name: "Fixture watched chat", Status: codex.ThreadStatus{Type: "idle"}},
		},
	}
	host := fixture.server()
	defer host.Close()
	state, err := localstate.Open(filepath.Join(t.TempDir(), "proxy"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	tokenFile := filepath.Join(state.Path, "codex-token")
	if err := os.WriteFile(tokenFile, []byte("fixture-host"), 0600); err != nil {
		t.Fatal(err)
	}
	config := session.Config{
		Host:     codex.HostConfig{URL: "ws" + strings.TrimPrefix(host.URL, "http"), TokenFile: tokenFile},
		Projects: []session.Project{{ID: "fixture", Path: project}},
		Threads:  []session.ThreadGrant{{ID: threadID, Project: "fixture", Read: true, Send: true}},
	}
	engine, err := session.Open(state, config, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	write := map[string]session.Grant{"fixture": {Read: true, Send: true}}
	read := map[string]session.Grant{"fixture": {Read: true}}
	none := map[string]session.Grant{}
	invoke := func(device string, grants *map[string]session.Grant, v2 bool, method string, params fields) session.Result {
		t.Helper()
		data, err := json.Marshal(fields{"method": method, "params": params})
		if err != nil {
			t.Fatal(err)
		}
		return engine.Dispatch(context.Background(), device, grants, v2, data)
	}
	rows := func(result session.Result) []codex.WatchedChat {
		t.Helper()
		if !result.OK {
			t.Fatalf("watch operation failed: %+v", result.Error)
		}
		return result.Value.(map[string][]codex.WatchedChat)["watches"]
	}
	selection := fields{"project_id": "fixture", "thread_id": threadID, "enabled": true}
	if result := invoke("legacy", &write, false, "watches.set", selection); result.OK || result.Error.Code != "METHOD_NOT_SUPPORTED" {
		t.Fatal("legacy read-only pairing changed the watch list")
	}
	if result := invoke("ungranted", &none, true, "watches.set", selection); result.OK || result.Error.Code != "FORBIDDEN" {
		t.Fatal("ungranted device changed the watch list")
	}
	for range 2 {
		added := rows(invoke("writer", &write, true, "watches.set", selection))
		if len(added) != 1 || added[0].ProjectID != "fixture" || added[0].ThreadID != threadID || added[0].Status != "idle" {
			t.Fatalf("incorrect watch row: %+v", added)
		}
	}
	hook := func(thread, event string) {
		t.Helper()
		input, err := json.Marshal(fields{
			"session_id": thread, "turn_id": "active-turn-id", "hook_event_name": event,
			"prompt": "fixture-prompt-not-for-storage", "transcript_path": "/fixture/private-record",
		})
		if err != nil {
			t.Fatal(err)
		}
		var output bytes.Buffer
		session.WatchHookCommand([]string{"--state-dir", state.Path}, bytes.NewReader(input), &output)
		if output.String() != "{}\n" {
			t.Fatalf("watch hook changed the native response: %q", output.String())
		}
	}
	hook("other-thread", "PermissionRequest")
	if !codex.ReadWatchHook(state.Path, "other-thread").At.IsZero() {
		t.Fatal("saved an event for a session outside the watch list")
	}
	hook(threadID, "PermissionRequest")
	raw, err := localstate.Read(filepath.Join(state.Path, codex.WatchHookFile(threadID)), 2048)
	if err != nil || bytes.Contains(raw, []byte("fixture-prompt-not-for-storage")) || bytes.Contains(raw, []byte("private-record")) {
		t.Fatalf("hook stored more than identifiers and event name: %v", err)
	}
	external := rows(invoke("writer", &write, true, "watches.list", fields{}))
	if len(external) != 1 || external[0].Status != "approval" ||
		!strings.HasPrefix(external[0].Approval, "active-turn-id:") {
		t.Fatalf("external owner approval was not visible: %+v", external)
	}
	old := codex.ReadWatchHook(state.Path, threadID)
	old.At = time.Now().Add(-2 * time.Minute)
	if err := state.Save(codex.WatchHookFile(threadID), old); err != nil {
		t.Fatal(err)
	}
	if expired := rows(invoke("writer", &write, true, "watches.list", fields{})); len(expired) != 1 || expired[0].Status != "idle" {
		t.Fatalf("expired hook overrode the current native state: %+v", expired)
	}
	fixture.mu.Lock()
	current := fixture.threads[threadID]
	current.Status = codex.ThreadStatus{Type: "active", Flags: []string{"waitingOnApproval"}}
	fixture.threads[threadID] = current
	fixture.mu.Unlock()
	approval := rows(invoke("writer", &write, true, "watches.list", fields{}))
	if len(approval) != 1 || approval[0].Status != "approval" || approval[0].Approval == "" || !approval[0].CanSend {
		t.Fatalf("missing live approval: %+v", approval)
	}
	readonly := rows(invoke("reader", &read, true, "watches.list", fields{}))
	if len(readonly) != 1 || readonly[0].Status != "running" || readonly[0].CanSend || readonly[0].Approval != "" {
		t.Fatalf("read-only device saw approval information: %+v", readonly)
	}
	if visible := rows(invoke("revoked", &none, true, "watches.list", fields{})); len(visible) != 0 {
		t.Fatalf("revoked device saw persisted watch rows: %+v", visible)
	}
	engine.Close()
	engine, err = session.Open(state, config, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	if restored := rows(invoke("writer", &write, true, "watches.list", fields{})); len(restored) != 1 {
		t.Fatal("watch did not survive reopening the Proxy")
	}
	selection["enabled"] = false
	if remaining := rows(invoke("writer", &write, true, "watches.set", selection)); len(remaining) != 0 {
		t.Fatal("unwatch did not remove the stored reference")
	}
	hook(threadID, "PermissionRequest")
	if !codex.ReadWatchHook(state.Path, threadID).At.IsZero() {
		t.Fatal("watch hook persisted after the session was unfollowed")
	}
	if fixture.writes != 0 || fixture.creates != 0 {
		t.Fatal("watch operations changed a Codex conversation")
	}
}
