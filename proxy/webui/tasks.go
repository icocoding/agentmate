package webui

import (
	_ "embed"
	"html/template"
	"net/http"
	"net/url"

	"github.com/icocoding/agentmate/proxy/session"
)

//go:embed tasks.html
var tasksHTML string

//go:embed tasks.css
var TaskCSS string

//go:embed tasks.js
var TaskScript string

const TasksPath = "/tasks"
const TaskStatusPath = "/tasks/status"
const TaskScriptPath = "/assets/tasks.js"

type TaskPage struct {
	Brand, Error, Note, GeneratedAt, Project, Thread, AttentionText, NowText string
	ShowConnections, OnSettings, OnTasks, OnChat                             bool
	Counts                                                                   session.ObservationCounts
	Waiting, Attention                                                       int
	Tasks                                                                    []TaskRow
	Groups                                                                   []TaskGroup
	Receipts                                                                 []ReceiptRow
	Selected                                                                 *TaskRow
	Events                                                                   []EventRow
}

type TaskGroup struct {
	Title string
	Tasks []TaskRow
}

type TaskRow struct {
	session.ObservedTask
	HostLabel, StatusLabel, StatusClass string
}

type ReceiptRow struct {
	session.ObservedReceipt
	StateLabel, MethodLabel, RequestShort, ProjectLabel, ThreadLabel string
	NeedsCheck                                                       bool
}

type EventRow struct {
	session.ObservedEvent
	Label string
}

var tasks = template.Must(template.Must(direct.Clone()).Funcs(template.FuncMap{
	"styles": func() template.CSS { return template.CSS(ConsoleCSS + lanCSS + TaskCSS) },
}).New("tasks").Parse(tasksHTML))

func WriteTasks(w http.ResponseWriter, status int, page TaskPage) {
	page.OnTasks = true
	writeConsole(w, status)
	_ = tasks.ExecuteTemplate(w, "tasks", page)
}

func TaskPageFrom(brand string, showConnections bool, project, thread, message string, observed session.Observation) TaskPage {
	page := TaskPage{
		Brand: brand, Error: message, Note: observed.Note, GeneratedAt: observed.GeneratedAt,
		Project: project, Thread: thread, ShowConnections: showConnections, OnTasks: true,
		Counts: observed.Counts, Waiting: observed.Counts.Approval + observed.Counts.Input,
	}
	labels := map[string]string{}
	titles := map[string]string{}
	for _, task := range observed.Tasks {
		row := taskRow(task)
		page.Tasks = append(page.Tasks, row)
		labels[task.ProjectID] = task.Project
		titles[task.ThreadID] = task.Title
		if task.Status == "error" {
			page.Attention++
		}
	}
	page.Attention += page.Waiting
	page.AttentionText = attentionText(page.Attention, observed.Counts.Active, len(page.Tasks) == 0)
	if observed.GeneratedAt == "" {
		page.AttentionText = ""
	}
	page.Groups = taskGroups(page.Tasks)
	for _, receipt := range observed.Receipts {
		page.Receipts = append(page.Receipts, receiptRow(receipt, labels, titles))
	}
	if observed.Selected != nil {
		row := taskRow(*observed.Selected)
		page.Selected = &row
		if page.Project == "" {
			page.Project, page.Thread = row.ProjectID, row.ThreadID
		}
	}
	for i := len(observed.Events) - 1; i >= 0; i-- {
		event := observed.Events[i]
		page.Events = append(page.Events, EventRow{ObservedEvent: event, Label: eventLabel(event)})
	}
	page.NowText = nowText(observed.Events)
	return page
}

func attentionText(attention, active int, empty bool) string {
	if empty {
		return "当前没有可巡检的会话。"
	}
	if attention > 0 {
		return "有会话需要处理：审批、等待输入或出错。先打开这些会话。"
	}
	if active > 0 {
		return "当前没有待处理事项。正在执行的会话已按状态排在前面。"
	}
	return "当前没有待处理事项，也没有正在执行的会话。"
}

