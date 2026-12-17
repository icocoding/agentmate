package session

import (
	"context"

	"github.com/icocoding/agentmate/proxy/codex"
)

func (e *Engine) interaction(ctx context.Context, permissions *map[string]Grant, p params, method string) Result {
	grant := e.readGrant(ctx, permissions, p)
	if p.Project == "" || p.Thread == "" || !grant.Read || !grant.Send ||
		grant.Project != p.Project || !e.grant(permissions, p.Project, true).Send {
		return forbidden()
	}
	thread, result := e.authorizedThread(ctx, grant)
	if !result.OK {
		return result
	}
	if method == "interactions.list" {
		return success(map[string]any{"interactions": e.host.PendingInteractions(ctx, thread)})
	}
	if !validInteractionResponse(p) {
		return Reject("BAD_REQUEST", "请选择有效操作并回答所有问题")
	}
	switch err := e.host.RespondInteraction(ctx, thread.ID, p.Interaction, p.Decision, p.Answers); err {
	case nil:
		return success(map[string]string{"status": "submitted"})
	case codex.ErrInteractionGone:
		return Reject("INTERACTION_GONE", "该请求已结束，请刷新会话")
	case codex.ErrInteractionInvalid:
		return Reject("BAD_REQUEST", "请选择有效操作并回答所有问题")
	default:
		return hostFailure(err)
	}
}

func validInteractionResponse(p params) bool {
	return p.Interaction != "" && len(p.Interaction) <= 96 && (p.Decision != "") != (len(p.Answers) > 0)
}
