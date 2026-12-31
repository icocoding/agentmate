package lan

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/icocoding/agentmate/proxy/localstate"
	"github.com/icocoding/agentmate/proxy/session"
	"github.com/icocoding/agentmate/proxy/webui"
)

func (a *lanAdmin) connections(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "方法不受支持。", http.StatusMethodNotAllowed)
		return
	}
	editor := r.URL.Query().Get("projects")
	if editor != "" && editor != "codex" && editor != "dsh" {
		http.NotFound(w, r)
		return
	}

	if r.Method == http.MethodPost {
		if r.Header.Get("Origin") != "http://"+a.host {
			http.Error(w, "请从本机控制台提交。", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 32768)
		if r.ParseForm() != nil || subtle.ConstantTimeCompare([]byte(r.PostForm.Get("csrf")), []byte(a.csrf)) != 1 {
			http.Error(w, "请刷新连接配置后重试。", http.StatusForbidden)
			return
		}
	}

	if editor != "" {
		a.projectSettings(w, r, editor)
		return
	}

	a.configMu.Lock()
	defer a.configMu.Unlock()
	if r.URL.Query().Has("new") || r.URL.Query().Has("edit") || r.URL.Query().Has("remove") ||
		(r.Method == http.MethodPost && (r.PostForm.Get("action") == "save" || r.PostForm.Get("action") == "remove")) {
		a.cliConnections(w, r)
		return
	}

	raw, err := localstate.Read(a.configPath, session.ConfigMaxBytes)
	config, decodeErr := session.DecodeConfig(raw)
	if err != nil || decodeErr != nil {
		webui.WriteConnectionSettings(w, http.StatusServiceUnavailable, webui.ConnectionSettings{
			Brand: a.consoleBrand(), Unavailable: true, Error: "无法读取连接配置。请检查启动时指定的配置文件。",
		})
		return
	}
	revision := lanDigest(raw)
	page := webui.ConnectionSettings{
		Brand: a.consoleBrand(), CSRF: a.csrf, Revision: revision, Pending: revision != a.revision,
		ACPEnabled: !config.DSH.Disabled,
	}
	desktop := r.URL.Query().Get("desktop")
	if r.Method == http.MethodGet && (desktop == "status" || desktop == "refresh") {
		a.desktopServices(&page, desktop == "refresh")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(webui.RenderDesktopServices(page.Desktop)))
		return
	}
	a.connectionOverview(&page)

	if r.Method == http.MethodGet {
		webui.WriteConnectionSettings(w, http.StatusOK, page)
		return
	}
	if revision != r.PostForm.Get("revision") {
		page.Error = "连接配置已被更新。请核对页面上的最新值后重新提交。"
		webui.WriteConnectionSettings(w, http.StatusConflict, page)
		return
	}
	next, err := editConnectionConfig(raw, r.PostForm)
	if err != nil {
		page.Error = err.Error()
		webui.WriteConnectionSettings(w, http.StatusBadRequest, page)
		return
	}
	current, err := localstate.Read(a.configPath, session.ConfigMaxBytes)
	if err != nil || lanDigest(current) != revision {
		http.Error(w, "连接配置已更改，请刷新后重试。", http.StatusConflict)
		return
	}
	if err := localstate.SaveFile(a.configPath, next); err != nil {
		page.Error = "无法保存连接配置。请检查配置文件所在目录的写入权限。"
		webui.WriteConnectionSettings(w, http.StatusInternalServerError, page)
		return
	}
	enabled := r.PostForm.Get("enabled") == "1"
	a.service.mu.Lock()
	if a.service.engine != nil {
		a.service.engine.SetDSHEnabled(enabled)
	}
	a.service.mu.Unlock()
	a.active.DSH.Disabled = !enabled
	if revision == a.revision {
		if saved, err := localstate.Read(a.configPath, session.ConfigMaxBytes); err == nil {
			a.revision = lanDigest(saved)
		}
	}

	http.Redirect(w, r, webui.ConnectionsPath, http.StatusSeeOther)
}

