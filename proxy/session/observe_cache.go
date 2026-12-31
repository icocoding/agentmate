package session

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/icocoding/agentmate/proxy/dsh"
)

type observeCache struct {
	tasks   map[string]cachedObservedTask
	details map[string]cachedObservedDetail
}

type cachedObservedTask struct {
	stamp string
	task  ObservedTask
}

type cachedObservedDetail struct {
	stamp    string
	selected ObservedTask
	events   []ObservedEvent
}

func (e *Engine) observeSnapshot(ctx context.Context, projectID, threadID string) Observation {
	out := Observation{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Tasks:       []ObservedTask{},
		Receipts:    e.observeReceipts(),
	}
	_ = e.RefreshDesktopProjects(ctx)
	e.RefreshCLI(ctx)
	grants := e.observeGrants()
	projects := e.observeProjects(ctx, &grants)
	if len(projects) == 0 {
		out.Note = "当前没有可观察的项目。"
		e.observeCache = observeCache{}
		return out
	}
	if e.observeCache.tasks == nil {
		e.observeCache.tasks = map[string]cachedObservedTask{}
	}
	if e.observeCache.details == nil {
		e.observeCache.details = map[string]cachedObservedDetail{}
	}
	seen := map[string]bool{}
	live := map[string]bool{}
	for _, project := range projects {
		if ctx.Err() != nil {
			out.Incomplete = true
			break
		}
		rows, ok := e.observeProjectTasks(ctx, &grants, project)
		if !ok {
			out.Incomplete = true
			continue
		}
		for _, task := range rows {
			if task.ThreadID == "" || seen[task.ThreadID] {
				continue
			}
			seen[task.ThreadID] = true
			live[observeCacheKey(task.ProjectID, task.ThreadID)] = true
			out.Tasks = append(out.Tasks, task)
		}
	}
	for key := range e.observeCache.tasks {
		if !live[key] {
			delete(e.observeCache.tasks, key)
			delete(e.observeCache.details, key)
		}
	}
	sort.SliceStable(out.Tasks, func(i, j int) bool {
		if observeRank(out.Tasks[i].Status) != observeRank(out.Tasks[j].Status) {
			return observeRank(out.Tasks[i].Status) < observeRank(out.Tasks[j].Status)
		}
		return out.Tasks[i].UpdatedAt > out.Tasks[j].UpdatedAt
	})
	if len(out.Tasks) > 60 {
		out.Tasks = out.Tasks[:60]
		out.Incomplete = true
	}
	out.Counts = observeCounts(out.Tasks)
	if projectID == "" || threadID == "" {
		if focus := observeFocus(out.Tasks); focus != nil {
			projectID, threadID = focus.ProjectID, focus.ThreadID
		}
	}
	if projectID != "" && threadID != "" {
		out.Selected, out.Events = e.observeCachedDetail(ctx, &grants, out.Tasks, projectID, threadID)
	}
	e.observeCachedNow(ctx, &grants, out.Tasks, out.Selected, out.Events)
	if len(out.Tasks) == 0 && out.Note == "" {
		out.Note = "当前没有可观察的会话。"
	}
	return out
}

func (e *Engine) observeProjectTasks(ctx context.Context, grants *map[string]Grant, project Project) ([]ObservedTask, bool) {
	if project.Host == "dsh" && project.SourceID == "" && e.dshEnabled {
		return e.observeLocalDSH(ctx, project)
	}
	listed := e.observeCall(ctx, grants, "threads.list", params{Project: project.ID, Limit: 20})
	if !listed.OK {
		return nil, false
	}
	items := []ObservedTask{}
	for _, row := range observeRows(observePayload(listed.Value), "threads") {
		task := observeTask(project, row)
		if task.ThreadID == "" {
			continue
		}
		items = append(items, task)
	}
	return items, true
}

func (e *Engine) observeLocalDSH(ctx context.Context, project Project) ([]ObservedTask, bool) {
	created := e.pendingDSH(project, "")
	indexes, err := e.dsh.SessionIndexes(ctx, project.Path, created)
	if err != nil {
		return nil, false
	}
	sort.Slice(indexes, func(i, j int) bool {
		if indexes[i].Updated.Equal(indexes[j].Updated) {
			return indexes[i].ID < indexes[j].ID
		}
		return indexes[i].Updated.After(indexes[j].Updated)
	})
	if len(indexes) > 20 {
		indexes = indexes[:20]
	}
	items := make([]ObservedTask, 0, len(indexes))
	for _, index := range indexes {
		if ctx.Err() != nil {
			return items, false
		}
		thread := dshThread(project.ID, index.ID)
		stamp := e.observeDSHStamp(project, thread, index)
		key := observeCacheKey(project.ID, thread)
		if cached, ok := e.observeCache.tasks[key]; ok && cached.stamp == stamp {
			task := cached.task
			task.Project = project.Label
			items = append(items, task)
			continue
		}
		row, err := e.dsh.ReadSession(ctx, project.Path, index.ID, created, false)
		if err != nil {
			continue
		}
		execution, approvals, _ := e.dshExecution(project, thread)
		task := observeTask(project, dshSummary(project, row, true, execution, dshApprovals(row, approvals)))
		e.observeCache.tasks[key] = cachedObservedTask{stamp: stamp, task: task}
		delete(e.observeCache.details, key)
		items = append(items, task)
	}
	return items, true
}

