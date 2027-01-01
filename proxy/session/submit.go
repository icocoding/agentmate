package session

import (
	"context"
	"encoding/json"
	"runtime"
	"strings"

	"github.com/icocoding/agentmate/proxy/codex"
)

func (e *Engine) submit(ctx context.Context, device string, permissions *map[string]Grant, op operation, p params) Result {
	key := device + "/" + op.ID
	create := op.Method == "threads.create"
	nativeGrant := e.readGrant(ctx, permissions, p)
	if !create && e.desktopHandoffs.Status(p.Thread) == "opening" {
		return Reject("THREAD_BUSY", "会话正在交接给 Codex Desktop")
	}
	if !create {
		if !nativeGrant.Send || p.Project == "" || p.Project != nativeGrant.Project || p.Project == unassigned {
			return forbidden()
		}
	}
	grant := e.grant(permissions, p.Project, true)
	if (create && !grant.Create) || (!create && !grant.Send) {
		return forbidden()
	}
	project, _ := e.project(p.Project)
	local := e.desktopQueue != nil && !project.Native.Remote && runtime.GOOS == "darwin"
	if p.ExecutionHost != "" && (!local || op.Method == "messages.steer" || (p.ExecutionHost != "proxy" && p.ExecutionHost != "desktop")) {
		return Reject("BAD_REQUEST", "这个会话不支持选择执行端")
	}
	body, _ := json.Marshal(p)
	digest := Fingerprint(append([]byte(op.Method+"\n"), body...))
	if row, exists := e.records[key]; exists {
		if row.Digest != digest {
			return Reject("REQUEST_CONFLICT", "该编号已经用于另一项操作")
		}
		return e.recover(ctx, key, row, permissions)
	}
	if len(e.records) >= 16000 {
		return Reject("RATE_LIMITED", "本机回执已达到上限")
	}
	var native codex.Thread
	if !create {
		var outcome Result
		native, outcome = e.authorizedThread(ctx, nativeGrant)
		if !outcome.OK {
			return outcome
		}
	} else {
		project, _ := e.project(p.Project)
		if !project.Native.Remote {
			actual, err := canonicalDirectory(project.Path)
			if err != nil || actual != project.Path {
				return forbidden()
			}
		}
		native.CWD = project.Path
	}
	row := record{Digest: digest, Project: p.Project, Method: op.Method, NativeRequest: Fingerprint([]byte("agma-lan-v2/" + key))[:32],
		Receipt: Receipt{RequestID: op.ID, State: "uncertain", ThreadID: p.Thread}}
	permission := codex.ChatPermission{}
	if p.Permission != "" {
		var failure Result
		permission, failure = e.resolvePermission(ctx, native, p, create)
		if !failure.OK {
			row.Receipt.Error = failure.Error
			row.Receipt.State = "failed"
			if e.persist(key, row) != nil {
				return Reject("HOST_ERROR", "电脑无法保存请求回执")
			}
			return success(row.Receipt)
		}
	}
	if p.Model != "" || p.Effort != "" {
		cfg, err := e.modelContext(ctx, native)
		if err != nil {
			row.Receipt.Error = hostFailure(err).Error
		} else if models, err := codex.ListModels(ctx, e.host.Call, cfg.ModelProvider); err != nil {
			row.Receipt.Error = Reject("MODEL_LIST_FAILED", "当前 Codex 无法提供模型列表").Error
		} else {
			row.Receipt.Error = validateSettings(models, cfg, p).Error
		}
		if row.Receipt.Error != nil {
			row.Receipt.State = "failed"
			if e.persist(key, row) != nil {
				return Reject("HOST_ERROR", "电脑无法保存请求回执")
			}
			return success(row.Receipt)
		}
	}
	input := codex.TextInput(p.Thread, row.NativeRequest, p.Text)["input"].([]map[string]any)
	if len(p.Attachments) > 0 {
		var failure *Failure
		input, failure = e.prepareAttachments(device, native.CWD, p)
		if failure != nil {
			row.Receipt.Error = failure
			row.Receipt.State = "failed"
			if e.persist(key, row) != nil {
				return Reject("HOST_ERROR", "电脑无法保存请求回执")
			}
			return success(row.Receipt)
		}
	}

	if e.persist(key, row) != nil {
		return Reject("HOST_ERROR", "电脑无法保存请求回执")
	}
	var state, turn string
	desktop := p.ExecutionHost == "desktop"
	if !create && local && codex.ExecutionHost(native) == "desktop" {
		desktop = false
	}
	var err error
	if create {
		project, _ := e.project(p.Project)
		var thread string
		settings := map[string]any{}
		permission.Apply(settings)
		if desktop {
			// A fresh Desktop thread must release its writer as soon as the
			// Proxy unsubscribes, even on hosts with a long idle grace period.
			settings["config"] = map[string]any{"thread_unload_delay_secs": 0}
		}
		if nativeID := project.Native.StartProjectID(); nativeID != "" {
			settings["projectId"] = nativeID
		}
		thread, err = codex.Create(ctx, e.host.Call, project.Path, p.Model, settings, true)
		if err == nil {
			row.Receipt.ThreadID = thread
			// Record the native thread before sending. On interruption the original
			// request cannot create a second thread or automatically resend its text.
			if e.persist(key, row) != nil {
				return success(e.records[key].Receipt)
			}
			parameters := map[string]any{"threadId": thread, "clientUserMessageId": row.NativeRequest, "input": input}
			if p.Effort != "" {
				parameters["effort"] = p.Effort
			}
			if desktop {
				native, err = codex.Read(ctx, e.host.Call, thread)
				if err == nil {
					err = codex.SetQueueSettings(ctx, e.host.Call, native, "", p.Effort, codex.ChatPermission{})
				}
				if err == nil && p.Text == "" {
					p.Text = "Agma"
				}
				if err == nil {
					err = e.host.SendDesktop(ctx, &e.desktopHandoffs, native, row.NativeRequest, input, p.Text)
				}
			} else {
				turn, err = codex.StartTurn(ctx, e.host.Call, parameters)
			}
			state = "submitted"
		}
	} else if op.Method == "messages.steer" {
		state = "steered"
		turn, err = e.steer(ctx, native, p.Turn, row.NativeRequest, input)
		if err == nil {
			turn = p.Turn
		}
	} else {
		state = "queued"
		if p.Model != "" || p.Effort != "" || p.Permission != "" {
			err = codex.SetQueueSettings(ctx, e.host.Call, native, p.Model, p.Effort, permission)
		}
		if err == nil {
			if local && codex.ExecutionHost(native) == "desktop" {
				err = codex.Enqueue(ctx, e.host.Call, native.ID, row.NativeRequest, input)
			} else if desktop {
				err = e.host.SendDesktop(ctx, &e.desktopHandoffs, native, row.NativeRequest, input, "")
			} else {
				err = codex.Queue(ctx, e.host.Call, native.ID, row.NativeRequest, input)
			}
		}
	}
	row.Turn = turn
	if err == nil && desktop {
		row.Receipt.Error = Reject("DESKTOP_OPENING", "正在交接给 Codex Desktop").Error
	} else if err == nil {
		row.Receipt.State = state
	} else {
		row.Receipt.Error = hostFailure(err).Error
		if !codex.UnknownOutcome(err) {
			row.Receipt.State = "failed"
			if create && row.Receipt.ThreadID != "" {
				row.Receipt.State = "created"
			}
		}
	}
	if e.persist(key, row) != nil {
		return success(e.records[key].Receipt)
	}
	return success(row.Receipt)
}

