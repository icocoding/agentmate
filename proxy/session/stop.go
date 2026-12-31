package session

import (
	"context"
	"errors"

	"github.com/icocoding/agentmate/proxy/codex"
)

func (e *Engine) leaveThread(ctx context.Context, grants *map[string]Grant, p params, method string) Result {
	if p.Project == "" || p.Project == unassigned || p.Thread == "" || !e.grant(grants, p.Project, true).Send {
		return forbidden()
	}
	permission := e.readGrant(ctx, grants, p)
	if !permission.Send || permission.Project != p.Project {
		return forbidden()
	}
	thread, result := e.authorizedThread(ctx, permission)
	if !result.OK {
		return result
	}
	if method == "threads.desktop_status" {
		return success(map[string]string{"status": e.desktopHandoffs.Status(thread.ID)})
	}
	var err error
	if method == "threads.open_desktop" {
		err = e.host.OpenDesktop(ctx, &e.desktopHandoffs, thread)
	} else {
		err = e.host.LeaveThread(ctx, thread)
	}
	if err != nil {
		if errors.Is(err, codex.ErrDesktopUnavailable) {
			return Reject("DESKTOP_UNAVAILABLE", "此会话无法在本机 Codex Desktop 打开")
		}
		if errors.Is(err, codex.ErrLeaveBusy) {
			return Reject("THREAD_BUSY", "请等当前执行和排队消息结束后再离开会话")
		}
		if codex.Unsupported(err) {
			return Reject("LEAVE_UNSUPPORTED", "当前 Codex 版本不支持离开会话")
		}
		return hostFailure(err)
	}
	if method == "threads.open_desktop" {
		return success(map[string]string{"status": e.desktopHandoffs.Status(thread.ID)})
	}
	return success(map[string]string{"status": "left"})
}

func (e *Engine) stopTurn(ctx context.Context, grants *map[string]Grant, p params) Result {
	if p.Project == "" || p.Thread == "" || p.Turn == "" || len(p.Turn) > 160 {
		return Reject("BAD_REQUEST", "请指定正在执行的轮次")
	}
	permission := e.readGrant(ctx, grants, p)
	if !permission.Send || permission.Project != p.Project || !e.grant(grants, p.Project, true).Send {
		return forbidden()
	}
	thread, result := e.authorizedThread(ctx, permission)
	if !result.OK {
		return result
	}
	turn, err := codex.LatestTurn(ctx, e.host.Call, thread.ID)
	if err != nil {
		return hostFailure(err)
	}
	if turn.ID != p.Turn || turn.Status == "" {
		return Reject("TURN_CHANGED", "当前执行轮次已变更")
	}
	response := func(status string) Result {
		return success(map[string]string{"turn_id": turn.ID, "status": status})
	}
	if turn.Status != "inProgress" {
		return response(turn.Status)
	}
	if thread.Status.Type != "active" {
		return Reject("TURN_HOST_NOT_READY", "请在正在执行此会话的电脑上停止")
	}
	if err := codex.Interrupt(ctx, e.host.Call, thread.ID, turn.ID); err != nil {
		latest, readErr := codex.LatestTurn(ctx, e.host.Call, thread.ID)
		if readErr == nil && latest.ID == turn.ID && latest.Status != "" && latest.Status != "inProgress" {
			return response(latest.Status)
		}
		return hostFailure(err)
	}
	return response("stopRequested")
}
