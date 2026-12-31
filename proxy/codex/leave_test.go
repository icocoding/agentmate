package codex

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestLeaveThread(t *testing.T) {
	for _, tc := range []struct {
		name, status, response string
		queued, unsubscribe    bool
		wantErr                error
	}{
		{"active", "active", "", false, false, ErrLeaveBusy},
		{"queued", "idle", "", true, false, ErrLeaveBusy},
		{"idle", "idle", "unsubscribed", false, true, nil},
		{"already left", "idle", "notSubscribed", false, true, nil},
		{"unloaded", "notLoaded", "notLoaded", false, true, nil},
		{"missing confirmation", "idle", "", false, true, errInvalidUnsubscribe},
	} {
		t.Run(tc.name, func(t *testing.T) {
			thread := Thread{ID: "original", Status: ThreadStatus{Type: tc.status}}
			var called bool
			call := func(_ context.Context, method string, params, reply any) error {
				switch method {
				case "thread/queue/list":
					if tc.queued {
						reply.(*QueuePage).Data = []QueueEntry{{ID: "pending"}}
					}
					return nil
				case "thread/unsubscribe":
					if called || params.(map[string]string)["threadId"] != thread.ID {
						t.Fatal("unexpected unsubscribe target or duplicate call")
					}
					called = true
					return json.Unmarshal([]byte(`{"status":"`+tc.response+`"}`), reply)
				default:
					t.Fatalf("unexpected RPC %s", method)
					return nil
				}
			}
			err := LeaveThread(context.Background(), call, thread)
			if called != tc.unsubscribe || !errors.Is(err, tc.wantErr) {
				t.Fatalf("unsubscribe=%v, error=%v", called, err)
			}
		})
	}
}
