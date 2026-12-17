package dsh

import (
	"encoding/json"

	"github.com/icocoding/agentmate/proxy/codex"
)

type ToolApproval struct {
	CallID string          `json:"toolCallId"`
	Title  string          `json:"title"`
	Input  json.RawMessage `json:"rawInput"`
}

type PermissionOption struct {
	Kind string `json:"kind"`
	ID   string `json:"optionId"`
}

// ToolProposals keeps only complete tool descriptions shown to the operator.
type ToolProposals map[string]string

func (tools ToolProposals) Update(kind, status string, tool ToolApproval) {
	if tool.CallID == "" {
		return
	}
	if kind == "tool_call" {
		delete(tools, tool.CallID)
		if len(tools) < 32 && tool.Title != "" && len(tool.Input) > 0 && string(tool.Input) != "null" {
			detail := tool.Title + "\n" + string(tool.Input)
			if codex.FitJSONString(detail, 8192) == detail {
				tools[tool.CallID] = detail
			}
		}
	} else if kind == "tool_call_update" && (status == "completed" || status == "failed") {
		delete(tools, tool.CallID)
	}
}

// Take consumes a tool proposal so it cannot authorize another request.
func (tools ToolProposals) Take(id string) string {
	detail := tools[id]
	delete(tools, id)
	return detail
}

// PermissionChoices maps the app's allow/deny actions to unambiguous, one-shot
// ACP choices. A lone reject option can still be used for an incomplete request.
func PermissionChoices(options []PermissionOption) (allow, deny string) {
	var allowCount, denyCount int
	for _, option := range options {
		switch option.Kind {
		case "allow_once":
			allow, allowCount = option.ID, allowCount+1
		case "reject_once":
			deny, denyCount = option.ID, denyCount+1
		}
	}
	if denyCount != 1 || deny == "" {
		return "", ""
	}
	for _, option := range options {
		if option.ID == deny && option.Kind != "reject_once" {
			return "", ""
		}
		if option.ID == allow && option.Kind != "allow_once" {
			allow = ""
		}
	}
	if allowCount != 1 {
		allow = ""
	}
	return allow, deny
}
