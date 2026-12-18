package session

import (
	"context"
	"time"

	"github.com/icocoding/agentmate/proxy/codex"
	"github.com/icocoding/agentmate/proxy/connection"
)

func (e *Engine) connectionDirectory(ctx context.Context, grants *map[string]Grant, managed bool) Result {
	visible := map[string]bool{}
	localDSH := false
	for _, project := range e.Projects() {
		if !e.grant(grants, project.ID, true).Read {
			continue
		}
		if project.SourceID != "" {
			visible[project.SourceID] = true
		} else if project.Host == "dsh" {
			localDSH = true
		}
	}
	rows := []map[string]string{}
	if localDSH {
		rows = append(rows, map[string]string{
			"id": "local-harness", "kind": "local-harness", "label": "DeepSeek Harness Desktop",
		})
	}
	profiles, _, err := e.connectionProfiles()
	if err != nil {
		return Reject("HOST_ERROR", "电脑暂时无法读取连接配置")
	}
	for _, profile := range profiles {
		if managed || visible[profile.ID] {
			if !connection.ValidID(profile.ID) || connection.Title(profile.Kind) == "" {
				continue
			}
			rows = append(rows, map[string]string{
				"id": profile.ID, "kind": profile.Kind, "label": profile.Label,
			})
		}
	}
	status := "unavailable"
	if e.host.Connected() {
		status = "ready"
	}
	reply := map[string]any{"local_codex_status": status, "connections": rows}
	if status == "ready" {
		e.describeCodexAccount(ctx, reply)
	}
	return success(reply)
}

// describeCodexAccount reports the login the App Server serves and, when the
// desktop has since signed in to another account, the login it will switch
// to once the App Server restarts.
func (e *Engine) describeCodexAccount(ctx context.Context, reply map[string]any) {
	query, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	host, err := codex.HostAccount(query, e.host.Call)
	if err != nil || (host.Email == "" && host.Plan == "") {
		return
	}
	reply["local_codex_account"] = accountFields(host)
	if login, ok := codex.DesktopLogin(); ok && host.ID != "" && login.ID != host.ID {
		reply["local_codex_login"] = accountFields(login)
	}
}

func accountFields(account codex.Account) map[string]string {
	return map[string]string{"email": account.Email, "plan": account.Plan}
}
