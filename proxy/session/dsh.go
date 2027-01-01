package session

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/icocoding/agentmate/proxy/dsh"
	"github.com/icocoding/agentmate/proxy/localstate"
)

const dshPrefix = "dsh:"

func dshThread(project, native string) string { return dshPrefix + project + ":" + native }

func dshNative(project, thread string) string {
	native, ok := strings.CutPrefix(thread, dshThread(project, ""))
	if !ok || !dsh.IDValid(native) {
		return ""
	}
	return native
}

func dshError(err error) Result {
	switch {
	case errors.Is(err, dsh.ErrMembership):
		return forbidden()
	case errors.Is(err, dsh.ErrBusy):
		return Reject("HARNESS_DESKTOP_BUSY", "该 DSH 会话正由电脑端打开，请关闭后再发送")
	case errors.Is(err, dsh.ErrRegistration):
		return Reject("HARNESS_REGISTRATION_REQUIRED", "请先在电脑端启用 DSH 会话登记")
	default:
		return Reject("HARNESS_UNAVAILABLE", "当前无法连接 DeepSeek Harness Desktop")
	}
}

func (e *Engine) dispatchDSH(ctx context.Context, device string, grants *map[string]Grant, v2 bool, op operation, p params) Result {
	if op.Method == "threads.create" && p.Project == "" {
		p.Project = p.Workspace
	}
	if p.Workspace != "" && p.Workspace != p.Project {
		return forbidden()
	}
	p.Workspace = ""
	project, exists := e.project(p.Project)
	if !exists || project.Host != "dsh" || !e.grant(grants, project.ID, v2).Read {
		return forbidden()
	}
	grant := e.grant(grants, project.ID, v2)
	if p.Thread != "" && dshNative(project.ID, p.Thread) == "" {
		return forbidden()
	}
	switch op.Method {
	case "threads.list":
		return e.listDSH(ctx, device, project, grant, p)
	case "threads.read", "threads.read_progress", "threads.read_timeline":
		return e.readDSH(ctx, device, project, grant, p, op.Method != "threads.read")
	case "images.preview":
		return e.dshImagePreview(ctx, project, p)
	case "messages.read":
		row, err := e.nativeDSH(ctx, project, dshNative(project.ID, p.Thread))
		if err != nil {
			return dshError(err)
		}
		for _, item := range row.Messages {
			if item.Activity == nil && dshMessageID(item) == p.Message {
				return e.messageTextChunk(device, p, item.Text)
			}
		}
		return Reject("MESSAGE_NOT_FOUND", "此会话未找到该消息")

	case "models.list", "reasoning.list", "permissions.list":
		return e.settingsDSH(ctx, project, grant, op.Method, p)
	case "interactions.list", "interactions.respond", "turns.stop":
		return e.controlDSH(project, grant, op.Method, p)
	case "messages.queue":
		if p.Decision != "" || !grant.Send {
			return forbidden()
		}
		return success(map[string]any{"supports_queue": false, "items": []any{}})
	case "project.files.list", "project.files.read":
		if _, err := e.nativeDSH(ctx, project, dshNative(project.ID, p.Thread)); err != nil {
			return dshError(err)
		}
		return e.scopedFiles(device, project, p.Thread, op.Method, p)
	case "attachments.put":
		if p.Thread == "" {
			if !grant.Create {
				return forbidden()
			}
			if _, err := e.dsh.Registration(); err != nil {
				return dshError(err)
			}
		} else {
			if !grant.Send {
				return forbidden()
			}
			session, err := e.nativeDSH(ctx, project, dshNative(project.ID, p.Thread))
			if err != nil {
				return dshError(err)
			}
			if session.Busy {
				return dshError(dsh.ErrBusy)
			}
		}
		return e.storeUpload(device, p)
	case "threads.create", "messages.send", "messages.steer":
		if (op.Method == "threads.create" && !grant.Create) || (op.Method != "threads.create" && !grant.Send) {
			return forbidden()
		}
		if op.Method == "messages.steer" && (p.Turn == "" || p.Model != "" || p.Effort != "" || p.Permission != "" || p.PermissionConfirmed) {
			return Reject("BAD_REQUEST", "引导时须指定当前轮次并沿用会话设置")
		}
		if !requestID.MatchString(op.ID) || (strings.TrimSpace(p.Text) == "" && len(p.Attachments) == 0) ||
			(op.Method == "messages.steer" && len(p.Attachments) != 0) {
			return Reject("BAD_REQUEST", "DSH 消息或附件无效")
		}
		job, cancel := context.WithTimeout(context.WithoutCancel(ctx), 16*time.Second)
		defer cancel()
		return e.submitDSH(job, device, grants, project, op, p)
	default:
		return Reject("METHOD_NOT_SUPPORTED", "当前 DSH 宿主不提供此操作")
	}
}

