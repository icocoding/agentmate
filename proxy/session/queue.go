package session

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/icocoding/agentmate/proxy/codex"
)

var errTurnChanged = errors.New("active native turn changed")

func (e *Engine) steer(ctx context.Context, native codex.Thread, target, request string, input []map[string]any) (string, error) {
	if native.Status.Type != "active" || target == "" {
		return "", errTurnChanged
	}
	active, err := codex.LatestActiveTurn(ctx, e.host.Call, native.ID)
	if err != nil {
		if codex.UnknownOutcome(err) {
			err = codex.ErrOffline
		}
		return "", err
	}
	if active != target {
		return "", errTurnChanged
	}
	return codex.Steer(ctx, e.host.Call, native.ID, target, request, input)
}

type queueRow struct {
	RequestID   string   `json:"request_id"`
	Text        string   `json:"text"`
	CanEdit     bool     `json:"can_edit"`
	Files       []string `json:"files,omitempty"`
	DesktopTurn string   `json:"desktop_steer_turn,omitempty"`
}

func (e *Engine) manageQueue(ctx context.Context, device string, grants *map[string]Grant, p params) Result {
	t := e.readGrant(ctx, grants, p)
	if !t.Send || t.Project != p.Project || !e.grant(grants, p.Project, true).Send {
		return forbidden()
	}
	thread, result := e.authorizedThread(ctx, t)
	if !result.OK {
		return result
	}
	active := ""
	if thread.Status.Type == "active" {
		active, _ = codex.LatestActiveTurn(ctx, e.host.Call, thread.ID)
	}
	if p.Decision != "" && p.Decision != "edit" && p.Decision != "withdraw" && p.Decision != "steer" {
		return Reject("BAD_REQUEST", "排队消息操作无效")
	}
	key := device + "/" + p.Request
	row, exists := e.records[key]
	if p.Request != "" && (!exists || row.Receipt.ThreadID != thread.ID || row.Project != p.Project) {
		return Reject("REQUEST_NOT_FOUND", "本设备没有该排队消息")
	}
	if p.Decision != "" && p.Request == "" {
		return Reject("BAD_REQUEST", "请选择要操作的排队消息")
	}
	if p.Decision == "steer" && (p.Turn == "" || len(p.Turn) > 128 || p.Text != "") {
		return Reject("BAD_REQUEST", "请指定当前引导轮次")
	}
	if row.DesktopSteerTurn != "" {
		if p.Decision == "steer" && p.Turn != row.DesktopSteerTurn {
			return Reject("TURN_CHANGED", "排队消息已有引导轮次")
		}
		reply := e.resolveDesktopQueue(ctx, key, row)
		if reply.OK && (p.Decision == "edit" || p.Decision == "withdraw") {
			return Reject("QUEUE_MESSAGE_MOVED", "消息已引导到原轮次")
		}
		return reply
	}
	if p.Decision == "withdraw" && row.Receipt.State == "withdrawn" {
		return success(row.Receipt)
	}
	if p.Turn != "" && p.Decision != "steer" && (p.Decision != "withdraw" || p.Turn != active) {
		return Reject("TURN_CHANGED", "执行轮次已变化，原消息仍在队列")
	}
	owned := map[string]string{}
	for ledgerKey, record := range e.records {
		if record.Receipt.ThreadID == thread.ID && record.Project == p.Project &&
			strings.HasPrefix(ledgerKey, device+"/") &&
			(record.Receipt.State == "queued" || record.Receipt.State == "uncertain") {
			owned[record.NativeRequest] = record.Receipt.RequestID
		}
	}
	items := []queueRow{}
	var desktopTurn *string
	cursor := ""
	for range 8 {
		page, err := codex.ReadQueue(ctx, e.host.Call, thread.ID, cursor)
		if err != nil || page.Data == nil {
			if len(items) == 0 && p.Request == "" && codex.Unsupported(err) {
				return success(map[string]any{"items": items, "active_turn": active, "can_stop": active != "", "supports_queue": false})
			}
			return Reject("QUEUE_ACTION_UNAVAILABLE", "当前 Codex 无法读取待执行队列")
		}
		for _, item := range page.Data {
			request := owned[item.ClientID]
			if request == "" || item.ID == "" {
				continue
			}
			text, editable := item.Text()
			editable = editable && len(text) <= MaxMessageTextBytes && !strings.Contains(text, "手机附件（项目路径）")
			if p.Request != "" && p.Request == request {
				if p.Decision == "steer" {
					if thread.Status.Type == "active" {
						if active != p.Turn {
							return Reject("TURN_CHANGED", "执行轮次已变化，原消息仍在队列")
						}
						row.DesktopSteerTurn, row.SteerQueueID = p.Turn, item.ID
						if err := e.persist(key, row); err != nil {
							return Reject("HOST_ERROR", "无法保存引导请求")
						}
						if err := codex.SteerQueued(ctx, e.host.Call, thread.ID, p.Turn, item); err != nil {
							if codex.UnknownOutcome(err) {
								return desktopQueuePending()
							}
							row.DesktopSteerTurn, row.SteerQueueID = "", ""
							if saveErr := e.persist(key, row); saveErr != nil {
								return desktopQueuePending()
							}
							return hostFailure(err)
						}
						return e.confirmQueueSteer(ctx, key, row)
					}
					return e.steerDesktopQueued(ctx, key, row, thread, p.Turn, item.PreviewText())
				}
				return e.changeQueue(ctx, key, row, p, item, text, editable)
			}
			var content []codex.Content
			var parts []string
			for _, raw := range item.Input {
				var part codex.Content
				if json.Unmarshal(raw, &part) != nil {
					continue
				}
				content = append(content, part)
				if part.Type == "text" {
					parts = append(parts, part.Text)
				}
			}
			shown, attachments := messageAttachments(codex.Entry{Item: codex.Item{Content: content}}, strings.Join(parts, "\n"))
			var files []string
			for _, entry := range attachments {
				files = append(files, entry["name"])
			}
			row := queueRow{RequestID: request, Text: clip(shown, MaxMessageTextBytes), CanEdit: editable, Files: files}
			if strings.TrimSpace(item.PreviewText()) != "" && e.desktopQueue != nil && thread.Status.Type == "notLoaded" && thread.Originator == "Codex Desktop" {
				if desktopTurn == nil {
					status, turn := e.desktopQueue(ctx, thread, "", "")
					if status != "active" {
						turn = ""
					}
					desktopTurn = &turn
				}
				row.DesktopTurn = *desktopTurn
			}
			items = append(items, row)
		}
		if page.Next == "" || page.Next == cursor {
			break
		}
		cursor = page.Next
	}
	if p.Request != "" {
		return Reject("QUEUE_MESSAGE_MOVED", "消息已离开待执行队列")
	}
	return success(map[string]any{"items": items, "active_turn": active, "can_stop": active != "", "supports_queue": true})
}

