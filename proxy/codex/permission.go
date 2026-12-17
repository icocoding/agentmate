package codex

import (
	"context"
	"encoding/json"
)

// Only allow named presets. No sandbox roots, approval rules or native
// profile identifiers are accepted from the phone.
type ChatPermission struct {
	Profile  string
	Policy   any
	Reviewer string
}

func (p ChatPermission) Apply(params map[string]any) {
	if p.Profile == "" {
		return
	}
	params["permissions"] = p.Profile
	params["approvalPolicy"] = p.Policy
	params["approvalsReviewer"] = p.Reviewer
}

func PermissionOptions(ctx context.Context, call Call, cwd string) (map[string]ChatPermission, error) {
	var profiles struct {
		Data []struct {
			ID      string
			Allowed bool
		}
	}
	if err := call(ctx, "permissionProfile/list", map[string]string{"cwd": cwd}, &profiles); err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for _, profile := range profiles.Data {
		allowed[profile.ID] = profile.Allowed
	}
	result := map[string]ChatPermission{}
	if allowed[":workspace"] {
		result["request"] = ChatPermission{":workspace", "on-request", "user"}
		result["auto"] = ChatPermission{":workspace", "on-request", "auto_review"}
	}
	if allowed[":danger-full-access"] {
		result["full"] = ChatPermission{":danger-full-access", "never", "user"}
	}
	// Read the effective project config on its own host. Never forward its
	// contents to the client, or silently substitute defaults for custom rules.
	var effective struct {
		Config struct {
			Profile   string `json:"default_permissions"`
			Sandbox   string `json:"sandbox_mode"`
			Workspace *struct {
				Roots      []string `json:"writable_roots"`
				Network    bool     `json:"network_access"`
				ExcludeEnv bool     `json:"exclude_tmpdir_env_var"`
				ExcludeTmp bool     `json:"exclude_slash_tmp"`
			} `json:"sandbox_workspace_write"`
			Policy   json.RawMessage `json:"approval_policy"`
			Reviewer string          `json:"approvals_reviewer"`
		}
	}
	if err := call(ctx, "config/read", map[string]string{"cwd": cwd}, &effective); err != nil {
		return result, nil
	}
	cfg := effective.Config
	profile := cfg.Profile
	if profile == "" {
		profile = map[string]string{"danger-full-access": ":danger-full-access", "workspace-write": ":workspace", "read-only": ":read-only"}[cfg.Sandbox]
		if w := cfg.Workspace; cfg.Sandbox == "workspace-write" && w != nil && (w.Network || w.ExcludeEnv || w.ExcludeTmp || len(w.Roots) > 0) {
			// The named workspace preset would lose the custom filesystem rules.
			return result, nil
		}
	}
	if allowed[profile] && cfg.Reviewer != "" && len(cfg.Policy) > 0 && string(cfg.Policy) != "null" {
		result["custom"] = ChatPermission{profile, cfg.Policy, cfg.Reviewer}
	}
	return result, nil
}
