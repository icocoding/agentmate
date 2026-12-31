package webui

import (
	_ "embed"
	"html/template"
	"net/http"
	"net/url"

	"github.com/icocoding/agentmate/proxy/session"
)

//go:embed chat.html
var chatHTML string

//go:embed chat.css
var chatCSS string

//go:embed chat.js
var ChatJS string

//go:embed chat-marked.js
var ChatMarkedJS []byte

const ChatPath = "/chat"
const ChatStatusPath = "/chat/status"
const ChatMessagesPath = "/chat/messages"
const ChatStreamPath = "/chat/stream"
const ChatSendPath = "/chat/send"
const ChatScriptPath = "/assets/chat.js"
const ChatMarkedScriptPath = "/assets/chat-marked.js"

type ChatMessage struct {
	ID   string `json:"id"`
	Role string `json:"role"`
	Text string `json:"text"`
}

type ChatOption struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Selected bool   `json:"selected"`
}

type ChatSettings struct {
	Models            []ChatOption `json:"models"`
	Reasonings        []ChatOption `json:"reasonings"`
	Permissions       []ChatOption `json:"permissions"`
	ConfirmPermission bool         `json:"confirm_permission"`
}

type ChatStatus struct {
	GeneratedAt string                    `json:"generated_at"`
	Tasks       []session.ObservedTask    `json:"tasks"`
	Counts      session.ObservationCounts `json:"counts"`
	Selected    *session.ObservedTask     `json:"selected,omitempty"`
	Messages    []ChatMessage             `json:"messages"`
	Settings    ChatSettings              `json:"settings"`
	Notice      string                    `json:"notice,omitempty"`
}

type ChatPage struct {
	Brand, Label, Error, Notice string
	ShowConnections             bool
	OnSettings, OnTasks, OnChat bool
	Sent, Active                bool
	StatusLabel, StatusClass    string
	Settings                    ChatSettings
	Count                       int
	Rows                        []TaskRow
	Selected                    *TaskRow
	Messages                    []ChatMessage
}

var chatTemplate = template.Must(template.Must(direct.Clone()).Funcs(template.FuncMap{
	"styles": func() template.CSS { return template.CSS(ConsoleCSS + lanCSS + chatCSS) },
	"chatScript": func() string { return ChatScriptPath },
	"chatMarkedScript": func() string { return ChatMarkedScriptPath },
	"chatHref": func(project, thread string) string {
		return ChatPath + "?project=" + url.QueryEscape(project) + "&thread=" + url.QueryEscape(thread)
	},
}).Parse(chatHTML))

func ChatPageFrom(brand string, showConnections bool, observed session.Observation, project, thread, notice string, sent bool, raw []map[string]any, settings ChatSettings) ChatPage {
	page := ChatPage{
		Brand: brand, ShowConnections: showConnections, OnChat: true,
		Notice: notice, Sent: sent, Count: len(observed.Tasks), Settings: settings,
	}
	for _, task := range observed.Tasks {
		page.Rows = append(page.Rows, taskRow(task))
	}
	for i := range page.Rows {
		if page.Rows[i].ProjectID == project && page.Rows[i].ThreadID == thread {
			page.Selected = &page.Rows[i]
			page.StatusLabel = page.Rows[i].StatusLabel
			page.StatusClass = page.Rows[i].StatusClass
			page.Active = page.Rows[i].Status == "running" || page.Rows[i].Status == "approval" || page.Rows[i].Status == "input"
			break
		}
	}
	for _, row := range raw {
		role, _ := row["role"].(string)
		text, _ := row["text"].(string)
		id, _ := row["id"].(string)
		if text == "" {
			continue
		}
		page.Messages = append(page.Messages, ChatMessage{ID: id, Role: role, Text: text})
	}
	return page
}

func WriteChat(w http.ResponseWriter, status int, page ChatPage) {
	page.ShowConnections, page.OnChat = true, true
	writeConsole(w, status)
	_ = chatTemplate.Execute(w, page)
}
