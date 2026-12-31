package session

import (
	"context"
	"strings"
	"time"

	"github.com/icocoding/agentmate/proxy/codex"
)

func (e *Engine) steerDesktopQueued(ctx context.Context, key string, row record, thread codex.Thread, turn, text string) Result {
	if strings.TrimSpace(text) == "" || e.desktopQueue == nil || thread.Status.Type != "notLoaded" || thread.Originator != "Codex Desktop" {
		return Reject("QUEUE_STEER_UNAVAILABLE", "当前连接无法引导这条排队消息")
	}
	row.DesktopSteerTurn = turn
	if err := e.persist(key, row); err != nil {
		return Reject("HOST_ERROR", "无法保存引导请求")
	}
	status, _ := e.desktopQueue(ctx, thread, turn, text)
	switch status {
	case "changed", "inactive", "unavailable":
		row.DesktopSteerTurn = ""
		if err := e.persist(key, row); err != nil {
			return Reject("HOST_ERROR", "无法保存引导状态")
		}
		if status == "unavailable" {
			return Reject("QUEUE_STEER_UNAVAILABLE", "桌面无法核对并操作这条排队消息")
		}
		return Reject("TURN_CHANGED", "执行轮次已变化，原消息仍在队列")
	}
	for range 10 {
		reply := e.resolveDesktopQueue(ctx, key, row)
		if reply.OK || reply.Error.Code != "QUEUE_STEER_PENDING" {
			return reply
		}
		select {
		case <-ctx.Done():
			return reply
		case <-time.After(250 * time.Millisecond):
		}
	}
	return desktopQueuePending()
}

func desktopQueuePending() Result {
	return Reject("QUEUE_STEER_PENDING", "正在核对桌面原轮次收到的消息")
}

func (e *Engine) resolveDesktopQueue(ctx context.Context, key string, row record) Result {
	if row.Receipt.State == "steered" {
		return success(row.Receipt)
	}
	cursor := ""
	for range 4 {
		page, err := codex.History(ctx, e.host.Call, row.Receipt.ThreadID, cursor, 28)
		if err != nil {
			return desktopQueuePending()
		}
		for _, entry := range page.Data {
			if entry.Item.Type != "userMessage" || entry.Item.UserRequestID() != row.NativeRequest {
				continue
			}
			if entry.TurnID != row.DesktopSteerTurn {
				// The native queue ran this submission in another turn.
				row.DesktopSteerTurn, row.SteerQueueID = "", ""
				row.Receipt.State = "submitted"
				if err := e.persist(key, row); err != nil {
					return desktopQueuePending()
				}
				return Reject("QUEUE_MESSAGE_MOVED", "消息已进入另一轮执行")
			}
			return e.confirmQueueSteer(ctx, key, row)
		}
		if page.Next == "" || page.Next == cursor {
			break
		}
		cursor = page.Next
	}
	return desktopQueuePending()
}

func (e *Engine) confirmQueueSteer(ctx context.Context, key string, row record) Result {
	if row.SteerQueueID != "" {
		if err := codex.RemoveSteeredQueueEntry(ctx, e.host.Call, row.Receipt.ThreadID, row.SteerQueueID); err != nil {
			return desktopQueuePending()
		}
		row.SteerQueueID = ""
	}
	row.Receipt.State, row.Receipt.Error = "steered", nil
	row.Turn = row.DesktopSteerTurn
	if err := e.persist(key, row); err != nil {
		return desktopQueuePending()
	}
	return success(row.Receipt)
}
