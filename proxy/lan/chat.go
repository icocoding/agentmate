package lan

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/icocoding/agentmate/proxy/session"
	"github.com/icocoding/agentmate/proxy/webui"
)

func (a *lanAdmin) chat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	observed := a.observeTasks(r.Context(), "", "")
	project, thread := r.URL.Query().Get("project"), r.URL.Query().Get("thread")
	var messages []map[string]any
	if project != "" && thread != "" {
		messages = a.chatMessagesData(r.Context(), project, thread)
	}
	settings := a.chatSettings(r.Context(), project, thread, r.URL.Query().Get("refresh") == "1")
	page := webui.ChatPageFrom(a.consoleBrand(), a.configPath != "", observed, project, thread, r.URL.Query().Get("notice"), r.URL.Query().Get("sent") == "1", messages, settings)
	webui.WriteChat(w, http.StatusOK, page)
}

func chatID(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case []any:
		parts := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				parts = append(parts, s)
			}
		}
		return "[" + strings.Join(parts, ",") + "]"
	case []string:
		return "[" + strings.Join(v, ",") + "]"
	}
	return ""
}

func chatSelected(current, id string) bool {
	if current == id || current == "" || id == "" {
		return current == id
	}
	return strings.Contains(id, `,"`+current+`"`) || strings.HasSuffix(id, `"`+current+`"`)
}

func chatOptionRows(value any, current string) []webui.ChatOption {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var rows []map[string]any
	if json.Unmarshal(raw, &rows) != nil {
		return nil
	}
	result := make([]webui.ChatOption, 0, len(rows))
	for _, item := range rows {
		id := chatID(item["id"])
		if id == "" {
			continue
		}
		name, _ := item["name"].(string)
		if name == "" {
			name = id
		}
		result = append(result, webui.ChatOption{ID: id, Name: name, Selected: chatSelected(current, id)})
	}
	return result
}

func chatPermissionOptions(value map[string]any, current string) []webui.ChatOption {
	labels := map[string]string{
		"request": "请求批准", "auto": "替我批准",
		"full": "完全访问（需确认）", "custom": "沿用项目配置（需确认）",
	}
	if available, ok := value["available"].(map[string]bool); ok {
		order := []string{"request", "auto", "custom", "full"}
		var result []webui.ChatOption
		for _, key := range order {
			if !available[key] {
				continue
			}
			name := labels[key]
			if name == "" {
				name = key
			}
			result = append(result, webui.ChatOption{ID: key, Name: name, Selected: key == current})
		}
		return result
	}
	return chatOptionRows(value["options"], current)
}

func chatNeedsConfirm(mode string) bool {
	switch mode {
	case "full", "custom", "full-access", "danger-full-access", "unrestricted":
		return true
	}
	return false
}

func (a *lanAdmin) invalidateChatSettings(project, thread string) {
	a.chatSettingsMu.Lock()
	defer a.chatSettingsMu.Unlock()
	delete(a.chatSettingsCache, project+"::"+thread)
}

func (a *lanAdmin) chatSettings(ctx context.Context, project, thread string, refresh bool) webui.ChatSettings {
	key := project + "::" + thread
	if !refresh {
		a.chatSettingsMu.Lock()
		entry, ok := a.chatSettingsCache[key]
		a.chatSettingsMu.Unlock()
		if ok && time.Now().Before(entry.expiresAt) {
			return entry.value
		}
	}
	settings := a.loadChatSettings(ctx, project, thread)
	a.chatSettingsMu.Lock()
	a.chatSettingsCache[key] = chatSettingsEntry{value: settings, expiresAt: time.Now().Add(60 * time.Second)}
	a.chatSettingsMu.Unlock()
	return settings
}

func (a *lanAdmin) loadChatSettings(ctx context.Context, project, thread string) webui.ChatSettings {
	var settings webui.ChatSettings
	if project == "" || thread == "" {
		return settings
	}
	base := map[string]any{"project_id": project, "thread_id": thread}
	models := a.chatCall(ctx, "models.list", base)
	if models.OK {
		if v, ok := models.Value.(map[string]any); ok {
			current := chatID(v["current"])
			settings.Models = chatOptionRows(v["models"], current)
			selectedModel := current
			for _, opt := range settings.Models {
				if opt.Selected {
					selectedModel = opt.ID
					break
				}
			}
			for _, candidate := range []string{current, selectedModel} {
				if candidate == "" || (candidate == selectedModel && current != "") && len(settings.Reasonings) > 0 {
					continue
				}
				effort := a.chatCall(ctx, "reasoning.list", map[string]any{"project_id": project, "thread_id": thread, "model": candidate})
				if !effort.OK {
					continue
				}
				ev, ok := effort.Value.(map[string]any)
				if !ok {
					continue
				}
				ec := chatID(ev["current"])
				settings.Reasonings = chatOptionRows(ev["options"], ec)
				if len(settings.Reasonings) > 0 {
					break
				}
			}
		}
	}
	perms := a.chatCall(ctx, "permissions.list", base)
	if perms.OK {
		if v, ok := perms.Value.(map[string]any); ok {
			current := chatID(v["current"])
			settings.Permissions = chatPermissionOptions(v, current)
			selected := false
			for _, opt := range settings.Permissions {
				if opt.Selected {
					selected = true
					break
				}
			}
			if !selected && current != "" && len(settings.Permissions) > 0 {
				settings.Permissions = append([]webui.ChatOption{{ID: "", Name: "沿用当前（" + current + "）", Selected: true}}, settings.Permissions...)
			}
			settings.ConfirmPermission = chatNeedsConfirm(current)
		}
	}
	return settings
}