func taskGroups(tasks []TaskRow) []TaskGroup {
	order := []struct {
		title string
		match func(string) bool
	}{
		{"需处理", func(status string) bool { return status == "approval" || status == "input" || status == "error" }},
		{"正在执行", func(status string) bool { return status == "running" || status == "desktop" }},
		{"空闲", func(status string) bool { return status == "idle" }},
		{"未加载", func(status string) bool { return status == "not_loaded" }},
		{"其他", func(status string) bool {
			return status != "approval" && status != "input" && status != "error" && status != "running" && status != "desktop" && status != "idle" && status != "not_loaded"
		}},
	}
	var groups []TaskGroup
	for _, item := range order {
		group := TaskGroup{Title: item.title}
		for _, task := range tasks {
			if item.match(task.Status) {
				group.Tasks = append(group.Tasks, task)
			}
		}
		if len(group.Tasks) > 0 {
			groups = append(groups, group)
		}
	}
	return groups
}

func nowText(events []session.ObservedEvent) string {
	tool, speech := "", ""
	for i := len(events) - 1; i >= 0; i-- {
		event := events[i]
		if tool == "" && event.Preview != "" {
			tool = event.Preview
		}
		if speech == "" && event.Text != "" && (event.Role == "assistant" || event.Role == "user" || event.Role == "") {
			speech = event.Text
		}
		if tool != "" && speech != "" {
			break
		}
	}
	switch {
	case tool != "" && speech != "":
		return tool + " · " + speech
	case tool != "":
		return tool
	default:
		return speech
	}
}

func TaskQuery(project, thread string) string {
	values := url.Values{}
	if project != "" {
		values.Set("project", project)
	}
	if thread != "" {
		values.Set("thread", thread)
	}
	if encoded := values.Encode(); encoded != "" {
		return TasksPath + "?" + encoded
	}
	return TasksPath
}

func taskRow(task session.ObservedTask) TaskRow {
	return TaskRow{ObservedTask: task, HostLabel: hostLabel(task.Host), StatusLabel: statusLabel(task.Status), StatusClass: statusClass(task.Status)}
}

func receiptRow(receipt session.ObservedReceipt, projects, threads map[string]string) ReceiptRow {
	short := receipt.RequestID
	if len(short) > 8 {
		short = short[:8]
	}
	project := projects[receipt.ProjectID]
	if project == "" {
		project = receipt.ProjectID
	}
	thread := threads[receipt.ThreadID]
	if thread == "" {
		thread = receipt.ThreadID
	}
	return ReceiptRow{
		ObservedReceipt: receipt, StateLabel: receiptLabel(receipt.State), MethodLabel: methodLabel(receipt.Method),
		RequestShort: short, ProjectLabel: project, ThreadLabel: thread,
		NeedsCheck: receipt.State == "queued" || receipt.State == "uncertain" || receipt.State == "failed",
	}
}

func hostLabel(host string) string {
	if host == "dsh" {
		return "DeepSeek Harness"
	}
	return "Codex"
}

func statusLabel(status string) string {
	switch status {
	case "running":
		return "运行中"
	case "approval":
		return "等待审批"
	case "input":
		return "等待输入"
	case "idle":
		return "空闲"
	case "desktop":
		return "桌面使用中"
	case "not_loaded":
		return "未加载"
	case "error":
		return "出错"
	default:
		return "暂不可用"
	}
}

func statusClass(status string) string {
	switch status {
	case "running", "desktop":
		return "success"
	case "approval", "input":
		return "warning"
	case "error":
		return "danger"
	default:
		return ""
	}
}

func receiptLabel(state string) string {
	switch state {
	case "queued":
		return "排队中"
	case "submitted":
		return "已提交"
	case "uncertain":
		return "待核实"
	case "steered":
		return "已引导"
	case "withdrawn":
		return "已撤回"
	case "completed":
		return "已完成"
	case "failed":
		return "失败"
	case "interrupted":
		return "已中断"
	case "has_reply":
		return "已有回复"
	default:
		if state == "" {
			return "回执"
		}
		return state
	}
}

func methodLabel(method string) string {
	switch method {
	case "messages.send":
		return "发送消息"
	case "threads.create":
		return "新建会话"
	case "messages.steer":
		return "引导轮次"
	default:
		return method
	}
}

func eventLabel(event session.ObservedEvent) string {
	switch event.Kind {
	case "command", "read":
		if event.Status == "inProgress" {
			return "正在执行命令"
		}
		return "命令"
	case "web_search":
		return "网页搜索"
	case "file_change":
		return "文件变更"
	case "image_view":
		return "查看图片"
	}
	if event.Kind != "" {
		return "工具进度"
	}
	switch event.Role {
	case "user":
		return "用户"
	case "assistant":
		return "助手"
	case "status":
		return "状态"
	default:
		if event.Role != "" {
			return event.Role
		}
		return "进度"
	}
}
