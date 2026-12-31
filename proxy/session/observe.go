package session

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"
)

const observeDevice = "local-console"

// Observation is a local-console snapshot of Agent sessions and recent Proxy receipts.
type Observation struct {
	GeneratedAt string            `json:"generated_at"`
	Incomplete  bool              `json:"incomplete,omitempty"`
	Note        string            `json:"note,omitempty"`
	Counts      ObservationCounts `json:"counts"`
	Tasks       []ObservedTask    `json:"tasks"`
	Receipts    []ObservedReceipt `json:"receipts"`
	Selected    *ObservedTask     `json:"selected,omitempty"`
	Events      []ObservedEvent   `json:"events,omitempty"`
}

type ObservationCounts struct {
	Total    int `json:"total"`
	Active   int `json:"active"`
	Approval int `json:"approval"`
	Input    int `json:"input"`
	Idle     int `json:"idle"`
}

type ObservedTask struct {
	ProjectID string `json:"project_id"`
	Project   string `json:"project"`
	Host      string `json:"host"`
	ThreadID  string `json:"thread_id"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	UpdatedAt string `json:"updated_at,omitempty"`
	Model     string `json:"model,omitempty"`
	Effort    string `json:"reasoning_effort,omitempty"`
	Now       string `json:"now,omitempty"`
}

type ObservedReceipt struct {
	RequestID string `json:"request_id"`
	ProjectID string `json:"project_id,omitempty"`
	ThreadID  string `json:"thread_id,omitempty"`
	Method    string `json:"method,omitempty"`
	State     string `json:"state"`
}

type ObservedEvent struct {
	Role    string `json:"role"`
	Text    string `json:"text,omitempty"`
	Kind    string `json:"kind,omitempty"`
	Status  string `json:"status,omitempty"`
	Preview string `json:"preview,omitempty"`
}

// Observe reads current project sessions for the local console. It does not send or stop work.
func (e *Engine) Observe(ctx context.Context, projectID, threadID string) Observation {
	return e.observeSnapshot(ctx, projectID, threadID)
}

// ObservationEngine copies the mutable inputs under the caller's service lock.
// The reader owns its connections and caches, so discovery and RPCs can run
// independently of dispatch. Only use this engine for observation.
func (e *Engine) ObservationEngine(reader *Engine) *Engine {
	if reader == nil {
		life, cancel := context.WithCancel(context.Background())
		reader = &Engine{
			observing: true, dshLife: life, cancelDSH: cancel, state: e.state,
			host: *e.host.DisconnectedCopy(), cursorKey: e.cursorKey,
			dsh: e.dsh, configured: slices.Clone(e.configured),
			projects: slices.Clone(e.projects),
		}
	}
	reader.threads = maps.Clone(e.threads)
	reader.created = maps.Clone(e.created)
	reader.records = maps.Clone(e.records)
	reader.projectPreferences = maps.Clone(e.projectPreferences)
	reader.dshACP.Store(e.dshACP.Load())
	if reader.dshEnabled != e.dshEnabled {
		reader.dshEnabled = e.dshEnabled
		reader.projectCheck = time.Time{}
	}
	return reader
}

func (e *Engine) observeGrants() map[string]Grant {
	grants := map[string]Grant{}
	for _, project := range e.Projects() {
		grants[project.ID] = Grant{Read: true, Send: true, Create: true}
	}
	grants[unassigned] = Grant{Read: true}
	return grants
}

func (e *Engine) observeProjects(ctx context.Context, grants *map[string]Grant) []Project {
	listed := e.observeCall(ctx, grants, "projects.list", params{Limit: 80})
	labels := map[string]string{}
	hosts := map[string]string{}
	if listed.OK {
		for _, row := range observeRows(observePayload(listed.Value), "projects") {
			id, _ := row["id"].(string)
			if id == "" {
				continue
			}
			labels[id], _ = row["label"].(string)
			hosts[id], _ = row["host"].(string)
		}
	}
	projects := e.Projects()
	out := make([]Project, 0, len(projects)+1)
	for _, project := range projects {
		if label := labels[project.ID]; label != "" {
			project.Label = label
		}
		if host := hosts[project.ID]; host != "" {
			project.Host = host
		}
		out = append(out, project)
	}
	return out
}

func (e *Engine) observeDetail(ctx context.Context, grants *map[string]Grant, tasks []ObservedTask, projectID, threadID string) (*ObservedTask, []ObservedEvent) {
	var selected *ObservedTask
	for i := range tasks {
		if tasks[i].ProjectID == projectID && tasks[i].ThreadID == threadID {
			selected = &tasks[i]
			break
		}
	}
	page := e.observeCall(ctx, grants, "threads.read_progress", params{Project: projectID, Thread: threadID, Limit: 20})
	if !page.OK {
		if selected == nil {
			selected = &ObservedTask{ProjectID: projectID, ThreadID: threadID, Title: "会话", Status: "unavailable"}
		}
		return selected, []ObservedEvent{{Role: "status", Text: "暂时无法读取这个会话的进度。"}}
	}
	value := observePayload(page.Value)
	if thread, ok := value["thread"].(map[string]any); ok {
		task := observeTask(Project{ID: projectID, Label: selectedProject(selected), Host: selectedHost(selected)}, thread)
		if selected != nil {
			task.Project = selected.Project
			if task.Host == "" {
				task.Host = selected.Host
			}
		}
		selected = &task
	}
	events := []ObservedEvent{}
	for _, row := range observeRows(value, "items") {
		if event := observeEvent(row); event.Role != "" || event.Text != "" || event.Preview != "" {
			events = append(events, event)
		}
	}
	if len(events) > 16 {
		events = events[len(events)-16:]
	}
	return selected, events
}

func (e *Engine) observeCall(ctx context.Context, grants *map[string]Grant, method string, p params) Result {
	fields := map[string]any{}
	switch method {
	case "projects.list":
		fields["limit"] = p.Limit
	case "threads.list":
		fields["project_id"] = p.Project
		fields["limit"] = p.Limit
	case "threads.read_progress":
		fields["project_id"] = p.Project
		fields["thread_id"] = p.Thread
		fields["limit"] = p.Limit
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		return Reject("BAD_REQUEST", "请求参数无效")
	}
	body, err := json.Marshal(operation{Method: method, Params: raw})
	if err != nil {
		return Reject("BAD_REQUEST", "请求格式无效")
	}
	return e.DispatchPaired(ctx, observeDevice, grants, true, true, body)
}

func (e *Engine) observeReceipts() []ObservedReceipt {
	rows := make([]ObservedReceipt, 0, len(e.records))
	for _, row := range e.records {
		if row.Receipt.RequestID == "" && row.Receipt.State == "" {
			continue
		}
		rows = append(rows, ObservedReceipt{
			RequestID: row.Receipt.RequestID, ProjectID: row.Project, ThreadID: row.Receipt.ThreadID,
			Method: row.Method, State: row.Receipt.State,
		})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if observeReceiptRank(rows[i].State) != observeReceiptRank(rows[j].State) {
			return observeReceiptRank(rows[i].State) < observeReceiptRank(rows[j].State)
		}
		return rows[i].RequestID > rows[j].RequestID
	})
	if len(rows) > 16 {
		rows = rows[:16]
	}
	return rows
}

func observePayload(value any) map[string]any {
	if payload, ok := value.(map[string]any); ok {
		raw, err := json.Marshal(payload)
		if err == nil {
			var decoded map[string]any
			if json.Unmarshal(raw, &decoded) == nil {
				return decoded
			}
		}
		return payload
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return map[string]any{}
	}
	var decoded map[string]any
	if json.Unmarshal(raw, &decoded) != nil {
		return map[string]any{}
	}
	return decoded
}

func observeRows(payload map[string]any, key string) []map[string]any {
	raw, _ := payload[key].([]any)
	if typed, ok := payload[key].([]map[string]any); ok {
		return typed
	}
	rows := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if row, ok := item.(map[string]any); ok {
			rows = append(rows, row)
		}
	}
	return rows
}

func observeTask(project Project, row map[string]any) ObservedTask {
	task := ObservedTask{
		ProjectID: project.ID, Project: project.Label, Host: project.Host,
		ThreadID: observeString(row["id"]), Title: observeString(row["title"]),
		Status: observeString(row["run_status"]), UpdatedAt: observeString(row["updated_at"]),
		Model: observeString(row["model"]), Effort: observeString(row["reasoning_effort"]),
	}
	if task.ProjectID == "" {
		task.ProjectID = observeString(row["project_id"])
	}
	if task.Host == "" {
		task.Host = observeString(row["host"])
	}
	if task.Title == "" {
		task.Title = "新会话"
	}
	if task.Status == "" {
		task.Status = "unavailable"
	}
	if task.Host == "" {
		task.Host = "codex"
	}
	return task
}

func observeEvent(row map[string]any) ObservedEvent {
	event := ObservedEvent{
		Role: observeString(row["role"]), Text: clip(observeString(row["text"]), 280),
	}
	if activity, ok := row["activity"].(map[string]any); ok {
		event.Kind = observeString(activity["kind"])
		event.Status = observeString(activity["status"])
		event.Preview = clip(observeString(activity["command_preview"]), 230)
		if event.Role == "" {
			event.Role = "activity"
		}
	}
	if change, ok := row["file_change"].(map[string]any); ok {
		event.Kind = "file_change"
		event.Status = observeString(change["status"])
		if event.Role == "" {
			event.Role = "activity"
		}
	}
	return event
}

func observeCounts(tasks []ObservedTask) ObservationCounts {
	counts := ObservationCounts{Total: len(tasks)}
	for _, task := range tasks {
		switch task.Status {
		case "running", "desktop":
			counts.Active++
		case "approval":
			counts.Approval++
		case "input":
			counts.Input++
		case "idle":
			counts.Idle++
		}
	}
	return counts
}

func observeFocus(tasks []ObservedTask) *ObservedTask {
	for i := range tasks {
		switch tasks[i].Status {
		case "approval", "input", "error", "running", "desktop":
			return &tasks[i]
		}
	}
	if len(tasks) == 0 {
		return nil
	}
	return &tasks[0]
}

func (e *Engine) observeNow(ctx context.Context, grants *map[string]Grant, tasks []ObservedTask, selected *ObservedTask, events []ObservedEvent) {
	if selected != nil {
		if now := observeNowText(events); now != "" {
			for i := range tasks {
				if tasks[i].ProjectID == selected.ProjectID && tasks[i].ThreadID == selected.ThreadID {
					tasks[i].Now = now
					break
				}
			}
		}
	}
	fetched := 0
	for i := range tasks {
		if ctx.Err() != nil || fetched >= 8 {
			return
		}
		switch tasks[i].Status {
		case "approval", "input", "error", "running", "desktop":
		default:
			continue
		}
		if tasks[i].Now != "" {
			continue
		}
		_, detail := e.observeDetail(ctx, grants, tasks, tasks[i].ProjectID, tasks[i].ThreadID)
		tasks[i].Now = observeNowText(detail)
		fetched++
	}
}

func observeNowText(events []ObservedEvent) string {
	tool, speech := "", ""
	for i := len(events) - 1; i >= 0; i-- {
		event := events[i]
		if tool == "" && event.Preview != "" {
			tool = clip(plainSnippet(event.Preview), 48)
		}
		if speech == "" && event.Text != "" && (event.Role == "assistant" || event.Role == "user" || event.Role == "") {
			speech = clip(plainSnippet(event.Text), 48)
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

func plainSnippet(text string) string {
	replacer := strings.NewReplacer("#", "", "*", "", "`", "", "|", " ", "[", "", "]", "", "(", " ", ")", " ")
	return strings.Join(strings.Fields(replacer.Replace(text)), " ")
}

func observeRank(status string) int {
	switch status {
	case "approval":
		return 0
	case "input":
		return 1
	case "running":
		return 2
	case "desktop":
		return 3
	case "error":
		return 4
	default:
		return 5
	}
}

func observeReceiptRank(state string) int {
	switch state {
	case "uncertain":
		return 0
	case "queued":
		return 1
	case "submitted", "steered":
		return 2
	default:
		return 3
	}
}

func observeString(value any) string {
	text, _ := value.(string)
	return strings.TrimSpace(text)
}

func selectedProject(task *ObservedTask) string {
	if task == nil {
		return ""
	}
	return task.Project
}

func selectedHost(task *ObservedTask) string {
	if task == nil {
		return ""
	}
	return task.Host
}
