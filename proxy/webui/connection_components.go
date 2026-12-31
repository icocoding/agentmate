package webui

import (
	_ "embed"
	"html/template"
	"strings"
)

//go:embed connection_settings.css
var ConnectionCSS string

//go:embed connection_components.html
var connectionComponents string

const ConnectionsTitle = "连接配置"
const RemoteAccessNote = "CLI 通过服务地址连接。可填写本机或这台电脑能访问的内网机器地址，手机无需直连目标机器。"
const CodexDesktopDescription = "Agma Proxy 转发请求，这台电脑上的 Codex 负责处理消息和执行任务。"
const HarnessDesktopDescription = "项目会同步到 App，会话可在 App 和 DSH Desktop 中继续。"
const HarnessDesktopUnavailable = "未检测到 DSH Desktop 的可用安装。请确认已安装签名版本后刷新。"
const HarnessCLIDescription = "连接目标机器上的 Agma DSH CLI 服务，项目与会话保存在目标机器。"

type ConnectionStatusItem struct {
	Label, State, Class, Detail string
}

type ConnectionStatus struct {
	Direct bool
	Items  []ConnectionStatusItem
}

type DesktopService struct {
	Title, Version, Description, ManageHref, ManageLabel string
	Harness                                              bool
	Status                                               *ConnectionStatusItem
	Health                                               []ConnectionStatusItem
	Actions                                              template.HTML // Server-rendered controls only.
}

type DesktopServices struct {
	ProxyID    string
	Services   []DesktopService
	CheckedAt  string
	Checking   bool
	CanRefresh bool
}

type ACPToggle struct {
	CSRF, Revision string
	Enabled        bool
}

func RenderACPToggle(toggle ACPToggle) template.HTML {
	return template.HTML(renderComponent("acp-toggle", toggle))
}

type LANConnection struct {
	Label, Href string
}

type LANConnectionGroup struct {
	Title, AddHref, Description string
	Harness                     bool
	Entries                     []LANConnection
}

type LANConnections struct {
	Note   string
	Groups []LANConnectionGroup
}

var configuration = template.Must(template.New("connection-components").Parse(connectionComponents))

func renderComponent(name string, value any) string {
	var out strings.Builder
	_ = configuration.ExecuteTemplate(&out, name, value)
	return out.String()
}

func RenderConnectionStatus(status ConnectionStatus) string {
	return renderComponent("connection-status", status)
}

func RenderConnectionStatusItem(status ConnectionStatusItem) string {
	return renderComponent("connection-status-item", status)
}

func RenderDesktopService(service DesktopService) string {
	return renderComponent("service-card", service)
}

func RenderDesktopServices(desktop DesktopServices) string {
	return renderComponent("desktop-services", desktop)
}

func RenderLANConnections(network LANConnections) string {
	return renderComponent("lan-connections", network)
}

func ServiceMark(harness bool) string {
	if harness {
		return renderComponent("harness-mark", nil)
	}
	return renderComponent("codex-mark", nil)
}

func RenderProjectIdentity(project Workspace) string {
	return renderComponent("project-identity", project)
}

// GUI presence is independent of the protocol socket or stdio session.
func DesktopHealth(gui int, protocol string, connected, fresh bool) []ConnectionStatusItem {
	app, appClass := "桌面状态未知", "inactive"
	link, linkClass := "连接未知", "inactive"
	if fresh {
		switch gui {
		case 1:
			app, appClass = "桌面在线", "success"
		case 0:
			app = "桌面离线"
		}
		link = "未连接"
		if connected {
			link, linkClass = "已连接", "success"
		}
	}
	return []ConnectionStatusItem{{State: app, Class: appClass}, {State: protocol + " " + link, Class: linkClass}}
}
