package session

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/icocoding/agentmate/proxy/codex"
	"github.com/icocoding/agentmate/proxy/connection"
)

func (s *cliSource) harnessProjects(ctx context.Context, section, scope string) ([]Project, error) {
	var projects []Project
	params := map[string]any{"connection_id": connection.LocalHarnessID, "limit": 80}
	cursors := map[string]bool{}
	for range 20 {
		reply, err := s.remoteDSH.Call(ctx, "", "remote.projects.list", params)
		if err != nil || !reply.OK {
			return nil, errors.New("DSH CLI project catalog unavailable")
		}
		rows, ok := reply.Result["projects"].([]any)
		if !ok {
			return nil, errors.New("invalid DSH CLI projects")
		}
		for _, item := range rows {
			row, _ := item.(map[string]any)
			native, _ := row["id"].(string)
			label, _ := row["label"].(string)
			create, _ := row["can_create"].(bool)
			if validHarnessRoute(native) && strings.TrimSpace(label) != "" && len(label) <= 256 {
				pid := cliProjectPrefix + Fingerprint([]byte(scope + "\x00" + native))[:40]
				projects = append(projects, Project{ID: pid, Host: "dsh", Section: section, Label: label, NoCreate: !create,
					Native: codex.DesktopProject{ID: native, Remote: true}})
			}
		}
		next, _ := reply.Result["next_cursor"].(string)
		if next == "" {
			return projects, nil
		}
		if cursors[next] {
			break
		}
		cursors[next] = true
		params["cursor"] = next
	}
	return nil, errors.New("invalid DSH CLI project pagination")
}

const cliHarnessThread = "cli-dsh:"

func validHarnessRoute(id string) bool {
	return strings.HasPrefix(id, "dsh:") && len(id) > 4 && len(id) <= 180 && !strings.ContainsAny(id, "\r\n\x00")
}

func (e *Engine) cliHarnessPublicID(project, native string) string {
	return cliHarnessThread + e.sign(project+"/cli-dsh", pageCursor{After: native})
}

