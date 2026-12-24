package session

import (
	"context"

	"github.com/icocoding/agentmate/proxy/dsh"
)

func (e *Engine) sendDSHDesktop(ctx context.Context, key string, row record, session dsh.Session, p params) Result {
	if p.Turn != "" && p.Turn != session.OpenTurn {
		return Reject("TURN_CHANGED", "DSH Desktop 的执行轮次已变更")
	}
	grant, origin, err := dsh.LoadDesktopRemote(e.state.Path)
	if err != nil {
		if p.Turn != "" || session.OpenTurn != "" {
			return Reject("HARNESS_DESKTOP_PAIRING_REQUIRED", "请先将本机 Agma Proxy 与 DSH Desktop 配对")
		}
		return dshError(dsh.ErrBusy)
	}
	if p.Model != "" || p.Effort != "" {
		return Reject("HARNESS_DESKTOP_SETTINGS", "继续桌面会话时请沿用该会话的模型和强度设置")
	}
	if p.Permission != "" {
		if p.Permission == "danger-full-access" && !p.PermissionConfirmed {
			return Reject("PERMISSION_CONFIRM", "请先确认 DSH 完全访问权限")
		}
		current, err := dsh.SetDesktopPermission(ctx, e.state.Path, session.ID, p.Permission)
		if err != nil || current != p.Permission {
			return Reject("PERMISSION_UNAVAILABLE", "DSH Desktop 未能切换所选权限")
		}
	}
	row.DesktopRemote = true
	row.Turn = p.Turn
	if e.persist(key, row) != nil {
		return Reject("HOST_ERROR", "无法保存 DSH Desktop 消息的发送状态")
	}
	mode := "queue"
	if p.Turn != "" {
		mode = "steer"
	}
	state, errorCode := dsh.SubmitDesktopPrompt(ctx, e.state.Path, origin, grant, row.NativeRequest, session.ID, p.Text, mode)
	row.Receipt.State = state
	if errorCode != "" {
		row.Receipt.Error = &Failure{Code: errorCode, Message: "DSH Desktop 未接收消息"}
	}
	if e.persist(key, row) != nil {
		return success(e.records[key].Receipt)
	}
	return success(row.Receipt)
}

func (e *Engine) recoverDSHDesktop(key string, row record, session dsh.Session) Result {
	switch row.Receipt.State {
	case "uncertain", "queued", "steered":
		for _, message := range session.Messages {
			if message.Role == "user" && message.RequestID == row.NativeRequest {
				row.Receipt.State = "submitted"
				if e.persist(key, row) != nil {
					return success(e.records[key].Receipt)
				}
				break
			}
		}
	}
	return success(row.Receipt)
}
