package session

import (
	"context"

	"github.com/icocoding/agentmate/proxy/codex"
)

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
