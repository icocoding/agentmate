package session

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/icocoding/agentmate/proxy/codex"
)

func (e *Engine) settings(ctx context.Context, grants *map[string]Grant, method string, p params) Result {
	g := e.grant(grants, p.Project, true)
	var native codex.Thread
	if p.Thread == "" {
		project, ok := e.project(p.Project)
		if !ok || !g.Create {
			return forbidden()
		}
		if !project.Native.Remote {
			cwd, err := canonicalDirectory(project.Path)
			if err != nil || cwd != project.Path {
				return forbidden()
			}
		}
		native.CWD = project.Path
	} else {
		t := e.readGrant(ctx, grants, p)
		if !g.Read || !t.Read || t.Project != p.Project ||
			(method != "permissions.list" && (!g.Send || !t.Send)) {
			return forbidden()
		}
		var outcome Result
		native, outcome = e.authorizedThread(ctx, t)
		if !outcome.OK {
			return outcome
		}
	}
	if method == "permissions.list" {
		read := e.permissions(ctx, native)
		if !read.OK {
			return read
		}
		response := read.Value.(map[string]any)
		if (native.ID == "" && g.Create) || (native.ID != "" && g.Send && e.readGrant(ctx, grants, p).Send) {
			choices, err := codex.PermissionOptions(ctx, e.host.Call, native.CWD)
			if err != nil && !codex.Unsupported(err) {
				return hostFailure(err)
			}
			available := map[string]bool{}
			for key := range choices {
				available[key] = true
			}
			if native.ID == "" {
				available["custom"] = true
			}
			response["available"] = available
		}
		return read
	}
	current, err := e.modelContext(ctx, native)
	if err != nil {
		return hostFailure(err)
	}
	models, err := codex.ListModels(ctx, e.host.Call, current.ModelProvider)
	if err != nil {
		return Reject("MODEL_LIST_FAILED", "当前 Codex 无法提供模型列表")
	}
	if method == "models.list" {
		return success(map[string]any{"current": codex.ModelID(current.Model), "models": models})
	}
	option := findModel(models, current, p.Model)
	if option == nil {
		return Reject("MODEL_UNAVAILABLE", "请先选择一个可用的 Codex 模型")
	}
	effort := ""
	if option.ID == current.Model && supportsEffort(*option, current.ReasoningEffort) {
		effort = current.ReasoningEffort
	} else if supportsEffort(*option, option.DefaultEffort) {
		effort = option.DefaultEffort
	}
	return success(map[string]any{"current": effort, "options": option.Efforts})
}

func (e *Engine) modelContext(ctx context.Context, native codex.Thread) (codex.Thread, error) {
	if native.ID != "" {
		return native, nil
	}
	settings, err := codex.ReadProjectSettings(ctx, e.host.Call, native.CWD)
	native.Model = settings.Model
	native.ModelProvider = settings.ModelProvider
	native.ReasoningEffort = settings.ReasoningEffort
	return native, err
}

func findModel(models []codex.ModelOption, current codex.Thread, selected string) *codex.ModelOption {
	target := selected
	if target == "" {
		target = current.Model
	}
	for i := range models {
		if (target != "" && models[i].ID == target) || (target == "" && models[i].Default) {
			return &models[i]
		}
	}
	return nil
}

func supportsEffort(model codex.ModelOption, effort string) bool {
	return slices.ContainsFunc(model.Efforts, func(option codex.EffortOption) bool { return option.ID == effort })
}

func validateSettings(models []codex.ModelOption, current codex.Thread, p params) Result {
	option := findModel(models, current, p.Model)
	if option == nil {
		return Reject("MODEL_UNAVAILABLE", "所选模型已不可用，请重新选择")
	}
	if p.Effort != "" && !supportsEffort(*option, p.Effort) {
		return Reject("REASONING_UNAVAILABLE", "此模型不支持所选推理强度")
	}
	return success(nil)
}

func (e *Engine) permissions(ctx context.Context, native codex.Thread) Result {
	if native.ID != "" && (native.Status.Type == "idle" || native.Status.Type == "active") {
		// Rejoin an already loaded thread with no overrides on a short-lived
		// connection. Only use settings reported for the authorized thread.
		host := e.host.DisconnectedCopy()
		defer host.Close()
		var active struct {
			Thread   codex.Thread
			Approval json.RawMessage `json:"approvalPolicy"`
			Reviewer string          `json:"approvalsReviewer"`
			Sandbox  struct{ Type string }
			Profile  struct{ ID string } `json:"activePermissionProfile"`
		}
		err := host.Call(ctx, "thread/resume", map[string]any{"threadId": native.ID, "excludeTurns": true}, &active)
		if err == nil && active.Thread.ID == native.ID && active.Thread.CWD == native.CWD {
			sandbox := map[string]string{
				"readOnly": "read-only", "workspaceWrite": "workspace-write",
				"dangerFullAccess": "danger-full-access", "externalSandbox": "external",
			}[active.Sandbox.Type]
			label := permissionLabel(active.Profile.ID, sandbox, active.Approval, active.Reviewer)
			if label != "" {
				return success(map[string]any{"scope": "session", "current": label})
			}
		}
	}
	cfg, err := codex.ReadProjectSettings(ctx, e.host.Call, native.CWD)
	if err != nil {
		return hostFailure(err)
	}
	return success(map[string]any{
		"scope":   "project",
		"session": native.ID != "",
		"current": permissionLabel(cfg.Permission, cfg.Sandbox, cfg.Approval, cfg.Reviewer),
	})
}

func permissionLabel(profile, sandbox string, policy json.RawMessage, reviewer string) string {
	fs := ""
	switch {
	case profile == ":danger-full-access" || profile == "" && sandbox == "danger-full-access":
		fs = "完全访问"
	case profile == ":workspace" || profile == "" && sandbox == "workspace-write":
		fs = "工作区写入"
	case profile == ":read-only" || profile == "" && sandbox == "read-only":
		fs = "只读"
	case profile != "" || sandbox == "external":
		fs = "自定义"
	}
	var approval string
	_ = json.Unmarshal(policy, &approval)
	var summary []string
	if fs != "" {
		summary = append(summary, fs)
	}
	switch approval {
	case "never":
		summary = append(summary, "无需批准")
	case "on-request", "on-failure", "untrusted":
		if reviewer == "auto_review" {
			summary = append(summary, "替我批准")
		} else {
			summary = append(summary, "请求批准")
		}
	default:
		if len(policy) > 0 && policy[0] == '{' {
			summary = append(summary, "自定义审批")
		}
	}
	return strings.Join(summary, " · ")
}