func (e *Engine) status(ctx context.Context, device string, permissions *map[string]Grant, id string) Result {
	key := device + "/" + id
	row, ok := e.records[key]
	if !ok || !requestID.MatchString(id) {
		return Reject("REQUEST_NOT_FOUND", "本设备没有该请求的回执")
	}
	return e.recover(ctx, key, row, permissions)
}

func (e *Engine) recover(ctx context.Context, key string, row record, permissions *map[string]Grant) Result {
	if row.Backend == "dsh" {
		return e.recoverDSH(ctx, key, row, permissions)
	}
	if p, _ := e.project(row.Project); p.Host == "dsh" {
		return forbidden()
	}
	g := e.grant(permissions, row.Project, true)
	create := row.Method == "threads.create"
	if !g.Read || (create && !g.Create) || (!create && !g.Send) {
		return forbidden()
	}
	if row.Receipt.ThreadID == "" {
		return success(row.Receipt)
	}
	thread := e.readGrant(ctx, permissions, params{Project: row.Project, Thread: row.Receipt.ThreadID})
	if !thread.Read || thread.Project != row.Project || (!create && !thread.Send) {
		return forbidden()
	}
	_, outcome := e.authorizedThread(ctx, thread)
	if !outcome.OK {
		return outcome
	}
	if row.DesktopSteerTurn != "" {
		return e.resolveDesktopQueue(ctx, key, row)
	}
	if row.Receipt.Error != nil && row.Receipt.Error.Code == "DESKTOP_OPENING" {
		switch e.desktopHandoffs.Delivery(row.Receipt.ThreadID, row.NativeRequest) {
		case "opening":
			return success(row.Receipt)
		case "opened":
			row.Receipt.State = "queued"
			row.Receipt.Error = nil
		case "failed", "busy", "timeout":
			row.Receipt.State = "failed"
			row.Receipt.Error = Reject("DESKTOP_UNAVAILABLE", "Desktop 未接手，请重试").Error
		default:
			row.Receipt.Error = Reject("RECOVERY_UNCERTAIN", "请核对原会话的消息状态").Error
		}
		if e.persist(key, row) != nil {
			return success(e.records[key].Receipt)
		}
	}
	switch row.Receipt.State {
	case "uncertain", "submitted", "queued", "steered":
		if state := e.observe(ctx, row); state != "" && state != row.Receipt.State {
			row.Receipt.State = state
			row.Receipt.Error = nil
			if e.persist(key, row) != nil {
				return success(e.records[key].Receipt)
			}
		}
	}
	return success(row.Receipt)
}

