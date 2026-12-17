package dsh

import (
	"strings"

	"github.com/icocoding/agentmate/proxy/codex"
)

// ToolTrace pairs journal calls with their settled results within one turn.
// Only the sanitized name and completion metadata leave the desktop reader.
type ToolTrace map[string]toolCall

type toolCall struct {
	name string
	at   int64
}

func (t ToolTrace) Start(id, name string, at int64) {
	if id != "" && len(t) < 512 {
		t[id] = toolCall{name: codex.FitJSONString(strings.Join(strings.Fields(name), " "), 128), at: at}
	}
}

func (t ToolTrace) Settle(id string, at int64, failed bool) *codex.TimelineActivity {
	call, ok := t[id]
	if !ok {
		return nil
	}
	delete(t, id)
	status := "completed"
	if failed {
		status = "failed"
	}
	record := &codex.TimelineActivity{Kind: "tool", Status: status, Preview: call.name}
	if call.at > 0 && at >= call.at {
		duration := at - call.at
		record.Duration = &duration
	}
	return record
}