func (e *Engine) pendingDSH(project Project, only string) []string {
	var ids []string
	for _, record := range e.records {
		if record.Backend == "dsh" && record.Method == "threads.create" && record.Project == project.ID {
			id := dshNative(project.ID, record.Receipt.ThreadID)
			if id != "" && (only == "" || id == only) && e.dsh.PendingRegistration(record.NativeRequest, id, project.Path) {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

func (e *Engine) nativeDSH(ctx context.Context, project Project, native string) (dsh.Session, error) {
	if native == "" {
		return dsh.Session{}, dsh.ErrMembership
	}
	return e.dsh.ReadSession(ctx, project.Path, native, e.pendingDSH(project, native), true)
}

func dshApprovals(row dsh.Session, acp int) int {
	if row.PendingApprovals > acp {
		return row.PendingApprovals
	}
	return acp
}

func dshSummary(project Project, row dsh.Session, send bool, execution dshExecution, approvals int) map[string]any {
	status := "idle"
	switch {
	case execution.Turn != "", row.Busy && row.OpenTurn != "":
		status = "running"
	case row.Busy:
		// DSH Desktop holds the session lock while the conversation is open
		// there; without an open turn nothing is running.
		status = "desktop"
	case row.LastTurnFailed:
		status = "failed"
	}
	if send && approvals > 0 {
		status = "approval"
	}
	title := row.Title
	if title == "" {
		title = "DeepSeek Harness"
	}
	return map[string]any{
		"id": dshThread(project.ID, row.ID), "native_id": row.ID, "title": clip(title, 250),
		"project_id": project.ID, "host": "dsh", "run_status": status, "can_send": send,
		"updated_at": row.Updated.UTC().Format(time.RFC3339Nano),
		"model":      row.Model, "reasoning_effort": row.Effort, "permission_mode": row.Permission,
	}
}

func (e *Engine) listDSH(ctx context.Context, device string, project Project, grant Grant, p params) Result {
	scope := device + "/dsh/threads/" + project.ID
	cursor, ok := e.parse(scope, p.Cursor)
	if !ok {
		return Reject("BAD_REQUEST", "会话分页无效")
	}
	sessions, err := e.dsh.Sessions(ctx, project.Path, "", e.pendingDSH(project, ""))
	if err != nil {
		return dshError(err)
	}
	sort.Slice(sessions, func(i, j int) bool {
		a, b := sessions[i], sessions[j]
		if a.Updated.Equal(b.Updated) {
			return a.ID < b.ID
		}
		return a.Updated.After(b.Updated)
	})
	items := []map[string]any{}
	workspaces := []map[string]string{}
	if grant.Create {
		if _, err := e.dsh.Registration(); err == nil {
			workspaces = append(workspaces, map[string]string{"id": project.ID, "label": project.Label})
		}
	}
	response := map[string]any{"workspaces": workspaces}
	var prior pageCursor
	for _, row := range sessions {
		stamp := row.Updated.UnixNano()
		if cursor.After != "" && (stamp > cursor.Updated || stamp == cursor.Updated && row.ID <= cursor.After) {
			continue
		}
		if len(items) == limit(p.Limit, 35) {
			response["next_cursor"] = e.sign(scope, prior)
			break
		}
		execution, approvals, _ := e.dshExecution(project, dshThread(project.ID, row.ID))
		items = append(items, dshSummary(project, row, grant.Send, execution, dshApprovals(row, approvals)))
		prior = pageCursor{After: row.ID, Updated: stamp}
	}
	response["threads"] = items
	return success(response)
}

func (e *Engine) readDSH(ctx context.Context, device string, project Project, grant Grant, p params, timeline bool) Result {
	native := dshNative(project.ID, p.Thread)
	execution, approvals, started := e.dshExecution(project, p.Thread)
	row, err := e.nativeDSH(ctx, project, native)
	if errors.Is(err, dsh.ErrMembership) && execution.Turn != "" && e.dshSessionMember(project, native) {
		// A new ACP session can ask for permission before its first journal flush.
		row, err = dsh.Session{ID: native, Updated: started, Busy: true}, nil
	}
	if err != nil {
		return dshError(err)
	}
	if p.Older != "" && p.Newer != "" {
		return Reject("BAD_REQUEST", "请选择一种翻页方向")
	}
	if execution.Turn == "" && row.Busy && timeline && grant.Send {
		if _, _, err := dsh.LoadDesktopRemote(e.state.Path); err == nil {
			execution = dshExecution{Turn: row.OpenTurn, Status: "inProgress", CanQueue: true, CanSteer: row.OpenTurn != ""}
		}
	}
	scope := device + "/dsh/" + p.Thread
	if timeline {
		scope += "/timeline"
	} else {
		row.Messages = slices.DeleteFunc(row.Messages, func(m dsh.Message) bool { return m.Activity != nil })
	}
	older, ok := e.parse(scope+"/older", p.Older)
	newer, ok2 := e.parse(scope+"/newer", p.Newer)
	if !ok || !ok2 {
		return Reject("BAD_REQUEST", "会话分页无效")
	}
	first, last := 0, len(row.Messages)
	for i, m := range row.Messages {
		id := dshMessageID(m)
		if older.After != "" && older.After == id {
			last = i
		}
		if newer.After != "" && newer.After == id {
			first = i + 1
		}
	}
	if older.After != "" && last == len(row.Messages) || newer.After != "" && first == 0 {
		return Reject("CURSOR_INVALID", "会话进度已变化，请重新读取")
	}
	first = max(first, last-limit(p.Limit, 25))
	items := []map[string]any{}
	for _, m := range row.Messages[first:last] {
		content := clip(m.Text, 2500)
		item := map[string]any{"id": dshMessageID(m), "turn_id": m.Turn, "role": m.Role, "text": content, "truncated": content != m.Text}
		if len(m.Images) != 0 {
			item["image_count"] = len(m.Images)
		}
		if m.Activity != nil {
			item["activity"] = m.Activity
		}
		if timeline && m.Timestamp > 0 {
			item["timestamp_ms"] = m.Timestamp
		}
		items = append(items, item)
	}
	approvals = dshApprovals(row, approvals)
	response := map[string]any{"thread": dshSummary(project, row, grant.Send, execution, approvals), "items": items}
	if usage := e.dshUsage(project, p.Thread, row.Usage); usage != nil {
		response["harness_usage"] = usage
	}
	if timeline && grant.Send && (execution.Status != "" || approvals > 0) {
		response["execution"] = execution
		response["interaction_count"] = approvals
	}
	if first > 0 && p.Newer == "" {
		response["older_cursor"] = e.sign(scope+"/older", pageCursor{After: dshMessageID(row.Messages[first])})
	}
	if last > 0 && p.Older == "" {
		response["newer_cursor"] = e.sign(scope+"/newer", pageCursor{After: dshMessageID(row.Messages[last-1])})
	}
	return success(response)
}

func dshMessageID(m dsh.Message) string {
	if m.Activity != nil {
		return Fingerprint([]byte(m.Turn + "\x00activity\x00" + m.ID))
	}
	return Fingerprint([]byte(m.Turn + "\x00" + m.ID))
}

func optionRows(option dsh.Option) []map[string]string {
	rows := []map[string]string{}
	for _, choice := range option.Choices() {
		if choice.Value != "" && len(rows) < 200 {
			rows = append(rows, map[string]string{"id": choice.Value, "name": choice.Name})
		}
	}
	return rows
}

func (e *Engine) settingsDSH(ctx context.Context, project Project, grant Grant, method string, p params) Result {
	if !grant.Send && !grant.Create {
		return forbidden()
	}
	var row dsh.Session
	if p.Thread != "" {
		var err error
		row, err = e.nativeDSH(ctx, project, dshNative(project.ID, p.Thread))
		if err != nil {
			return dshError(err)
		}
	}
	if method == "permissions.list" && p.Thread != "" && row.Busy {
		if desktopOptions, err := dsh.DesktopPermissionOptions(ctx, e.state.Path); err == nil {
			available := make([]map[string]string, 0, len(desktopOptions))
			for _, option := range desktopOptions {
				available = append(available, map[string]string{"id": option.Value, "name": option.Name})
			}
			return success(map[string]any{"current": row.Permission, "options": available})
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if method == "models.list" {
		models, images, err := e.dsh.ImageModels(ctx, e.state.Path, project.Path)
		if err != nil {
			return dshError(err)
		}
		current := models.ResolveModel(row.Model)
		if p.Thread == "" {
			current = models.Current
		}
		if row.Busy || (p.Thread != "" && !grant.Send) || (p.Thread == "" && !grant.Create) {
			images = nil
		}
		return success(map[string]any{"current": current, "models": optionRows(models), "image_models": images})
	}
	options, err := e.dsh.Probe(ctx, e.state.Path, project.Path)
	if err != nil {
		return dshError(err)
	}
	switch method {
	case "reasoning.list":
		if p.Model != "" && p.Model != options.Model().Current {
			return success(map[string]any{"options": []any{}})
		}
		return success(map[string]any{"current": row.Effort, "options": optionRows(options.Reasoning())})
	default:
		return success(map[string]any{"current": row.Permission, "options": optionRows(options.Permission())})
	}
}

func (e *Engine) submitDSH(ctx context.Context, device string, grants *map[string]Grant, project Project, op operation, p params) Result {
	key := device + "/" + op.ID
	body, _ := json.Marshal(p)
	digest := Fingerprint(append([]byte("dsh/"+op.Method+"\n"), body...))
	if row, ok := e.records[key]; ok {
		if row.Digest != digest {
			return Reject("REQUEST_CONFLICT", "该编号已经用于另一项操作")
		}
		return e.recoverDSH(ctx, key, row, grants)
	}
	if len(e.records) >= 16000 {
		return Reject("RATE_LIMITED", "本机回执已达到上限")
	}
	row := record{Backend: "dsh", Digest: digest, Project: project.ID, Method: op.Method,
		NativeRequest: Fingerprint([]byte("agma-lan-v2/dsh/" + key))[:32],
		Receipt:       Receipt{RequestID: op.ID, State: "uncertain", ThreadID: p.Thread}}
	native := dshNative(project.ID, p.Thread)
	var images []dsh.Image
	if len(p.Attachments) != 0 {
		var failure *Failure
		images, failure = e.dshImages(device, p)
		if failure != nil {
			return Result{Error: failure}
		}
	}
	if op.Method != "threads.create" {
		if execution, _, _ := e.dshExecution(project, p.Thread); execution.Turn != "" {
			if p.Turn != "" {
				return Reject("TURN_CHANGED", "此 DSH Desktop 轮次已结束或不可引导")
			}
			return dshError(dsh.ErrBusy)
		}
		session, err := e.nativeDSH(ctx, project, native)
		if err != nil {
			return dshError(err)
		}
		if session.Busy {
			if len(images) != 0 {
				return dshError(dsh.ErrBusy)
			}
			return e.sendDSHDesktop(ctx, key, row, session, p)
		}
		if p.Turn != "" {
			return Reject("TURN_CHANGED", "此 DSH Desktop 轮次已结束或不可引导")
		}
	} else if _, err := e.dsh.Registration(); err != nil {
		return dshError(err)
	}
	if e.persist(key, row) != nil {
		return Reject("HOST_ERROR", "电脑无法保存请求回执")
	}
	fail := func(failure *Failure) Result {
		row.Receipt.State, row.Receipt.Error = "failed", failure
		if op.Method == "threads.create" && row.Receipt.ThreadID != "" {
			row.Receipt.State = "created"
		}
		if e.persist(key, row) != nil {
			return success(e.records[key].Receipt)
		}
		return success(row.Receipt)
	}
	var client *dsh.ACP
	var err error
	if len(images) != 0 {
		client, err = e.dsh.OpenImageSession(ctx, e.dshLife, e.state.Path, project.Path, native, p.Model)
	} else {
		client, err = e.dsh.Open(ctx, e.dshLife, e.state.Path, project.Path, native)
	}
	if err != nil {
		return fail(dshError(err).Error)
	}
	e.dshACP.Add(1)
	closeACP := func() {
		client.Close()
		e.dshACP.Add(-1)
	}
	closeOnReturn := true
	defer func() {
		if closeOnReturn {
			closeACP()
		}
	}()
	if native == "" {
		row.Receipt.ThreadID = dshThread(project.ID, client.ID)
		if e.persist(key, row) != nil {
			return success(e.records[key].Receipt)
		}
		if err := e.dsh.RegisterSession(row.NativeRequest, client.ID, project.Path); err != nil {
			return fail(dshError(err).Error)
		}
	}
	if p.Permission != "" {
		if (p.Permission == "full-access" || p.Permission == "danger-full-access" || p.Permission == "unrestricted") && !p.PermissionConfirmed {
			return fail(Reject("PERMISSION_CONFIRM", "请先确认 DSH 权限范围").Error)
		}
		if err := client.Select(ctx, client.Options.Permission(), p.Permission); err != nil {
			return fail(Reject("PERMISSION_UNAVAILABLE", "DSH 不支持所选权限").Error)
		}
	}
	if err := client.Select(ctx, client.Options.Model(), p.Model); err != nil {
		return fail(Reject("MODEL_UNAVAILABLE", "DSH 不支持所选模型").Error)
	}
	if err := client.Select(ctx, client.Options.Reasoning(), p.Effort); err != nil {
		return fail(Reject("REASONING_UNAVAILABLE", "DSH 不支持所选推理强度").Error)
	}
	if ctx.Err() != nil {
		return fail(dshError(ctx.Err()).Error)
	}
	call, err := client.StartPrompt(p.Text, images...)
	if errors.Is(err, dsh.ErrImageUnsupported) {
		return fail(Reject("DSH_IMAGE_UNSUPPORTED", "当前 DSH 连接或模型不支持图片").Error)
	}
	if err != nil {
		return success(row.Receipt)
	}
	row.Receipt.State = "submitted"
	row.Turn = row.NativeRequest
	thread := row.Receipt.ThreadID
	run := e.trackDSHRun(project, thread, row.Turn)
	e.dshJobs.Add(1)
	closeOnReturn = false
	go func(request string) {
		defer e.dshJobs.Done()
		defer e.finishDSHRun(thread, run)
		stop, err := client.WaitPrompt(e.dshLife, call, e.dshPromptControls(run))
		closeACP()
		if e.dshLife.Err() != nil {
			return
		}
		switch {
		case err == nil && (stop == "end_turn" || stop == "max_tokens"):
			_ = e.state.Save("dsh-result-"+request+".json", Receipt{State: "has_reply"})
		case err == nil && stop == "cancelled":
			_ = e.state.Save("dsh-result-"+request+".json", Receipt{State: "interrupted"})
		case err == nil || errors.Is(err, dsh.ErrRejected):
			_ = e.state.Save("dsh-result-"+request+".json", Receipt{State: "failed", Error: dshError(dsh.ErrUnavailable).Error})
		}
	}(row.NativeRequest)
	if e.persist(key, row) != nil {
		return success(e.records[key].Receipt)
	}
	return success(row.Receipt)
}

func (e *Engine) recoverDSH(ctx context.Context, key string, row record, grants *map[string]Grant) Result {
	project, exists := e.project(row.Project)
	grant := e.grant(grants, row.Project, true)
	if !exists || project.Host != "dsh" || !grant.Read ||
		row.Method == "threads.create" && !grant.Create || row.Method != "threads.create" && !grant.Send {
		return forbidden()
	}
	workspace, err := e.dsh.Workspace(project.Path)
	if err != nil {
		return dshError(err)
	}
	if row.Receipt.ThreadID != "" {
		native := dshNative(project.ID, row.Receipt.ThreadID)
		if native == "" || workspace.Archived[native] {
			return forbidden()
		}
		session, err := e.nativeDSH(ctx, project, native)
		if err != nil && !e.dsh.PendingRegistration(row.NativeRequest, native, project.Path) {
			return dshError(err)
		}
		if row.DesktopRemote {
			return e.recoverDSHDesktop(key, row, session)
		}
	}
	if row.Receipt.State == "submitted" || row.Receipt.State == "uncertain" {
		raw, err := localstate.Read(filepath.Join(e.state.Path, "dsh-result-"+row.NativeRequest+".json"), 4096)
		var result Receipt
		if err == nil && json.Unmarshal(raw, &result) == nil &&
			(result.State == "has_reply" || result.State == "interrupted" || result.State == "failed") {
			row.Receipt.State, row.Receipt.Error = result.State, result.Error
			if e.persist(key, row) != nil {
				return success(e.records[key].Receipt)
			}
		}
	}
	return success(row.Receipt)
}