func (e *Engine) dispatchCLIHarness(ctx context.Context, device string, project Project, grant Grant, source *cliSource, op operation, p params) Result {
	method := op.Method
	args := map[string]any{}
	if p.Limit > 0 {
		args["limit"] = p.Limit
	}
	if p.Cursor != "" {
		args["cursor"] = p.Cursor
	}
	if p.Older != "" {
		args["older_cursor"] = p.Older
	}
	if p.Newer != "" {
		args["newer_cursor"] = p.Newer
	}
	if p.Thread != "" {
		handle, ok := strings.CutPrefix(p.Thread, cliHarnessThread)
		cursor, valid := e.parse(project.ID+"/cli-dsh", handle)
		if !ok || !valid || !validHarnessRoute(cursor.After) {
			return forbidden()
		}
		args["thread_id"] = cursor.After
	} else if method != "requests.status" {
		args["connection_id"] = connection.LocalHarnessID
		args["project_id"] = project.Native.ID
	}
	requestID := ""
	var fileScope, messageScope string
	switch method {
	case "threads.list":
		method = "remote.threads.list"
	case "threads.read", "threads.read_progress", "threads.read_timeline":
		if p.Thread == "" {
			return forbidden()
		}
	case "messages.read":
		if p.Thread == "" || p.Message == "" || len(p.Message) > 1024 || p.Offset < 0 {
			return forbidden()
		}
		args["message_id"], args["offset"] = p.Message, p.Offset
		messageScope = strings.Join([]string{device, project.ID, p.Thread, method, p.Message}, "\x00")
		if p.Cursor != "" {
			bound, valid := e.parse(messageScope, p.Cursor)
			if !valid || bound.After == "" || bound.Updated != int64(p.Offset) {
				return Reject("CURSOR_INVALID", "消息已变化，请重新读取")
			}
			args["cursor"] = bound.After
		}
	case "interactions.list", "interactions.respond":
		if !grant.Send || p.Thread == "" {
			return forbidden()
		}
		if method == "interactions.respond" {
			if !validInteractionResponse(p) {
				return Reject("BAD_REQUEST", "请选择有效操作并回答所有问题")
			}
			args["interaction_id"] = p.Interaction
			if p.Decision != "" {
				args["decision"] = p.Decision
			} else {
				args["answers"] = p.Answers
			}
		}
	case "turns.stop":
		if !grant.Send || p.Thread == "" {
			return forbidden()
		}
		if p.Turn == "" || len(p.Turn) > 160 {
			return Reject("BAD_REQUEST", "请指定正在执行的轮次")
		}
		args["turn_id"] = p.Turn

	case "models.list", "reasoning.list", "permissions.list":
		if p.Model != "" {
			args["model"] = p.Model
		}
	case "messages.queue":
		if p.Decision != "" || p.Thread == "" {
			return forbidden()
		}
		return success(map[string]any{"supports_queue": false, "items": []any{}})
	case "project.files.list", "project.files.read":
		if p.Thread == "" {
			return forbidden()
		}
		args["project_path"] = p.Path
		if method == "project.files.read" {
			if p.Offset < 0 || p.Offset > maxFile {
				return Reject("BAD_REQUEST", "文件读取偏移无效")
			}
			fileScope = strings.Join([]string{device, project.ID, p.Thread, method, p.Path}, "\x00")
			bound, valid := e.parse(fileScope, p.Cursor)
			if !valid || p.Cursor == "" && p.Offset != 0 ||
				p.Cursor != "" && (bound.After == "" || bound.Updated != int64(p.Offset)) {
				return Reject("CURSOR_INVALID", "文件路径已变化，请重新读取")
			}
			if p.Cursor != "" {
				args["cursor"] = bound.After
			}
			args["offset"] = p.Offset
		}
	case "threads.create", "messages.send":
		if (method == "threads.create" && (!grant.Create || p.Thread != "")) || (method == "messages.send" && (!grant.Send || p.Thread == "")) {
			return forbidden()
		}
		if !validCLIWrite(op, p) {
			return Reject("BAD_REQUEST", "内网 DSH CLI 暂仅支持发送文字")
		}
		payload, _ := json.Marshal(p)
		digest := Fingerprint(append([]byte(op.Method+"\n"), payload...))
		key := device + "/" + op.ID
		row, found := e.records[key]
		if found && (row.Backend != cliReceiptBackend || row.Project != project.ID || row.Digest != digest) {
			return Reject("REQUEST_CONFLICT", "请求编号已用于另一项操作")
		}
		if !found {
			row = record{Backend: cliReceiptBackend, Project: project.ID, Digest: digest, Method: op.Method,
				NativeRequest: Fingerprint([]byte(e.cursorKey + "\x00" + project.ID + "\x00" + key))[:32]}
			if len(e.records) >= 16000 || e.persist(key, row) != nil {
				return Reject("HOST_ERROR", "电脑无法保存内网请求路由")
			}
		}
		requestID = row.NativeRequest
		args["text"] = p.Text
		if p.Model != "" {
			args["model"] = p.Model
		}
		if p.Effort != "" {
			args["reasoning_effort"] = p.Effort
		}
		if p.Permission != "" {
			args["permission_mode"] = p.Permission
			args["permission_confirmed"] = p.PermissionConfirmed
		}
	case "requests.status":
		args["request_id"] = e.records[device+"/"+p.Request].NativeRequest
	default:
		return Reject("METHOD_NOT_SUPPORTED", "该内网 DSH CLI 服务不支持此操作")
	}
	if (method == "threads.create" || method == "messages.send") && requestID != "" {
		job, cancel := context.WithTimeout(context.WithoutCancel(ctx), 14*time.Second)
		defer cancel()
		ctx = job
	}
	reply, err := source.remoteDSH.Call(ctx, requestID, method, args)
	if err != nil {
		if requestID != "" {
			return success(Receipt{RequestID: op.ID, State: "uncertain", ThreadID: p.Thread})
		}
		return Reject("REMOTE_HOST_UNAVAILABLE", "无法连接内网 DSH CLI 服务")
	}
	if !reply.OK {
		return Reject(reply.Error.Code, "内网 DSH CLI 服务未完成请求")
	}
	if method == "project.files.read" {
		return e.bindCLIHarnessFile(fileScope, p.Offset, reply.Result)
	}
	if method == "messages.read" {
		return e.bindCLIHarnessMessage(messageScope, p, reply.Result)
	}
	return e.bindCLIHarness(project, grant, method, op, p, reply.Result)
}

