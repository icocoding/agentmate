package codex

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
)

func TestQueueStartsOnlyTheIdleHeadAfterAcceptance(t *testing.T) {
	for _, tc := range []struct {
		name, status, afterResume string
		addErr, resumeErr         error
		want                      []string
	}{
		{"unsupported", "notLoaded", "", &RPCError{Code: -32601}, nil, []string{"add"}},
		{"active", "active", "", nil, nil, []string{"add", "read"}},
		{"idle", "idle", "", nil, nil, []string{"add", "read", "list", "start"}},
		{"unloaded", "notLoaded", "idle", nil, nil, []string{"add", "read", "resume", "read", "list", "start"}},
		{"another writer", "notLoaded", "", nil, &RPCError{Code: -32600}, []string{"add", "read", "resume"}},
		{"active after resume", "notLoaded", "active", nil, nil, []string{"add", "read", "resume", "read"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			thread := Thread{ID: "original", CWD: "/project", Status: ThreadStatus{Type: tc.status}}
			call := func(_ context.Context, method string, params, reply any) error {
				switch method {
				case "thread/queue/add":
					calls = append(calls, "add")
					if tc.addErr != nil {
						return tc.addErr
					}
					return json.Unmarshal([]byte(`{"queuedSubmission":{"id":"new","clientUserMessageId":"request"}}`), reply)
				case "thread/read":
					calls = append(calls, "read")
				case "thread/resume":
					calls = append(calls, "resume")
					if tc.resumeErr != nil {
						return tc.resumeErr
					}
					thread.Status.Type = tc.afterResume
				case "thread/queue/list":
					calls = append(calls, "list")
					reply.(*QueuePage).Data = []QueueEntry{{ID: "earlier"}}
					return nil
				case "thread/queue/start":
					calls = append(calls, "start")
					if params.(map[string]string)["queuedSubmissionId"] != "earlier" {
						t.Fatal("skipped the original queue head")
					}
					return nil
				default:
					t.Fatalf("unexpected RPC %s", method)
				}
				data, _ := json.Marshal(map[string]Thread{"thread": thread})
				return json.Unmarshal(data, reply)
			}
			err := Queue(context.Background(), call, thread.ID, "request", nil)
			if !slices.Equal(calls, tc.want) || (tc.addErr == nil && err != nil) ||
				(tc.addErr != nil && !errors.Is(err, ErrQueueUnsupported)) {
				t.Fatalf("calls %v, error %v", calls, err)
			}
		})
	}
}
