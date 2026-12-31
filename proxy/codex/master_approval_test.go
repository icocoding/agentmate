package codex

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestMasterApprovalRequiresReviewableArguments(t *testing.T) {
	for _, args := range []string{
		`{"serverId":"node","message":"missing transport"}`,
		`{"headers":{"Authorization":"private-value"}}`,
		`{"message":"Bearer private-value"}`,
		`{"message":"` + strings.Repeat("x", 11000) + `"}`,
		`null`,
	} {
		var q InteractionQueue
		q.Observe(json.RawMessage("18"), "mcpServer/elicitation/request", json.RawMessage(`{
			"threadId":"one","turnId":"turn","serverName":"codex_master","mode":"form",
			"requestedSchema":{"type":"object","properties":{}},
			"_meta":{"codex_approval_kind":"mcp_tool_call","tool_name":"create_task","tool_params":`+args+`}
		}`))
		items := q.Pending("one")
		if len(items) != 1 || !slices.Equal(items[0].Options, []string{"decline"}) || strings.Contains(items[0].Detail, "private-value") {
			t.Fatal("incomplete or sensitive arguments must not be approved")
		}
		err := q.Respond(context.Background(), "one", items[0].ID, "accept", nil, nil, func(any) error {
			t.Fatal("unreviewable request was approved")
			return nil
		})
		if !errors.Is(err, ErrInteractionInvalid) {
			t.Fatal(err)
		}
	}
}
