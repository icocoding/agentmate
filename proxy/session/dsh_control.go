package session

import (
	"slices"
	"time"

	"github.com/icocoding/agentmate/proxy/codex"
	"github.com/icocoding/agentmate/proxy/dsh"
)

type dshRun struct {
	project   string
	path      string
	turn      string
	started   time.Time
	stop      chan struct{}
	decisions chan dsh.PermissionDecision
	requests  []codex.Interaction
	stopping  bool
	context   *dsh.ContextUsage
}

func (e *Engine) trackDSHRun(project Project, thread, turn string) *dshRun {
	run := &dshRun{
		project: project.ID, path: project.Path, turn: turn, started: time.Now(),
		stop: make(chan struct{}), decisions: make(chan dsh.PermissionDecision, 8),
	}
	e.dshRunMu.Lock()
	defer e.dshRunMu.Unlock()
	if e.dshRuns == nil {
		e.dshRuns = make(map[string]*dshRun)
	}
	e.dshRuns[thread] = run
	return run
}

func (e *Engine) finishDSHRun(thread string, run *dshRun) {
	e.dshRunMu.Lock()
	defer e.dshRunMu.Unlock()
	if e.dshRuns[thread] == run {
		delete(e.dshRuns, thread)
	}
}

func (e *Engine) dshPromptControls(run *dshRun) *dsh.PromptControls {
	return &dsh.PromptControls{
		Stop: run.stop, Decisions: run.decisions,
		Publish: func(id, detail string) bool {
			e.dshRunMu.Lock()
			defer e.dshRunMu.Unlock()
			if run.stopping || len(run.requests) >= cap(run.decisions) {
				return false
			}
			run.requests = append(run.requests, codex.Interaction{
				ID: id, Kind: "permissions", OneShot: true, Reason: "DeepSeek Harness",
				Detail: detail, Options: []string{"accept", "decline"},
			})
			return true
		},
		Dismiss: func(id string) {
			e.dshRunMu.Lock()
			defer e.dshRunMu.Unlock()
			run.requests = slices.DeleteFunc(run.requests, func(request codex.Interaction) bool {
				return request.ID == id
			})
		},
		UpdateContext: func(usage *dsh.ContextUsage) {
			e.dshRunMu.Lock()
			defer e.dshRunMu.Unlock()
			run.context = usage
		},
	}
}

func (e *Engine) dshUsage(project Project, thread string, journal *dsh.SessionUsage) *dsh.SessionUsage {
	e.dshRunMu.Lock()
	defer e.dshRunMu.Unlock()
	run := e.dshRuns[thread]
	if !run.matches(project) || run.context == nil {
		return journal
	}
	usage := dsh.SessionUsage{}
	if journal != nil {
		usage = *journal
	}
	usage.Context = run.context
	return &usage
}

type dshExecution struct {
	Turn     string `json:"turn_id,omitempty"`
	Status   string `json:"status"`
	CanStop  bool   `json:"can_stop"`
	CanQueue bool   `json:"can_queue,omitempty"`
	CanSteer bool   `json:"can_steer,omitempty"`
}

func (e *Engine) dshExecution(project Project, thread string) (dshExecution, int, time.Time) {
	e.dshRunMu.Lock()
	defer e.dshRunMu.Unlock()
	run := e.dshRuns[thread]
	if !run.matches(project) {
		return dshExecution{}, 0, time.Time{}
	}
	status := "inProgress"
	if run.stopping {
		status = "stopRequested"
	}
	return dshExecution{Turn: run.turn, Status: status, CanStop: !run.stopping}, len(run.requests), run.started
}

func (run *dshRun) matches(project Project) bool {
	return run != nil && run.project == project.ID && run.path == project.Path
}

func (e *Engine) dshSessionMember(project Project, native string) bool {
	if native == "" {
		return false
	}
	workspace, err := e.dsh.Workspace(project.Path)
	return err == nil && !workspace.Archived[native] &&
		(workspace.SessionIDs[native] || len(e.pendingDSH(project, native)) != 0)
}

func (e *Engine) controlDSH(project Project, grant Grant, method string, p params) Result {
	if !grant.Send || !e.dshSessionMember(project, dshNative(project.ID, p.Thread)) {
		return forbidden()
	}
	e.dshRunMu.Lock()
	defer e.dshRunMu.Unlock()
	run := e.dshRuns[p.Thread]
	if method == "interactions.list" {
		requests := []codex.Interaction{}
		if run.matches(project) && !run.stopping {
			requests = append(requests, run.requests...)
		}
		return success(map[string]any{"interactions": requests})
	}
	if method == "turns.stop" {
		if !run.matches(project) {
			return Reject("TURN_HOST_NOT_READY", "请在正在执行此会话的电脑上停止")
		}
		if p.Turn != run.turn {
			return Reject("TURN_CHANGED", "当前执行轮次已变更")
		}
		if !run.stopping {
			run.stopping = true
			run.requests = nil
			close(run.stop)
		}
		return success(dshExecution{Turn: run.turn, Status: "stopRequested"})
	}
	if !validInteractionResponse(p) || (p.Decision != "accept" && p.Decision != "decline") {
		return Reject("BAD_REQUEST", "请选择有效的本次操作")
	}
	if run.matches(project) && !run.stopping {
		for i, request := range run.requests {
			if request.ID != p.Interaction {
				continue
			}
			select {
			case run.decisions <- dsh.PermissionDecision{ID: p.Interaction, Allow: p.Decision == "accept"}:
				run.requests = slices.Delete(run.requests, i, i+1)
				return success(map[string]string{"status": "submitted"})
			default:
				return Reject("HARNESS_UNAVAILABLE", "电脑暂时无法处理该授权")
			}
		}
	}
	return Reject("INTERACTION_GONE", "授权请求已结束")
}