func isFinalReply(item codex.Item) bool {
	return item.Type == "agentMessage" && item.Text != "" &&
		(item.Phase == "" || item.Phase == "final_answer")
}

// A phone can stop polling requests.status once the message is queued.
// Reconcile only the requesting device's own submissions using the history
// already read for this thread. Entries arrive newest first.
func (e *Engine) confirmHistoryReplies(device string, thread ThreadGrant, entries []codex.Entry) {
	if len(entries) == 0 {
		return
	}
	replies := map[string]bool{}
	answered := map[string]string{}
	for _, entry := range entries {
		if entry.TurnID == "" {
			continue
		}
		if isFinalReply(entry.Item) {
			replies[entry.TurnID] = true
		}
		if entry.Item.Type == "userMessage" && replies[entry.TurnID] {
			if id := entry.Item.UserRequestID(); id != "" {
				answered[id] = entry.TurnID
			}
		}
	}
	if len(answered) == 0 {
		return
	}
	for key, row := range e.records {
		if !strings.HasPrefix(key, device+"/") || row.Project != thread.Project ||
			row.Receipt.ThreadID != thread.ID || row.DesktopSteerTurn != "" ||
			(row.Receipt.State != "queued" && row.Receipt.State != "submitted") {
			continue
		}
		turn := answered[row.NativeRequest]
		if turn == "" || (row.Turn != "" && row.Turn != turn) {
			continue
		}
		row.Receipt.State = "has_reply"
		row.Receipt.Error = nil
		if e.persist(key, row) != nil {
			return
		}
	}
}

func (e *Engine) observe(ctx context.Context, row record) string {
	thread := row.Receipt.ThreadID
	cursor := ""
	replies := map[string]bool{}
	for range 10 {
		page, err := codex.History(ctx, e.host.Call, thread, cursor, 30)
		if err != nil {
			break
		}
		for _, entry := range page.Data {
			if isFinalReply(entry.Item) {
				if row.Turn != "" && entry.TurnID == row.Turn {
					return "has_reply"
				}
				replies[entry.TurnID] = true
			}
			if entry.Item.Type == "userMessage" && entry.Item.UserRequestID() == row.NativeRequest {
				if replies[entry.TurnID] {
					return "has_reply"
				}
				if row.Receipt.State == "submitted" {
					return ""
				}
				return "submitted"
			}
		}
		if page.Next == "" || page.Next == cursor {
			break
		}
		cursor = page.Next
	}
	if row.Receipt.State != "uncertain" {
		return ""
	}
	var queue struct {
		Data []struct {
			Client string `json:"clientUserMessageId"`
		} `json:"data"`
	}
	if err := e.host.Call(ctx, "thread/queue/list", map[string]any{"threadId": thread, "limit": 50}, &queue); err == nil {
		for _, item := range queue.Data {
			if item.Client == row.NativeRequest {
				return "queued"
			}
		}
	}
	return ""
}

func (e *Engine) resolvePermission(ctx context.Context, native codex.Thread, p params, create bool) (codex.ChatPermission, Result) {
	empty := codex.ChatPermission{}
	if p.Permission != "request" && p.Permission != "auto" && p.Permission != "full" && p.Permission != "custom" {
		return empty, Reject("PERMISSION_UNAVAILABLE", "当前宿主不支持该权限配置")
	}
	if (p.Permission == "full" || p.Permission == "custom") && !p.PermissionConfirmed {
		return empty, Reject("PERMISSION_CONFIRM", "请确认权限范围后再发送")
	}
	if create && p.Permission == "custom" {
		return empty, success(nil)
	}
	choices, err := codex.PermissionOptions(ctx, e.host.Call, native.CWD)
	permission, ok := choices[p.Permission]
	if err != nil || !ok {
		return empty, Reject("PERMISSION_UNAVAILABLE", "当前宿主不支持该权限配置")
	}
	return permission, success(nil)
}
