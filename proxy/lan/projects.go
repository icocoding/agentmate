package lan

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/icocoding/agentmate/projectinfo"
	"github.com/icocoding/agentmate/proxy/codex"
	"github.com/icocoding/agentmate/proxy/webui"
)

func (a *lanAdmin) projectSettings(w http.ResponseWriter, r *http.Request, host string) {
	const codexHref = webui.ConnectionsPath + "?projects=codex"
	const dshHref = webui.ConnectionsPath + "?projects=dsh"
	isDSH := host == "dsh"
	page := &webui.ProjectPage{
		Title: "Codex Desktop", Description: webui.CodexProjectsDescription,
		Path: codexHref, BackHref: webui.ConnectionsPath, CSRF: a.csrf, PermissionAction: "project-create",
		Harness: isDSH, ShowAlias: !isDSH, Empty: "暂无本机 Codex 项目。",
		Tabs: []webui.ProjectTab{
			{Label: "Codex Desktop", Href: codexHref, Selected: !isDSH},
			{Label: "DSH Desktop", Href: dshHref, Selected: isDSH},
		},
	}
	if isDSH {
		page.Title = "DeepSeek Harness Desktop"
		page.Description = webui.HarnessDesktopDescription
		page.Path, page.PermissionAction, page.Empty = dshHref, "harness-create", "DSH Desktop 暂无项目。"
	}
	switch r.URL.Query().Get("saved") {
	case "permission":
		page.Notice = "新建会话权限已更新。"
	case "info":
		page.Notice = "别名和说明已保存。"
		if isDSH {
			page.Notice = "说明已保存。"
		}
	}
	view := webui.ConnectionSettings{Brand: a.consoleBrand(), ProjectPage: page}
	a.service.mu.Lock()
	defer a.service.mu.Unlock()
	engine := a.service.engine
	if engine == nil {
		view.Error = "暂时无法读取本机项目。"
		webui.WriteConnectionSettings(w, http.StatusServiceUnavailable, view)
		return
	}
	_ = engine.RefreshDesktopProjects(r.Context())
	projects, err := engine.ProjectCatalog(host)
	if err != nil {
		switch {
		case isDSH:
			view.Error = "暂时无法读取 DSH Desktop 项目索引。"
		case codex.Unsupported(err):
			view.Error = "当前 Codex App Server 版本未提供自动发现的项目列表。"
		default:
			view.Error = "暂时无法读取 Codex Desktop 自动发现的项目，请刷新重试。"
		}
	}

	if r.Method == http.MethodGet {
		for _, project := range projects {
			paths := project.Path
			if project.Native.ID != "" {
				paths = strings.Join(project.Native.Roots, "\n")
			}
			page.Cards = append(page.Cards, webui.ProjectCard{
				Workspace: webui.Workspace{ID: project.ID, Label: project.Label, Path: paths, Section: project.Section},
				Allowed:   engine.CanCreateProject(project), Info: engine.ProjectInfo(project), Key: engine.ProjectKey(project),
			})
		}
		webui.WriteConnectionSettings(w, http.StatusOK, view)
		return
	}

	values := r.PostForm
	var allowed *bool
	var info *projectinfo.Info
	saved := "permission"
	switch values.Get("action") {
	case page.PermissionAction:
		if !projectFormFields(values, "csrf", "id", "key", "action", "allowed") || (values.Get("allowed") != "0" && values.Get("allowed") != "1") {
			http.Error(w, "请检查权限表单。", http.StatusBadRequest)
			return
		}
		next := values.Get("allowed") == "1"
		allowed = &next
	case "project-info":
		fields := []string{"csrf", "id", "key", "action", "description"}
		if !isDSH {
			fields = append(fields, "alias")
		}
		value, valid := projectinfo.ParseInfo(values.Get("alias"), values.Get("description"))
		if !valid || !projectFormFields(values, fields...) {
			http.Error(w, "请检查项目资料。", http.StatusBadRequest)
			return
		}
		info, saved = &value, "info"
	default:
		http.Error(w, "未知项目操作。", http.StatusBadRequest)
		return
	}
	for _, project := range projects {
		if project.ID != values.Get("id") || engine.ProjectKey(project) != values.Get("key") {
			continue
		}
		if err := engine.SaveProjectPreferences(project, allowed, info); err != nil {
			http.Error(w, "未能保存项目设置。", http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, page.Path+"&saved="+saved+"#project-"+project.ID, http.StatusSeeOther)
		return
	}
	message := "项目已变化，请刷新后重试。"
	if view.Error != "" {
		message = view.Error
	}
	http.Error(w, message, http.StatusConflict)
}

func projectFormFields(values url.Values, fields ...string) bool {
	if len(values) != len(fields) {
		return false
	}
	for _, field := range fields {
		if len(values[field]) != 1 {
			return false
		}
	}
	return true
}
