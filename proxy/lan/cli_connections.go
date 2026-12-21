package lan

import (
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/icocoding/agentmate/proxy/connection"
	"github.com/icocoding/agentmate/proxy/webui"
)

func (a *lanAdmin) readCLIProfiles() (map[string]connection.Profile, string, error) {
	profiles, raw, err := connection.ReadProfiles(a.service.state)
	return profiles, lanDigest(raw), err
}

func cliHref(action, value string) string {
	return webui.ConnectionsPath + "?" + url.Values{action: {value}}.Encode()
}

func cliOverview(profiles map[string]connection.Profile) webui.LANConnections {
	page := webui.LANConnections{Note: webui.RemoteAccessNote}
	entries := make([]connection.Profile, 0, len(profiles))
	for _, row := range profiles {
		entries = append(entries, row)
	}
	slices.SortFunc(entries, func(a, b connection.Profile) int {
		if byLabel := strings.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label)); byLabel != 0 {
			return byLabel
		}
		return strings.Compare(a.ID, b.ID)
	})
	for _, kind := range connection.Kinds() {
		group := webui.LANConnectionGroup{
			Title: connection.Title(kind), Harness: kind == connection.Harness, AddHref: cliHref("new", kind),
		}
		if group.Harness {
			group.Description = webui.HarnessCLIDescription
		} else {
			group.Description = "连接另一台机器上的 Codex CLI App Server。"
		}
		for _, row := range entries {
			if row.Kind == kind {
				group.Entries = append(group.Entries, webui.LANConnection{Label: row.Label, Href: cliHref("edit", row.ID)})
			}
		}
		page.Groups = append(page.Groups, group)
	}
	return page
}

func (a *lanAdmin) cliConnections(w http.ResponseWriter, r *http.Request) {
	profiles, revision, err := a.readCLIProfiles()
	if err != nil || a.service.state == nil {
		http.Error(w, "无法读取内网连接配置。", http.StatusServiceUnavailable)
		return
	}
	render := func(code int, profile connection.Profile, removal bool, message string) {
		editor := &webui.ConnectionEditor{
			ID: profile.ID, Kind: profile.Kind, Label: profile.Label, Endpoint: profile.Endpoint,
			CSRF: a.csrf, Revision: revision, HasToken: profile.Token != "", Action: webui.ConnectionsPath,
		}
		if profile.ID != "" {
			editor.RemoveHref = cliHref("remove", profile.ID)
		}
		webui.WriteConnectionSettings(w, code, webui.ConnectionSettings{
			Brand: a.consoleBrand(), LANEditor: editor, RemoveLANConnection: removal, Error: message,
		})
	}

	if r.Method == http.MethodGet {
		query := r.URL.Query()
		if kind := query.Get("new"); connection.Title(kind) != "" {
			render(200, connection.Profile{Kind: kind}, false, "")
			return
		}
		id, removal := query.Get("edit"), false
		if query.Has("remove") {
			id, removal = query.Get("remove"), true
		}
		if profile, found := profiles[id]; found {
			render(200, profile, removal, "")
			return
		}
		http.NotFound(w, r)
		return
	}

	values := r.PostForm
	if values.Get("revision") != revision {
		http.Error(w, "连接配置已更新，请刷新后重试。", http.StatusConflict)
		return
	}
	id := values.Get("id")
	prior, found := profiles[id]
	if id != "" && !found {
		http.NotFound(w, r)
		return
	}
	if values.Get("action") == "remove" {
		if !found || !projectFormFields(values, "csrf", "revision", "id", "action") {
			http.Error(w, "表单有误。", http.StatusBadRequest)
			return
		}
		delete(profiles, id)
	} else {
		names := []string{"csrf", "revision", "id", "action", "kind", "label", "endpoint", "token"}
		clear := values.Get("clear_token") == "1"
		if values.Has("clear_token") {
			names = append(names, "clear_token")
		}
		profile := connection.Profile{ID: id, Kind: values.Get("kind"), Label: strings.TrimSpace(values.Get("label")),
			Endpoint: strings.TrimSpace(values.Get("endpoint")), Token: prior.Token}
		if !projectFormFields(values, names...) || (found && profile.Kind != prior.Kind) ||
			(values.Has("clear_token") && (!clear || profile.Kind != connection.Codex)) {
			render(400, profile, false, "表单有误。")
			return
		}
		if err := profile.ValidateAddress(); err != nil {
			render(400, profile, false, err.Error())
			return
		}
		token := strings.TrimSpace(values.Get("token"))
		if token == "" && !clear && prior.Token != "" && profile.Endpoint != prior.Endpoint {
			render(400, profile, false, "更改地址时，请重新填写或清除原访问令牌。")
			return
		}
		if err := connection.ValidateToken(token, profile.Kind, clear, prior.Token != ""); err != nil {
			render(400, profile, false, err.Error())
			return
		}
		if clear || token != "" {
			profile.Token = token
		}
		if !found {
			if len(profiles) >= 64 {
				render(400, profile, false, "已达到连接数量上限。")
				return
			}
			newID, err := lanToken()
			if err != nil {
				http.Error(w, "未能创建连接。", http.StatusInternalServerError)
				return
			}
			profile.ID = newID
		}
		profiles[profile.ID] = profile
	}
	if err := a.service.state.Save(connection.ProfilesFile, profiles); err != nil {
		http.Error(w, "未能保存内网连接。", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, webui.ConnectionsPath, http.StatusSeeOther)
}
