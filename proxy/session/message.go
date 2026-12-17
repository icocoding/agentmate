package session

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/icocoding/agentmate/proxy/codex"
)

const textChunkBytes = 24 << 10
const maxMessageBytes = 512 << 10

func (e *Engine) readMessage(ctx context.Context, device string, grants *map[string]Grant, p params) Result {
	grant := e.readGrant(ctx, grants, p)
	if !grant.Read || grant.Project != p.Project || !e.grant(grants, p.Project, true).Read {
		return forbidden()
	}
	turn, item, ok := strings.Cut(p.Message, "/")
	if !ok || turn == "" || item == "" || len(p.Message) > 1024 || p.Offset < 0 {
		return Reject("BAD_REQUEST", "消息编号或偏移无效")
	}
	thread, permission := e.authorizedThread(ctx, grant)
	if !permission.OK {
		return permission
	}
	missing := Reject("MESSAGE_NOT_FOUND", "此会话未找到该消息")
	entries, err := codex.ReadItems(ctx, e.host.Call, thread.ID, turn, []string{item})
	if errors.Is(err, codex.ErrItemsNotFound) {
		return missing
	}
	if err != nil {
		return hostFailure(err)
	}
	role, text, _ := messageContent(entries[item])
	if role == "" {
		return missing
	}
	return e.messageTextChunk(device, p, text)
}

func (e *Engine) messageTextChunk(device string, p params, text string) Result {
	if len(text) > maxMessageBytes {
		return Reject("MESSAGE_UNAVAILABLE", "消息超出可预览长度")
	}
	return e.scopedTextChunk(device, p, text, "message")
}

func (e *Engine) scopedTextChunk(device string, p params, text, purpose string) Result {
	if p.Offset < 0 || p.Offset > len(text) || (p.Offset < len(text) && !utf8.RuneStart(text[p.Offset])) {
		return Reject("BAD_REQUEST", "消息偏移不在文字边界")
	}
	scope := device + "/" + purpose + "/" + p.Project + "/" + p.Thread + "/" + p.Message
	digest := Fingerprint([]byte(text))
	bound, valid := e.parse(scope, p.Cursor)
	if !valid || (p.Cursor == "" && p.Offset != 0) || (p.Cursor != "" && (bound.After != digest || bound.Updated != int64(p.Offset))) {
		return Reject("CURSOR_INVALID", "消息已变化，请重新读取")
	}
	end := min(len(text), p.Offset+textChunkBytes)
	for end < len(text) && !utf8.RuneStart(text[end]) {
		end--
	}
	out := map[string]any{"text": text[p.Offset:end]}
	if end < len(text) {
		out["next_offset"] = end
		out["next_cursor"] = e.sign(scope, pageCursor{After: digest, Updated: int64(end)})
	}
	return success(out)
}
