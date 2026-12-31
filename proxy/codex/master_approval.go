package codex

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
)

// The host's display string can omit arguments. Review the actual arguments
// and keep the action bound to this request, without granting persistence.
func (a *Interaction) masterApproval(raw json.RawMessage) {
	a.Kind, a.OneShot = "codex_master", true
	a.Options = []string{"decline"}
	a.Detail = "无法完整展示参数，请在电脑上核对后批准。"
	if len(raw) > 10*1024 || !json.Valid(raw) {
		return
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var args map[string]any
	if decoder.Decode(&args) != nil || args == nil || !reviewableMasterValue(args, 0) {
		return
	}
	if a.Tool == "create_task" {
		for _, field := range []string{"transport", "serverId", "message"} {
			value, ok := args[field].(string)
			if !ok || strings.TrimSpace(value) == "" {
				return
			}
		}
	}
	detail, err := json.Marshal(args)
	if err != nil || FitJSONString(string(detail), 10*1024) != string(detail) {
		return
	}
	a.Detail = string(detail)
	a.Options = []string{"accept", "decline"}
}

var masterSecretField = regexp.MustCompile(`(?i)(password|passwd|secret|token|credential|api[-_]?key|authorization|private[-_]?key|cookie|headers?)`)
var masterSecretValue = regexp.MustCompile(`(?i)(bearer\s+\S+|-----BEGIN [A-Z ]*PRIVATE KEY-----|(?:api[-_]?key|password|secret|token)\s*[:=]\s*\S+|sk-[a-z0-9_-]{16,})`)

func reviewableMasterValue(value any, depth int) bool {
	if depth > 8 {
		return false
	}
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			if !mcpToolName.MatchString(key) || masterSecretField.MatchString(key) || !reviewableMasterValue(child, depth+1) {
				return false
			}
		}
	case []any:
		for _, child := range v {
			if !reviewableMasterValue(child, depth+1) {
				return false
			}
		}
	case string:
		return !masterSecretValue.MatchString(v) && !strings.ContainsAny(v, "\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069")
	}
	return true
}