func (e *Engine) observeCachedDetail(ctx context.Context, grants *map[string]Grant, tasks []ObservedTask, projectID, threadID string) (*ObservedTask, []ObservedEvent) {
	key := observeCacheKey(projectID, threadID)
	stamp := e.observeDetailStamp(projectID, threadID)
	if cached, ok := e.observeCache.details[key]; ok && stamp != "" && cached.stamp == stamp {
		selected := cached.selected
		return &selected, cached.events
	}
	selected, events := e.observeDetail(ctx, grants, tasks, projectID, threadID)
	if selected != nil && stamp != "" {
		e.observeCache.details[key] = cachedObservedDetail{stamp: stamp, selected: *selected, events: events}
	}
	return selected, events
}

func (e *Engine) observeCachedNow(ctx context.Context, grants *map[string]Grant, tasks []ObservedTask, selected *ObservedTask, events []ObservedEvent) {
	if selected != nil {
		if now := observeNowText(events); now != "" {
			for i := range tasks {
				if tasks[i].ProjectID == selected.ProjectID && tasks[i].ThreadID == selected.ThreadID {
					tasks[i].Now = now
					e.storeObservedNow(tasks[i])
					break
				}
			}
		}
	}
	fetched := 0
	for i := range tasks {
		if ctx.Err() != nil || fetched >= 8 {
			return
		}
		switch tasks[i].Status {
		case "approval", "input", "error", "running", "desktop":
		default:
			continue
		}
		key := observeCacheKey(tasks[i].ProjectID, tasks[i].ThreadID)
		stamp := e.observeDetailStamp(tasks[i].ProjectID, tasks[i].ThreadID)
		if cached, ok := e.observeCache.details[key]; ok && stamp != "" && cached.stamp == stamp {
			if now := observeNowText(cached.events); now != "" {
				tasks[i].Now = now
				e.storeObservedNow(tasks[i])
			}
			continue
		}
		if cached, ok := e.observeCache.tasks[key]; ok && stamp != "" && cached.stamp == stamp && cached.task.Now != "" {
			tasks[i].Now = cached.task.Now
			continue
		}
		detailSelected, detail := e.observeDetail(ctx, grants, tasks, tasks[i].ProjectID, tasks[i].ThreadID)
		tasks[i].Now = observeNowText(detail)
		e.storeObservedNow(tasks[i])
		if detailSelected != nil && stamp != "" {
			e.observeCache.details[key] = cachedObservedDetail{stamp: stamp, selected: *detailSelected, events: detail}
		}
		fetched++
	}
}

func (e *Engine) storeObservedNow(task ObservedTask) {
	key := observeCacheKey(task.ProjectID, task.ThreadID)
	cached, ok := e.observeCache.tasks[key]
	if !ok {
		return
	}
	cached.task.Now = task.Now
	e.observeCache.tasks[key] = cached
}

func (e *Engine) observeDSHStamp(project Project, thread string, index dsh.SessionIndex) string {
	execution, approvals, _ := e.dshExecution(project, thread)
	return fmt.Sprintf("%d:%d:%t:%s:%d", index.Updated.UnixNano(), index.Size, index.Busy, execution.Turn, approvals)
}

func (e *Engine) observeDetailStamp(projectID, threadID string) string {
	if cached, ok := e.observeCache.tasks[observeCacheKey(projectID, threadID)]; ok {
		return cached.stamp
	}
	project, ok := e.project(projectID)
	if !ok || project.Host != "dsh" || project.SourceID != "" {
		return ""
	}
	native := dshNative(projectID, threadID)
	indexes, err := e.dsh.SessionIndexes(context.Background(), project.Path, e.pendingDSH(project, native))
	if err != nil {
		return ""
	}
	for _, index := range indexes {
		if index.ID == native {
			return e.observeDSHStamp(project, threadID, index)
		}
	}
	return ""
}

func observeCacheKey(projectID, threadID string) string {
	return projectID + "\x00" + threadID
}
