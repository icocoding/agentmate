package codex

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode"
)

type ModelOption struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Default       bool           `json:"default,omitempty"`
	DefaultEffort string         `json:"-"`
	Efforts       []EffortOption `json:"-"`
}

type EffortOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func ModelID(id string) string {
	if len(id) > 192 || strings.IndexFunc(id, func(r rune) bool {
		return unicode.IsControl(r) || unicode.IsSpace(r)
	}) >= 0 {
		return ""
	}
	return id
}

func ListModels(ctx context.Context, call Call, provider string) ([]ModelOption, error) {
	models := []ModelOption{}
	params := map[string]any{"limit": 100, "includeHidden": false}
	if provider != "" {
		params["modelProvider"] = provider
	}
	seen := map[string]bool{}
	for page := 0; page < 8; page++ {
		var reply struct {
			Data []struct {
				Model, DisplayName, DefaultReasoningEffort string
				Hidden, IsDefault                          bool
				SupportedReasoningEfforts                  []struct{ ReasoningEffort string }
			}
			Next string `json:"nextCursor"`
		}
		if err := call(ctx, "model/list", params, &reply); err != nil {
			return nil, err
		}
		for _, item := range reply.Data {
			id := ModelID(item.Model)
			if id == "" || item.Hidden || seen[id] {
				continue
			}
			seen[id] = true
			name := strings.Join(strings.Fields(item.DisplayName), " ")
			if name == "" || len(name) > 192 {
				name = id
			}
			option := ModelOption{ID: id, Name: name, Default: item.IsDefault, DefaultEffort: ModelID(item.DefaultReasoningEffort), Efforts: []EffortOption{}}
			for _, effort := range item.SupportedReasoningEfforts {
				level := ModelID(effort.ReasoningEffort)
				if level != "" && !slices.ContainsFunc(option.Efforts, func(e EffortOption) bool { return e.ID == level }) {
					option.Efforts = append(option.Efforts, EffortOption{ID: level, Name: level})
				}
			}
			models = append(models, option)
			if len(models) == 200 {
				return models, nil
			}
		}
		if reply.Next == "" {
			return models, nil
		}
		if reply.Next == params["cursor"] {
			break
		}
		params["cursor"] = reply.Next
	}
	return nil, &RPCError{Code: -32000, Message: "incomplete native model catalog"}
}

type ProjectSettings struct {
	Model           string
	ModelProvider   string          `json:"model_provider"`
	ReasoningEffort string          `json:"model_reasoning_effort"`
	Permission      string          `json:"default_permissions"`
	Sandbox         string          `json:"sandbox_mode"`
	Approval        json.RawMessage `json:"approval_policy"`
	Reviewer        string          `json:"approvals_reviewer"`
}

func ReadProjectSettings(ctx context.Context, call Call, cwd string) (ProjectSettings, error) {
	var response struct{ Config ProjectSettings }
	err := call(ctx, "config/read", map[string]string{"cwd": cwd}, &response)
	return response.Config, err
}
