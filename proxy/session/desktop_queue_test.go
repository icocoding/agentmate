package session

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/icocoding/agentmate/proxy/codex"
	"github.com/icocoding/agentmate/proxy/localstate"
)

func TestDesktopHistoryConfirmsOnlyMatchingReceipt(t *testing.T) {
	state, err := localstate.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	engine, err := Open(state, Config{}, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	thread := ThreadGrant{Project: "project", ID: "thread"}
	row := record{Project: thread.Project, NativeRequest: "own", Receipt: Receipt{ThreadID: thread.ID, State: "queued"}}
	for _, key := range []string{"phone/one", "other/one"} {
		if err := engine.persist(key, row); err != nil {
			t.Fatal(err)
		}
	}
	history := []codex.Entry{
		{TurnID: "other", Item: codex.Item{Type: "agentMessage", Text: "different turn"}},
		{TurnID: "turn", Item: codex.Item{Type: "agentMessage", Text: "progress", Phase: "commentary"}},
		{TurnID: "turn", Item: codex.Item{Type: "userMessage", ClientID: "own"}},
	}
	engine.confirmHistoryReplies("phone", thread, history)
	if engine.records["phone/one"].Receipt.State != "queued" {
		t.Fatal("progress or another turn confirmed the submission")
	}
	history[1].Item.Phase = "final_answer"
	engine.confirmHistoryReplies("phone", thread, history)
	if engine.records["phone/one"].Receipt.State != "has_reply" || engine.records["other/one"].Receipt.State != "queued" {
		t.Fatal("receipt did not match the requesting device")
	}
}

func TestDesktopTurnRequiresNativeEvidence(t *testing.T) {
	for status, want := range map[string]string{"completed": "idle", "inProgress": "running", "interrupted": "interrupted", "failed": "failed", "": "not_loaded"} {
		details := map[string]any{"run_status": "not_loaded", "writer_owner": "desktop"}
		applyDesktopTurn(details, codex.TurnState{ID: "turn", Status: status})
		if details["run_status"] != want || details["writer_owner"] != "desktop" {
			t.Fatalf("unexpected status for %q: %v", status, details)
		}
	}
}

func TestDesktopQueueUsesOriginalTurnAndDoesNotRepeatAfterRestart(t *testing.T) {
	for _, tc := range []struct {
		name, immediate, observedTurn, finalState string
	}{
		{"confirmed", "", "original-turn", "steered"},
		{"reply lost", "QUEUE_STEER_PENDING", "original-turn", "steered"},
		{"queue drained by Desktop", "QUEUE_STEER_PENDING", "next-turn", "QUEUE_MESSAGE_MOVED"},
		{"turn ended", "TURN_CHANGED", "", "queued"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, err := canonicalDirectory(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			const (
				thread     = "native-thread"
				queuedID   = "queued-original"
				request    = "b33e4db3420e4713ad7f0183756d78b7"
				nativeID   = "033e4db3420e4713ad7f0183756d78b7"
				original   = "original-turn"
				nativeText = "synthetic queued prompt"
			)
			var confirmed, showQueue atomic.Bool
			showQueue.Store(true)
			host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
				if err != nil {
					return
				}
				defer ws.Close()
				for {
					var msg struct {
						ID     json.RawMessage
						Method string
						Params map[string]any
					}
					if ws.ReadJSON(&msg) != nil {
						return
					}
					if len(msg.ID) == 0 {
						continue
					}
					reply := map[string]any{}
					switch msg.Method {
					case "initialize":
					case "thread/read":
						reply["thread"] = map[string]any{"id": thread, "cwd": root, "name": "Desktop fixture", "originator": "Codex Desktop", "status": map[string]string{"type": "notLoaded"}}
					case "thread/queue/list":
						rows := []map[string]any{}
						if showQueue.Load() {
							rows = append(rows, map[string]any{"id": queuedID, "clientUserMessageId": nativeID,
								"input": []map[string]string{{"type": "text", "text": nativeText}}})
						}
						reply["data"] = rows
					case "thread/items/list":
						rows := []map[string]any{}
						if confirmed.Load() {
							rows = append(rows, map[string]any{"turnId": tc.observedTurn,
								"item": map[string]string{"type": "userMessage", "id": "original", "clientUserMessageId": nativeID}})
						}
						reply["data"] = rows
					default:
						t.Errorf("Desktop steering was not authorized to send host RPC %q", msg.Method)
						_ = ws.WriteJSON(map[string]any{"id": msg.ID, "error": map[string]any{"code": -32601, "message": "operation unavailable"}})
						continue
					}
					if ws.WriteJSON(map[string]any{"id": msg.ID, "result": reply}) != nil {
						return
					}
				}
			}))
			defer host.Close()
			token := filepath.Join(root, "token")
			if err := os.WriteFile(token, []byte("test-only-host-token"), 0600); err != nil {
				t.Fatal(err)
			}
			config := Config{
				Host:     codex.HostConfig{URL: "ws" + strings.TrimPrefix(host.URL, "http"), TokenFile: token},
				Projects: []Project{{ID: "project", Path: root, Label: "Synthetic"}},
				Threads:  []ThreadGrant{{ID: thread, Project: "project", Read: true, Send: true}},
			}
			state, err := localstate.Open(filepath.Join(root, "state"))
			if err != nil {
				t.Fatal(err)
			}
			defer state.Close()
			engine, err := Open(state, config, "queue-test")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { engine.Close() }()
			if err := engine.persist("phone/"+request, record{Project: "project", Method: "messages.send", NativeRequest: nativeID,
				Receipt: Receipt{RequestID: request, ThreadID: thread, State: "queued"}}); err != nil {
				t.Fatal(err)
			}
			calls := 0
			bridge := func(_ context.Context, target codex.Thread, turn, text string) (string, string) {
				if turn == "" {
					return "active", original
				}
				calls++
				if turn != original || text != nativeText || target.ID != thread {
					t.Fatalf("wrong original Desktop input: %q, %q, %q", target.ID, turn, text)
				}
				if tc.immediate == "TURN_CHANGED" {
					return "changed", ""
				}
				if tc.immediate == "" {
					confirmed.Store(true)
				}
				return "pressed", original
			}
			engine.desktopQueue = bridge
			grants := map[string]Grant{"project": {Read: true, Send: true}}
			scope := map[string]string{"project_id": "project", "thread_id": thread, "request_id": request, "decision": "steer", "turn_id": original}
			invoke := func(device, method string, params any) Result {
				raw, err := json.Marshal(map[string]any{"method": method, "params": params})
				if err != nil {
					t.Fatal(err)
				}
				return engine.Dispatch(context.Background(), device, &grants, true, raw)
			}
			require := func(got Result, want string) {
				t.Helper()
				if !got.OK {
					if got.Error.Code != want {
						t.Fatalf("expected %q, received %q", want, got.Error.Code)
					}
					return
				}
				if receipt, ok := got.Value.(Receipt); !ok || receipt.State != want || receipt.RequestID != request {
					t.Fatalf("expected original receipt in state %q, received %+v", want, got.Value)
				}
			}
			list := invoke("phone", "messages.queue", map[string]string{"project_id": "project", "thread_id": thread})
			items := list.Value.(map[string]any)["items"].([]queueRow)
			if len(items) != 1 || items[0].DesktopTurn != original {
				t.Fatalf("original queue row did not expose Desktop steering: %+v", list)
			}
			require(invoke("other-device", "messages.queue", scope), "REQUEST_NOT_FOUND")
			if calls != 0 {
				t.Fatal("another device caused a Desktop action")
			}
			want := tc.immediate
			if want == "" {
				want = "steered"
			}
			require(invoke("phone", "messages.queue", scope), want)

			if tc.finalState == "queued" {
				if !showQueue.Load() || engine.records["phone/"+request].DesktopSteerTurn != "" || calls != 1 {
					t.Fatal("turn change must leave the original row on its queue")
				}
				require(invoke("phone", "requests.status", map[string]string{"request_id": request}), "queued")
				return
			}

			engine.Close()
			engine, err = Open(state, config, "queue-test")
			if err != nil {
				t.Fatal(err)
			}
			engine.desktopQueue = bridge
			showQueue.Store(false)
			confirmed.Store(true)
			require(invoke("phone", "messages.queue", scope), tc.finalState)
			want = tc.finalState
			if want == "QUEUE_MESSAGE_MOVED" {
				want = "submitted"
			}
			require(invoke("phone", "requests.status", map[string]string{"request_id": request}), want)
			if calls != 1 {
				t.Fatalf("Desktop was asked to apply the original action %d times", calls)
			}
		})
	}
}