func (a *lanAdmin) connectionOverview(page *webui.ConnectionSettings) {
	page.Status = webui.ConnectionStatus{Direct: true, Items: []webui.ConnectionStatusItem{
		{Label: "本机 Proxy", State: "运行中", Class: "success", Detail: a.service.hostDisplay()},
		{Label: "App 直连", State: "已就绪", Class: "success", Detail: a.endpoint},
	}}
	a.desktopServices(page, false)
	profiles, _, err := a.readCLIProfiles()
	page.Network = cliOverview(profiles)
	if err != nil {
		page.Error = "无法读取内网连接配置。"
	}
}

func (a *lanAdmin) desktopServices(page *webui.ConnectionSettings, force bool) {
	result, checking := a.desktop.get(a.active.DSH.App, force)
	codexService := webui.DesktopService{Title: "Codex Desktop", Description: webui.CodexDesktopDescription,
		ManageHref: webui.ConnectionsPath + "?projects=codex"}
	dshService := webui.DesktopService{Title: "DeepSeek Harness Desktop", Harness: true, Description: webui.HarnessDesktopDescription,
		ManageHref: webui.ConnectionsPath + "?projects=dsh"}
	a.service.mu.Lock()
	codexLinked, dshLinked := false, false
	if a.service.engine != nil {
		codexLinked, dshLinked = a.service.engine.DesktopLinks()
	}
	a.service.mu.Unlock()
	codexService.Health = webui.DesktopHealth(result.codexGUI, "App Server", codexLinked, true)
	dshService.Health = webui.DesktopHealth(result.dshGUI, "ACP", dshLinked, true)
	if result.checkedAt.IsZero() {
		dshService.Status = &webui.ConnectionStatusItem{State: "正在检测"}
	} else if result.available {
		dshService.Version = result.version
		dshService.Status = &webui.ConnectionStatusItem{State: "ACP 接入已启用", Class: "success"}
		if a.active.DSH.Disabled {
			dshService.Status = &webui.ConnectionStatusItem{State: "ACP 接入已停用"}
		}
		dshService.Actions = webui.RenderACPToggle(webui.ACPToggle{
			CSRF: page.CSRF, Revision: page.Revision, Enabled: page.ACPEnabled,
		})
	} else if result.timedOut {
		dshService.Status = &webui.ConnectionStatusItem{State: "桌面检测超时", Class: "warning"}
	} else {
		dshService.Status = &webui.ConnectionStatusItem{State: "未检测到桌面应用"}
		dshService.Description = webui.HarnessDesktopUnavailable
	}
	page.Desktop = webui.DesktopServices{
		Services: []webui.DesktopService{codexService, dshService}, Checking: checking, CanRefresh: true,
	}
	if !result.checkedAt.IsZero() {
		page.Desktop.CheckedAt = result.checkedAt.Format("15:04:05")
	}
}

func editConnectionConfig(raw []byte, form url.Values) (map[string]json.RawMessage, error) {
	var config map[string]json.RawMessage
	if err := json.Unmarshal(raw, &config); err != nil || config == nil {
		return nil, errors.New("无法读取连接配置。")
	}
	switch form.Get("action") {
	case "set-dsh-acp":
		enabled := form.Get("enabled")
		if enabled != "0" && enabled != "1" {
			return nil, errors.New("请选择有效的 ACP 状态。")
		}
		if err := updateHostConfig(config, "dsh_desktop", map[string]any{"disabled": enabled == "0"}); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("未知配置操作。")
	}
	data, err := json.Marshal(config)
	if err != nil || len(data)+1 > session.ConfigMaxBytes {
		return nil, errors.New("无法保存当前大小的连接配置。")
	}
	if _, err = session.DecodeConfig(data); err != nil {
		return nil, errors.New("无法读取 Proxy 启动配置。")
	}
	return config, nil
}

func updateHostConfig(config map[string]json.RawMessage, section string, values map[string]any) error {
	fields := make(map[string]json.RawMessage)
	if len(config[section]) != 0 {
		if err := json.Unmarshal(config[section], &fields); err != nil {
			return errors.New("无法读取已有的本机服务配置。")
		}
		if fields == nil {
			fields = make(map[string]json.RawMessage)
		}
	}
	for key, value := range values {
		data, _ := json.Marshal(value)
		fields[key] = data
	}
	raw, _ := json.Marshal(fields)
	config[section] = raw
	return nil
}