func chatSendParams(project, thread, prompt, model, effort, permission string, confirmed bool) map[string]any {
	p := map[string]any{"project_id": project, "thread_id": thread, "text": prompt}
	if model != "" {
		p["model"] = model
	}
	if effort != "" {
		p["reasoning_effort"] = effort
	}
	if permission != "" {
		p["permission_mode"] = permission
	}
	if confirmed {
		p["permission_confirmed"] = true
	}
	return p
}

func (a *lanAdmin) chatSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if r.Header.Get("Origin") != "http://"+a.host {
		http.Error(w, "需要从本机对话页面提交。", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "请求格式无效", http.StatusBadRequest)
		return
	}
	project := strings.TrimSpace(r.PostForm.Get("project"))
	thread := strings.TrimSpace(r.PostForm.Get("thread"))
	prompt := strings.TrimSpace(r.PostForm.Get("prompt"))
	if project == "" || thread == "" || prompt == "" {
		http.Error(w, "请选择会话并输入消息", http.StatusBadRequest)
		return
	}
	a.invalidateChatSettings(project, thread)
	confirmed := r.PostForm.Get("permission_confirmed") == "1"
	result := a.chatCall(r.Context(), "messages.send", chatSendParams(project, thread, prompt,
		r.PostForm.Get("model"), r.PostForm.Get("reasoning_effort"), r.PostForm.Get("permission_mode"), confirmed))
	target := webui.ChatPath + "?project=" + url.QueryEscape(project) + "&thread=" + url.QueryEscape(thread)
	if result.OK {
		target += "&sent=1"
	} else {
		message := "提交失败"
		if result.Error != nil && result.Error.Message != "" {
			message = result.Error.Message
		}
		target += "&notice=" + url.QueryEscape(message)
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (a *lanAdmin) chatAssets(w http.ResponseWriter, r *http.Request, marked bool) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	if marked {
		_, _ = w.Write(webui.ChatMarkedJS)
		return
	}
	_, _ = w.Write([]byte(webui.ChatJS))
}

func chatGrants(engine *session.Engine) map[string]session.Grant {
	grants := map[string]session.Grant{}
	for _, project := range engine.Projects() {
		grants[project.ID] = session.Grant{Read: true, Send: true, Create: true}
	}
	return grants
}

func (a *lanAdmin) chatCall(ctx context.Context, method string, p map[string]any) session.Result {
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	request, err := json.Marshal(map[string]any{
		"request_id": hex.EncodeToString(id),
		"method":     method,
		"params":     p,
	})
	if err != nil {
		return session.Reject("BAD_REQUEST", "请求格式无效")
	}
	a.service.mu.Lock()
	defer a.service.mu.Unlock()
	engine := a.service.engine
	if engine == nil {
		return session.Reject("HARNESS_UNAVAILABLE", "本机 Proxy 尚未就绪")
	}
	if err := a.service.refreshProjects(ctx); err != nil {
		return session.Reject("HOST_ERROR", "本机连接配置暂不可用")
	}
	grants := chatGrants(engine)
	return engine.DispatchPaired(ctx, "web-chat", &grants, true, true, request)
}

