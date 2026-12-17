package session

import "github.com/icocoding/agentmate/proxy/connection"

func (e *Engine) connectionDirectory(grants *map[string]Grant, managed bool) Result {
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
	return success(map[string]any{"local_codex_status": status, "connections": rows})
}
