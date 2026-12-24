package session

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/icocoding/agentmate/proxy/dsh"
	"github.com/icocoding/agentmate/proxy/localstate"
	"golang.org/x/sys/unix"
)

func TestDSHDesktopHeldSessionQueueAndSteer(t *testing.T) {
	home := t.TempDir()
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const native = "desktop-fixture"
	dshTestWorkspace(t, home, project, []string{native})
	dir := filepath.Join(home, "sessions", "--fixture--", native)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(filepath.Join(dir, "session.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	journal, err := os.OpenFile(filepath.Join(dir, "session.v4.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	if _, err := fmt.Fprintf(journal, "{\"type\":\"session\",\"id\":%q,\"cwd\":%q}\n{\"type\":\"turn/start\",\"seq\":1,\"data\":{\"turn\":7}}\n", native, project); err != nil {
		t.Fatal(err)
	}
	const cookie = "v2.Zml4dHVyZQ.AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	const replacementCookie = "v2.Zml4dHVyZQ.BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	var calls atomic.Int32
	var desktopStatus atomic.Int32
	var repaired atomic.Bool
	var permissionSet atomic.Bool
	desktop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var wire struct {
			RPCID   string
			Method  string
			Payload struct {
				Args struct {
					Request struct {
						SessionID string
						RequestID string
						Mode      string
						Preset    string
						Content   []map[string]string
					}
				}
			}
		}
		expectedCookie := cookie
		if repaired.Load() {
			expectedCookie = replacementCookie
		}
		actual, err := r.Cookie(dsh.RemoteCookieName("http://" + r.Host))
		if err != nil || actual.Value != expectedCookie ||
			json.NewDecoder(r.Body).Decode(&wire) != nil {
			t.Error("Desktop received an invalid request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		request := wire.Payload.Args.Request
		switch r.URL.Path {
		case "/api/permissionPresets/catalog":
			if wire.Method != "permissionPresets/catalog" {
				t.Error("Desktop received the wrong permission catalog method")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			fmt.Fprintf(w, `{"type":"server-response","rpcId":%q,"result":{"ok":true,"value":{"options":[{"value":"read-only","name":"read-only"},{"value":"workspace-write","name":"workspace-write"},{"value":"danger-full-access","name":"danger-full-access"}]}}}`, wire.RPCID)
			return
		case "/api/permissionPresets/set":
			if wire.Method != "permissionPresets/set" || request.SessionID != native || request.Preset != "read-only" {
				t.Error("Desktop received the wrong permission switch")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			permissionSet.Store(true)
			fmt.Fprintf(w, `{"type":"server-response","rpcId":%q,"result":{"ok":true,"value":{"currentValue":"read-only"}}}`, wire.RPCID)
			return
		case "/api/session/prompt":
		default:
			t.Errorf("Desktop received an unexpected RPC %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		n := calls.Add(1)
		mode := "queue"
		if n == 3 {
			mode = "steer"
		}
		if wire.Method != "session/prompt" || request.Mode != mode || request.SessionID != native ||
			request.RequestID != wire.RPCID || dsh.DesktopRequestID(wire.RPCID) == "" || len(request.Content) != 1 {
			t.Errorf("Desktop received the wrong session, mode, or native request ID: %+v", request)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if status := desktopStatus.Load(); status != 0 {
			w.WriteHeader(int(status))
			return
		}
		if n == 2 {
			// The desktop accepted the message, but its HTTP acknowledgement was lost.
			if _, err := fmt.Fprintf(journal, "{\"type\":\"user/message\",\"seq\":2,\"data\":{\"source\":{\"rpcId\":%q},\"content\":[{\"type\":\"text\",\"text\":%q}]}}\n", request.RequestID, request.Content[0]["text"]); err != nil {
				t.Error(err)
			}
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		fmt.Fprintf(w, "{\"type\":\"server-response\",\"rpcId\":%q,\"result\":{\"ok\":true,\"value\":{\"accepted\":true}}}", wire.RPCID)
	}))
	defer desktop.Close()
	state, err := localstate.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	if err := state.Save(dsh.DesktopRemoteFile, dsh.RemoteGrant{Origin: desktop.URL, Value: cookie, Expires: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	engine, err := Open(state, Config{DSH: dsh.Config{Home: home}}, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	ctx := context.Background()
	if err := engine.RefreshDesktopProjects(ctx); err != nil {
		t.Fatal(err)
	}
	projectID := dsh.WorkspaceProjectID(home, project)
	thread := dshThread(projectID, native)
	writable := map[string]Grant{projectID: {Read: true, Send: true}}
	readonly := map[string]Grant{projectID: {Read: true}}
	invoke := func(device string, grants map[string]Grant, method, id string, fields map[string]string) Result {
		t.Helper()
		body := mustMarshal(t, map[string]any{"method": method, "request_id": id, "params": fields})
		return engine.Dispatch(ctx, device, &grants, true, []byte(body))
	}
	expect := func(result Result, state, code string) {
		t.Helper()
		if code != "" {
			if result.OK || result.Error.Code != code {
				t.Fatalf("expected %s, got %+v", code, result)
			}
			return
		}
		if !result.OK || result.Value.(Receipt).State != state || result.Value.(Receipt).ThreadID != thread {
			t.Fatalf("expected %s for the original thread, got %+v", state, result)
		}
	}
	scope := map[string]string{"project_id": projectID, "thread_id": thread}
	progress := invoke("phone", writable, "threads.read_progress", "", scope)
	if !progress.OK || progress.Value.(map[string]any)["execution"] != (dshExecution{Turn: "7", Status: "inProgress", CanQueue: true, CanSteer: true}) {
		t.Fatalf("wrong Desktop-owned capabilities: %+v", progress)
	}
	catalog := invoke("phone", writable, "permissions.list", "", scope)
	if !catalog.OK {
		t.Fatalf("could not read Desktop permissions: %+v", catalog)
	}
	permissions := catalog.Value.(map[string]any)["options"].([]map[string]string)
	if len(permissions) != 3 || permissions[0]["id"] != "read-only" || permissions[2]["id"] != "danger-full-access" {
		t.Fatalf("wrong Desktop permission catalog: %+v", permissions)
	}
	read := invoke("observer", readonly, "threads.read_progress", "", scope)
	if !read.OK || read.Value.(map[string]any)["execution"] != nil {
		t.Fatalf("read-only peer received write capabilities: %+v", read)
	}
	message := map[string]string{"project_id": projectID, "thread_id": thread, "text": "fixture"}
	const queueRequest, lostRequest, steerRequest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "cccccccccccccccccccccccccccccccc"
	expect(invoke("observer", readonly, "messages.send", queueRequest, message), "", "FORBIDDEN")
	message["model"] = "mobile-override"
	expect(invoke("phone", writable, "messages.send", queueRequest, message), "", "HARNESS_DESKTOP_SETTINGS")
	delete(message, "model")
	expect(invoke("phone", writable, "messages.send", queueRequest, message), "queued", "")
	expect(invoke("phone", writable, "messages.send", queueRequest, message), "queued", "")
	expect(invoke("phone", writable, "messages.send", lostRequest, message), "uncertain", "")
	check := map[string]string{"request_id": lostRequest}
	expect(invoke("observer", writable, "requests.status", "", check), "", "REQUEST_NOT_FOUND")
	expect(invoke("phone", writable, "requests.status", "", check), "submitted", "")
	expect(invoke("phone", writable, "messages.send", lostRequest, message), "submitted", "")
	message["turn_id"] = "6"
	expect(invoke("phone", writable, "messages.steer", steerRequest, message), "", "TURN_CHANGED")
	message["turn_id"] = "7"
	expect(invoke("phone", writable, "messages.steer", steerRequest, message), "steered", "")
	pairingFailure := func(id string) {
		t.Helper()
		result := invoke("phone", writable, "messages.send", id, message)
		expect(result, "failed", "")
		failure := result.Value.(Receipt).Error
		if failure == nil || failure.Code != "HARNESS_DESKTOP_PAIRING_REQUIRED" {
			t.Fatalf("the failed request did not tell the phone to pair again: %+v", failure)
		}
	}
	delete(message, "turn_id")
	desktopStatus.Store(http.StatusForbidden)
	pairingFailure("eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee")
	if _, _, err := dsh.LoadDesktopRemote(state.Path); err != nil {
		t.Fatalf("an operation-level 403 must not discard the existing pairing: %v", err)
	}
	desktopStatus.Store(http.StatusUnauthorized)
	const rejectedRequest = "ffffffffffffffffffffffffffffffff"
	pairingFailure(rejectedRequest)
	progress = invoke("phone", writable, "threads.read_progress", "", scope)
	if !progress.OK || progress.Value.(map[string]any)["execution"] != nil {
		t.Fatalf("the phone was still offered Desktop controls after a credential rejection: %+v", progress)
	}
	if _, _, err := dsh.LoadDesktopRemote(state.Path); err == nil {
		t.Fatal("a new state reader loaded the rejected grant")
	}
	pairingFailure(rejectedRequest)
	expect(invoke("phone", writable, "messages.send", "11111111111111111111111111111111", message), "", "HARNESS_DESKTOP_PAIRING_REQUIRED")
	if n := calls.Load(); n != 5 {
		t.Fatalf("expected no extra Desktop requests with the rejected credential, got %d", n)
	}

	desktopStatus.Store(0)
	repaired.Store(true)
	if err := state.Save(dsh.DesktopRemoteFile, dsh.RemoteGrant{Origin: desktop.URL, Value: replacementCookie, Expires: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	progress = invoke("phone", writable, "threads.read_progress", "", scope)
	if !progress.OK || progress.Value.(map[string]any)["execution"] != (dshExecution{Turn: "7", Status: "inProgress", CanQueue: true, CanSteer: true}) {
		t.Fatalf("fresh pairing did not restore Desktop controls: %+v", progress)
	}
	pairingFailure(rejectedRequest)
	expect(invoke("phone", writable, "messages.send", "22222222222222222222222222222222", message), "queued", "")
	message["permission_mode"] = "read-only"
	expect(invoke("phone", writable, "messages.send", "33333333333333333333333333333333", message), "queued", "")
	if !permissionSet.Load() {
		t.Fatal("Desktop permission was not switched before the prompt")
	}
	delete(message, "permission_mode")
	message["turn_id"] = "7"
	if _, err := fmt.Fprintln(journal, "{\"type\":\"turn/end\",\"seq\":3,\"data\":{\"turn\":7}}"); err != nil {
		t.Fatal(err)
	}
	expect(invoke("phone", writable, "messages.steer", "dddddddddddddddddddddddddddddddd", message), "", "TURN_CHANGED")
	if n := calls.Load(); n != 7 {
		t.Fatalf("Desktop received %d requests, expected exactly 7", n)
	}
}
