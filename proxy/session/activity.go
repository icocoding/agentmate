package session

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/icocoding/agentmate/proxy/codex"
)

func addActivityTiming(row map[string]any, entry codex.Entry) {
	at := entry.CompletedAt
	if at == nil {
		at = entry.StartedAt
	}
	if at != nil && *at >= 0 {
		row["timestamp_ms"] = *at
	}
	if entry.TurnDuration != nil && *entry.TurnDuration >= 0 {
		row["turn_duration_ms"] = *entry.TurnDuration
	}
}

func timelineRow(cwd string, entry codex.Entry, summary bool) map[string]any {
	if entry.TurnID == "" || entry.Item.ID == "" {
		return nil
	}
	row := map[string]any{
		"id": entry.TurnID + "/" + entry.Item.ID, "turn_id": entry.TurnID,
		"role": "activity", "text": "",
	}
	switch entry.Item.Type {
	case "fileChange":
		change := entry.Item.ChangedFiles(cwd, summary)
		if change == nil {
			return nil
		}
		row["file_change"] = change
	case "reasoning", "commandExecution", "webSearch", "mcpToolCall", "dynamicToolCall", "imageView":
		activity := entry.Item.Timeline(summary, entry.StartedAt, entry.CompletedAt)
		if activity == nil {
			return nil
		}
		row["activity"] = activity
	default:
		return nil
	}
	addActivityTiming(row, entry)
	return row
}

// A separate App Server reports notLoaded even while Desktop owns the writer.
// Only a confirmed native turn can refine that status.
func applyDesktopTurn(summary map[string]any, turn codex.TurnState) {
	if turn.ID == "" {
		return
	}
	switch turn.Status {
	case "completed":
		summary["run_status"] = "idle"
	case "inProgress":
		summary["run_status"] = "running"
	case "interrupted", "failed":
		summary["run_status"] = turn.Status
	}
}

func (e *Engine) fillTurnDurations(ctx context.Context, thread string, rows []map[string]any) codex.TurnState {
	var recent struct {
		Data []codex.TurnState
	}
	if err := e.host.Call(ctx, "thread/turns/list", map[string]any{
		"threadId": thread, "limit": 20, "sortDirection": "desc", "itemsView": "notLoaded",
	}, &recent); err != nil {
		return codex.TurnState{}
	}
	durations := make(map[string]int64, len(recent.Data))
	for _, turn := range recent.Data {
		if turn.Duration != nil && *turn.Duration >= 0 {
			durations[turn.ID] = *turn.Duration
		}
	}
	for _, row := range rows {
		if id, ok := row["turn_id"].(string); ok {
			if duration, ok := durations[id]; ok {
				row["turn_duration_ms"] = duration
			}
		}
	}
	if len(recent.Data) == 0 {
		return codex.TurnState{}
	}
	return recent.Data[0]
}

func (e *Engine) activity(ctx context.Context, device string, grants *map[string]Grant, p params, method string) Result {
	grant := e.readGrant(ctx, grants, p)
	if !grant.Read || grant.Project != p.Project || !e.grant(grants, p.Project, true).Read {
		return forbidden()
	}
	keys := p.Messages
	if method == "activity.read" {
		if p.Offset < 0 || (p.Section != "command" && p.Section != "output") {
			return Reject("BAD_REQUEST", "请指定命令记录和内容区域")
		}
		keys = []string{p.Message}
	}
	if len(keys) == 0 || len(keys) > 8 {
		return Reject("BAD_REQUEST", "请指定 1 到 8 条进度记录")
	}
	var turn string
	ids := make([]string, 0, len(keys))
	for _, key := range keys {
		t, id, ok := strings.Cut(key, "/")
		if !ok || t == "" || id == "" || len(key) > 1024 ||
			(turn != "" && t != turn) || slices.Contains(ids, id) {
			return Reject("BAD_REQUEST", "进度记录必须来自同一轮次")
		}
		turn = t
		ids = append(ids, id)
	}
	thread, authorized := e.authorizedThread(ctx, grant)
	if !authorized.OK {
		return authorized
	}
	entries, err := codex.ReadItems(ctx, e.host.Call, thread.ID, turn, ids)
	if errors.Is(err, codex.ErrItemsNotFound) {
		return Reject("MESSAGE_NOT_FOUND", "此会话未找到该进度记录")
	}
	if err != nil {
		return hostFailure(err)
	}
	if method == "activity.read" {
		item := entries[ids[0]].Item
		if item.Type != "commandExecution" || !codex.SettledActivity(item.Status) {
			return Reject("MESSAGE_NOT_FOUND", "此会话未找到该命令记录")
		}
		content := item.Command
		if p.Section == "output" {
			content = codex.DisplayOutput(item.Output)
		}
		result := e.scopedTextChunk(device, p, content, "activity/"+p.Section)
		if result.OK && item.ExitCode != nil {
			result.Value.(map[string]any)["exit_code"] = *item.ExitCode
		}
		return result
	}
	rows := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		row := timelineRow(thread.CWD, entries[id], false)
		if row == nil {
			return Reject("MESSAGE_NOT_FOUND", "此会话未找到该进度记录")
		}
		rows = append(rows, row)
	}
	return success(map[string]any{"items": rows})
}
