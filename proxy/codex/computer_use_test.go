package codex

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const computerUseForm = `{
  "threadId":"one","turnId":"turn","serverName":"cua_repl","mode":"form",
  "message":"Allow Computer Use to use \"AgmaCheck\"?",
  "requestedSchema":{"type":"object","properties":{}},
  "_meta":{"codex_approval_kind":"mcp_tool_call","connector_id":"computer-use",
    "tool_name":"click","tool_params":{"app":"link.agentmate.test.agmacheck","element":2},
    "persist":["session","always"],"private":"not-for-mobile"}
}`

func TestComputerUseDecision(t *testing.T) {
	for _, decision := range []string{"accept", "decline"} {
		t.Run(decision, func(t *testing.T) {
			var q InteractionQueue
			q.Observe(json.RawMessage("17"), "mcpServer/elicitation/request", json.RawMessage(computerUseForm))
			pending := q.Pending("one")
			if len(pending) != 1 || !pending[0].OneShot || pending[0].Tool != "click" || pending[0].Kind != "computer_use" {
				t.Fatalf("unexpected request: %+v", pending)
			}
			data, _ := json.Marshal(pending)
			if strings.Contains(string(data), "not-for-mobile") || strings.Contains(string(data), "always") {
				t.Fatal("metadata leaked into the mobile request")
			}
			id := pending[0].ID
			var wire []byte
			respond := func(thread, action string) error {
				return q.Respond(context.Background(), thread, id, action, nil, nil, func(value any) error {
					wire, _ = json.Marshal(value)
					return nil
				})
			}
			if !errors.Is(respond("two", decision), ErrInteractionGone) || !errors.Is(respond("one", "always"), ErrInteractionInvalid) {
				t.Fatal("unscoped approval accepted")
			}
			if err := respond("one", decision); err != nil {
				t.Fatal(err)
			}
			want := `{"id":17,"jsonrpc":"2.0","result":{"action":"decline"}}`
			if decision == "accept" {
				want = `{"id":17,"jsonrpc":"2.0","result":{"action":"accept","content":{}}}`
			}
			if string(wire) != want || len(q.Pending("one")) != 0 || !errors.Is(respond("one", decision), ErrInteractionGone) {
				t.Fatalf("unexpected response: %s", wire)
			}
		})
	}
}

func TestComputerUseRejectsOtherForms(t *testing.T) {
	for _, raw := range []string{
		strings.Replace(computerUseForm, "cua_repl", "other", 1),
		strings.Replace(computerUseForm, "computer-use", "other", 1),
		strings.Replace(computerUseForm, "form", "url", 1),
		strings.Replace(computerUseForm, `"properties":{}`, `"properties":{"token":{"type":"string"}}`, 1),
	} {
		var q InteractionQueue
		q.Observe(json.RawMessage("17"), "mcpServer/elicitation/request", json.RawMessage(raw))
		if len(q.Pending("one")) != 0 {
			t.Fatal("unrelated request exposed for approval")
		}
	}
}

func TestUnrelatedMCPToolShowsOnlyReviewContext(t *testing.T) {
	var q InteractionQueue
	raw := json.RawMessage(`{
		"threadId":"one","turnId":"turn","serverName":"other_mcp","mode":"form",
		"message":"private prompt","requestedSchema":{"type":"object","properties":{}},
		"_meta":{"codex_approval_kind":"mcp_tool_call","tool_name":"create_task",
			"tool_params":{"serverId":"chat-node","agentId":"yueju","message":"private task"},
			"persist":["always"]}
	}`)
	q.Observe(json.RawMessage("18"), "mcpServer/elicitation/request", raw)
	items := q.Pending("one")
	if len(items) != 1 || items[0].Kind != "mcp_tool" || items[0].Tool != "create_task" || len(items[0].Options) != 0 {
		t.Fatalf("expected a read-only tool request, got %+v", items)
	}
	data, _ := json.Marshal(items)
	if !strings.Contains(string(data), "other_mcp") || strings.Contains(string(data), "private") || strings.Contains(string(data), "always") {
		t.Fatal("missing tool identity or unexpected sensitive content")
	}
	if len(q.Pending("two")) != 0 {
		t.Fatal("request escaped its conversation")
	}
	for _, choice := range []string{"accept", "decline", "cancel"} {
		err := q.Respond(context.Background(), "one", items[0].ID, choice, nil, nil, func(any) error {
			t.Fatal("read-only request was submitted")
			return nil
		})
		if !errors.Is(err, ErrInteractionInvalid) {
			t.Fatalf("unexpected result for %s: %v", choice, err)
		}
	}
	q.Observe(nil, "serverRequest/resolved", json.RawMessage(`{"threadId":"one","requestId":18}`))
	if len(q.Pending("one")) != 0 {
		t.Fatal("stale request survived resolution")
	}
}
