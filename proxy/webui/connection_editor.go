package webui

import "github.com/icocoding/agentmate/proxy/connection"

type ConnectionEditor struct {
	ID, Kind, Label, Endpoint string
	Action, RemoveHref        string
	CSRF, Revision            string
	HasToken                  bool
}

func (p ConnectionEditor) Title() string {
	action := "添加"
	if p.ID != "" {
		action = "编辑"
	}
	return action + connection.Title(p.Kind)
}

func (p ConnectionEditor) Harness() bool { return p.Kind == connection.Harness }

func (p ConnectionEditor) Placeholder() string {
	if p.Harness() {
		return "https://host:port"
	}
	return "wss://"
}

func (p ConnectionEditor) Hint() string {
	if p.Harness() {
		return RemoteAccessNote + " 在目标机器运行 agentmate-connector serve-dsh。填写 HTTPS 服务地址，或使用本机回环 HTTP 地址。"
	}
	return RemoteAccessNote + " 填写 Codex App Server 的 ws:// 或 wss:// 地址。"
}

func (p ConnectionEditor) TokenLabel() string {
	if p.Harness() {
		return "服务访问令牌"
	}
	return "访问令牌（可选）"
}

func RenderConnectionEditor(p ConnectionEditor) string {
	return renderComponent("connection-editor", p)
}

func RenderConnectionRemoval(p ConnectionEditor) string {
	return renderComponent("connection-removal", p)
}