func (a *lanAdmin) chatStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	project, thread := r.URL.Query().Get("project"), r.URL.Query().Get("thread")
	observed := a.observeTasks(r.Context(), project, thread)
	selected := observed.Selected
	if project != "" && thread != "" {
		for i := range observed.Tasks {
			t := &observed.Tasks[i]
			if t.ProjectID == project && t.ThreadID == thread {
				selected = t
				break
			}
		}
	}
	var messages []map[string]any
	if selected != nil {
		messages = a.chatMessagesData(r.Context(), selected.ProjectID, selected.ThreadID)
	}
	settings := a.chatSettings(r.Context(), selectedProjectID(selected), selectedThreadID(selected), r.URL.Query().Get("refresh") == "1")
	chatMessages := make([]webui.ChatMessage, 0, len(messages))
	for _, m := range messages {
		role, _ := m["role"].(string)
		text, _ := m["text"].(string)
		id, _ := m["id"].(string)
		if text != "" {
			chatMessages = append(chatMessages, webui.ChatMessage{ID: id, Role: role, Text: text})
		}
	}
	writeJSON(w, http.StatusOK, webui.ChatStatus{
		GeneratedAt: observed.GeneratedAt,
		Tasks:       observed.Tasks,
		Counts:      observed.Counts,
		Selected:    selected,
		Messages:    chatMessages,
		Settings:    settings,
		Notice:      r.URL.Query().Get("notice"),
	})
}

func selectedProjectID(t *session.ObservedTask) string {
	if t == nil {
		return ""
	}
	return t.ProjectID
}
func selectedThreadID(t *session.ObservedTask) string {
	if t == nil {
		return ""
	}
	return t.ThreadID
}

func (a *lanAdmin) chatMessagesData(ctx context.Context, project, thread string) []map[string]any {
	if project == "" || thread == "" {
		return nil
	}
	result := a.chatCall(ctx, "threads.read", map[string]any{
		"project_id": project, "thread_id": thread, "limit": 12,
	})
	if !result.OK {
		return nil
	}
	payload, _ := result.Value.(map[string]any)
	rows, _ := payload["items"].([]map[string]any)
	messages := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		role, _ := row["role"].(string)
		text, _ := row["text"].(string)
		if text == "" {
			continue
		}
		if role != "user" {
			role = "assistant"
		}
		id, _ := row["id"].(string)
		messages = append(messages, map[string]any{
			"id": id, "role": role, "status": "complete", "text": text,
		})
	}
	return messages
}

func (a *lanAdmin) chatMessages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	project := r.URL.Query().Get("project")
	thread := r.URL.Query().Get("thread")
	messages := a.chatMessagesData(r.Context(), project, thread)
	if messages == nil {
		messages = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": messages})
}

func (a *lanAdmin) chatStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Prompt     string `json:"prompt"`
		ProjectID  string `json:"project_id"`
		ThreadID   string `json:"thread_id"`
		Model      string `json:"model"`
		Reasoning  string `json:"reasoning_effort"`
		Permission string `json:"permission_mode"`
		Confirmed  bool   `json:"permission_confirmed"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		http.Error(w, "请求格式无效", http.StatusBadRequest)
		return
	}
	project := strings.TrimSpace(body.ProjectID)
	if project == "" {
		project = r.Header.Get("X-Agma-Project")
	}
	thread := strings.TrimSpace(body.ThreadID)
	if thread == "" {
		thread = r.Header.Get("X-Agma-Thread")
	}
	prompt := strings.TrimSpace(body.Prompt)
	if project == "" || thread == "" || prompt == "" {
		http.Error(w, "请选择会话并输入消息", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher, _ := w.(http.Flusher)
	emit := func(kind, text string) {
		payload, _ := json.Marshal(map[string]string{"type": kind, "data": text})
		_, _ = fmt.Fprintf(w, "data: %s\n\n", payload)
		if flusher != nil {
			flusher.Flush()
		}
	}
	a.invalidateChatSettings(project, thread)
	confirmed := r.PostForm.Get("permission_confirmed") == "1"
	result := a.chatCall(r.Context(), "messages.send", chatSendParams(project, thread, prompt,
		r.PostForm.Get("model"), r.PostForm.Get("reasoning_effort"), r.PostForm.Get("permission_mode"), confirmed))
	if !result.OK {
		message := "提交失败"
		if result.Error != nil && result.Error.Message != "" {
			message = result.Error.Message
		}
		emit("text", message)
		return
	}
	var reader *session.Engine
	defer func() {
		if reader != nil {
			reader.Close()
		}
	}()
	deadline := time.Now().Add(60 * time.Second)
	emitted := 0
	emittedAny := false
	for time.Now().Before(deadline) && r.Context().Err() == nil {
		time.Sleep(600 * time.Millisecond)
		obs := a.service.observeTasks(r.Context(), &reader, project, thread)
		if reader == nil {
			break
		}
		emitted = min(emitted, len(obs.Events))
		for _, event := range obs.Events[emitted:] {
			emitted++
			if event.Role == "assistant" && event.Text != "" {
				emit("text", event.Text)
				emittedAny = true
			}
		}
		active := obs.Selected != nil && (obs.Selected.Status == "running" || obs.Selected.Status == "approval" || obs.Selected.Status == "input")
		if !active {
			break
		}
	}
	if !emittedAny {
		emit("status", "已提交给本机 Agent；可在「任务观察」查看后续进度。")
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