func (e *Engine) bindCLIHarnessMessage(scope string, p params, value map[string]any) Result {
	invalid := Reject("REMOTE_HOST_ERROR", "内网 DSH CLI 返回了无效的消息分段")
	text, hasText := value["text"].(string)
	if !hasText {
		return invalid
	}
	next := value["next_offset"]
	cursor := value["next_cursor"]
	if next == nil {
		if cursor != nil {
			return invalid
		}
		return success(value)
	}
	end := p.Offset + len(text)
	if text == "" || next != float64(end) {
		return invalid
	}
	if cursor == nil && p.Cursor == "" {
		return success(value)
	}
	remoteCursor, ok := cursor.(string)
	if !ok || remoteCursor == "" || len(remoteCursor) > 2048 {
		return invalid
	}
	value["next_cursor"] = e.sign(scope, pageCursor{After: remoteCursor, Updated: int64(end)})
	return success(value)
}

// The DSH CLI file service uses a snapshot cursor and next_offset. A paired
// App uses a LAN cursor bound to its device and the requested file.
func (e *Engine) bindCLIHarnessFile(scope string, offset int, value map[string]any) Result {
	invalid := Reject("REMOTE_HOST_ERROR", "内网 DSH CLI 返回了无效的文件分段")
	size, hasSize := value["size"].(float64)
	chunk, hasData := value["data"].(string)
	if !hasSize || size < float64(offset) || size > maxFile || float64(int(size)) != size ||
		!hasData || len(chunk) > base64.StdEncoding.EncodedLen(fileChunk) {
		return invalid
	}
	data, err := base64.StdEncoding.Strict().DecodeString(chunk)
	if err != nil {
		return invalid
	}
	end := offset + len(data)
	if end > int(size) {
		return invalid
	}
	next := value["next_offset"]
	rawCursor := value["cursor"]
	if end < int(size) {
		nextOffset, valid := next.(float64)
		cursor, hasCursor := rawCursor.(string)
		if len(data) == 0 || !valid || nextOffset != float64(end) || !hasCursor || !requestID.MatchString(cursor) {
			return invalid
		}
		value["next_cursor"] = e.sign(scope, pageCursor{After: cursor, Updated: int64(end)})
	} else if next != nil || rawCursor != nil {
		return invalid
	}
	delete(value, "next_offset")
	delete(value, "cursor")
	value["offset"] = offset
	return success(value)
}

func validCLIWrite(op operation, p params) bool {
	return requestID.MatchString(op.ID) && strings.TrimSpace(p.Text) != "" && len(p.Attachments) == 0
}

func (e *Engine) bindCLIHarness(project Project, grant Grant, method string, op operation, p params, value map[string]any) Result {
	invalid := Reject("REMOTE_HOST_ERROR", "内网 DSH CLI 返回了无效的会话数据")
	bind := func(row map[string]any, key string) bool {
		id, _ := row[key].(string)
		if !validHarnessRoute(id) {
			return false
		}
		row[key] = e.cliHarnessPublicID(project.ID, id)
		delete(row, "chat_id")
		return true
	}
	if method == "remote.threads.list" {
		rows, ok := value["threads"].([]any)
		if !ok {
			return invalid
		}
		for _, raw := range rows {
			row, _ := raw.(map[string]any)
			if !bind(row, "id") {
				return invalid
			}
			if !grant.Send {
				row["can_send"] = false
			}
		}
		spaces := []map[string]string{}
		if grant.Create {
			spaces = append(spaces, map[string]string{"id": project.ID, "label": project.Label})
		}
		value["workspaces"] = spaces
	}
	if method == "threads.read" || method == "threads.read_progress" || method == "threads.read_timeline" {
		thread, _ := value["thread"].(map[string]any)
		if !bind(thread, "id") || thread["id"] != p.Thread {
			return invalid
		}
		if !grant.Send {
			thread["can_send"] = false
			delete(value, "interaction_count")
			delete(value, "execution")
		}
	}
	if method == "threads.create" || method == "messages.send" || method == "requests.status" {
		if id, _ := value["thread_id"].(string); id != "" && !bind(value, "thread_id") {
			return invalid
		}
		id := op.ID
		if method == "requests.status" {
			id = p.Request
		}
		value["request_id"] = id
	}
	return success(value)
}