func (e *Engine) changeQueue(ctx context.Context, key string, row record, p params, item codex.QueueEntry, text string, editable bool) Result {
	parameters := map[string]any{"threadId": row.Receipt.ThreadID, "queuedSubmissionId": item.ID}
	switch p.Decision {
	case "edit":
		if !editable || strings.TrimSpace(p.Text) == "" {
			return Reject("BAD_REQUEST", "请输入待执行的文字消息")
		}
		parameters["input"] = codex.TextInput(row.Receipt.ThreadID, row.NativeRequest, p.Text)["input"]
		var response struct{ QueuedSubmission codex.QueueEntry }
		if err := e.host.Call(ctx, "thread/queue/update", parameters, &response); err != nil {
			return hostFailure(err)
		}
		updated, ok := response.QueuedSubmission.Text()
		if response.QueuedSubmission.ID != item.ID || response.QueuedSubmission.ClientID != row.NativeRequest || !ok || updated != p.Text {
			return Reject("QUEUE_ACTION_UNAVAILABLE", "无法核实排队消息的修改结果")
		}
		text = updated
	case "withdraw":
		var response struct{ Deleted bool }
		if err := e.host.Call(ctx, "thread/queue/delete", parameters, &response); err != nil {
			return hostFailure(err)
		}
		if !response.Deleted {
			return Reject("QUEUE_MESSAGE_MOVED", "消息已离开待执行队列")
		}
		row.Receipt.State = "withdrawn"
		if err := e.persist(key, row); err != nil {
			return Reject("HOST_ERROR", "已撤回队列消息，但回执暂无法保存")
		}
		return success(row.Receipt)
	}
	return success(queueRow{RequestID: p.Request, Text: clip(text, MaxMessageTextBytes), CanEdit: editable})
}
