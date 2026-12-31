package codex

import (
	"encoding/json"
	"regexp"
	"strings"
)

var mcpToolName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)

// Only recognized empty-form approvals can be answered from the phone.
// Other MCP servers expose just the tool identity.
func (a *Interaction) mcpToolApproval(raw json.RawMessage) bool {
	var form struct {
		ServerName string
		Mode       string
		Message    string
		Schema     struct {
			Type       string
			Properties map[string]json.RawMessage
			Required   []string
		} `json:"requestedSchema"`
		Meta struct {
			Kind      string          `json:"codex_approval_kind"`
			Connector string          `json:"connector_id"`
			Tool      string          `json:"tool_name"`
			Params    json.RawMessage `json:"tool_params"`
		} `json:"_meta"`
	}
	if json.Unmarshal(raw, &form) != nil || a.turn == "" ||
		form.Mode != "form" || form.Meta.Kind != "mcp_tool_call" ||
		!mcpToolName.MatchString(form.ServerName) || !mcpToolName.MatchString(form.Meta.Tool) ||
		form.Schema.Type != "object" || form.Schema.Properties == nil ||
		len(form.Schema.Properties) != 0 || len(form.Schema.Required) != 0 {
		return false
	}
	if form.ServerName != "cua_repl" && form.Meta.Connector != "computer-use" {
		a.Kind, a.Tool = "mcp_tool", form.Meta.Tool
		a.Reason = form.ServerName + " · " + form.Meta.Tool
		if form.ServerName == "codex_master" && form.Meta.Connector == "" {
			a.masterApproval(form.Meta.Params)
		}
		return true
	}
	if form.ServerName != "cua_repl" || form.Meta.Connector != "computer-use" {
		return false
	}
	var params map[string]json.RawMessage
	if json.Unmarshal(form.Meta.Params, &params) != nil || len(params) == 0 || strings.TrimSpace(form.Message) == "" {
		return false
	}
	a.Kind, a.Tool, a.OneShot = "computer_use", form.Meta.Tool, true
	a.Reason = FitJSONString(form.Message, 2000)
	a.Detail = formattedInteractionJSON(form.Meta.Params)
	return true
}
