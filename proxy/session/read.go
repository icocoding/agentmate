package session

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/icocoding/agentmate/proxy/codex"
)

func limit(value, fallback int) int {
	if value == 0 {
		return fallback
	}
	return min(value, fallback)
}

type pageCursor struct {
	After   string `json:"after"`
	Updated int64  `json:"updated,omitempty"`
}

func (e *Engine) sign(scope string, cursor pageCursor) string {
	data, _ := json.Marshal(cursor)
	mac := hmac.New(sha256.New, []byte(e.cursorKey))
	mac.Write([]byte(scope + "\n"))
	mac.Write(data)
	return base64.RawURLEncoding.EncodeToString(append(mac.Sum(nil), data...))
}

func (e *Engine) parse(scope, value string) (pageCursor, bool) {
	var cursor pageCursor
	if value == "" {
		return cursor, true
	}
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(data) <= sha256.Size || len(data) > 4096 {
		return cursor, false
	}
	if json.Unmarshal(data[sha256.Size:], &cursor) != nil {
		return cursor, false
	}
	return cursor, hmac.Equal([]byte(e.sign(scope, cursor)), []byte(value))
}

func (e *Engine) listProjects(device string, grants *map[string]Grant, v2 bool, p params) Result {
	scope := device + "/projects"
	cursor, ok := e.parse(scope, p.Cursor)
	if !ok {
		return Reject("BAD_REQUEST", "项目分页无效")
	}
	rows := []map[string]any{}
	ps := e.Projects()
	for _, t := range e.threads {
		if t.Project == unassigned && t.Read {
			ps = append(ps, Project{ID: unassigned, Label: "未归项目的会话"})
			break
		}
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].ID < ps[j].ID })
	response := map[string]any{}
	prior := ""
	for _, pr := range ps {
		g := e.grant(grants, pr.ID, v2)
		if !g.Read || pr.ID <= cursor.After {
			continue
		}
		if pr.Host == "dsh" && !pr.Native.Remote {
			if _, err := e.dsh.Workspace(pr.Path); err != nil {
				continue
			}
			if _, err := e.dsh.Registration(); err != nil {
				g.Create = false
			}
		}
		if len(rows) == limit(p.Limit, 80) {
			response["next_cursor"] = e.sign(scope, pageCursor{After: prior})
			break
		}
		row := map[string]any{"id": pr.ID, "label": e.ProjectLabel(pr), "section": pr.Section, "can_create": g.Create, "can_send": g.Send, "host": pr.Host}
		if g.Create && pr.Host != "dsh" && !pr.Native.Remote && e.desktopQueue != nil && runtime.GOOS == "darwin" {
			row["desktop_execution"] = true
		}
		if pr.SourceID != "" {
			row["source_id"] = pr.SourceID
		}
		rows = append(rows, row)
		prior = pr.ID
	}
	response["projects"] = rows
	return success(response)
}

func summary(thread codex.Thread, canSend bool) map[string]any {
	title := strings.TrimSpace(thread.Name)
	if title == "" {
		title = strings.TrimSpace(thread.Preview)
	}
	if title == "" {
		title = "新会话"
	}
	return map[string]any{"id": thread.ID, "title": clip(title, 250), "updated_at": time.Unix(thread.UpdatedAt, 0).UTC().Format(time.RFC3339),
		"can_send": canSend, "run_status": codex.RunStatus(thread.Status), "unread": thread.Unread,
		"model": codex.ModelID(thread.Model), "reasoning_effort": codex.ModelID(thread.ReasoningEffort)}
}

func (e *Engine) listThreads(ctx context.Context, device string, grants *map[string]Grant, v2 bool, p params) Result {
	g := e.grant(grants, p.Project, v2)
	if p.Project != "" && !g.Read {
		return forbidden()
	}
	scope := device + "/threads/" + p.Project
	cursor, ok := e.parse(scope, p.Cursor)
	if !ok {
		return Reject("BAD_REQUEST", "会话分页无效")
	}
	var ids []string
	keep := func(t ThreadGrant) bool {
		return t.Read && (p.Project == "" || t.Project == p.Project) && e.grant(grants, t.Project, v2).Read
	}
	for id, t := range e.threads {
		if keep(t) {
			ids = append(ids, id)
		}
	}
	for id := range e.created {
		if _, configured := e.threads[id]; !configured && !strings.HasPrefix(id, dshPrefix) && keep(e.threadGrant(id)) {
			ids = append(ids, id)
		}
	}
	threads, err := codex.List(ctx, e.host.Call, ids)
	if err != nil {
		return hostFailure(err)
	}
	scheduled := e.desktopProjects(grants, p.Project)
	synced := map[string]ThreadGrant{}
	for _, project := range scheduled {
		found, err := codex.DesktopThreads(ctx, e.host.Call, project.Path, *project.DesktopSyncSince)
		if err != nil {
			return hostFailure(err)
		}
		for _, thread := range found {
			if e.threadGrant(thread.ID).ID != "" || synced[thread.ID].ID != "" {
				continue
			}
			synced[thread.ID] = ThreadGrant{ID: thread.ID, Project: project.ID, Read: true}
			threads = append(threads, thread)
		}
	}

	for _, project := range e.projects {
		if project.Native.ID == "" || (p.Project != "" && p.Project != project.ID) || !e.grant(grants, project.ID, v2).Read {
			continue
		}
		found, err := project.Native.Threads(ctx, e.host.Call)
		if err != nil {
			return hostFailure(err)
		}
		for _, thread := range found {
			if e.threadGrant(thread.ID).ID != "" || synced[thread.ID].ID != "" {
				continue
			}
			synced[thread.ID] = ThreadGrant{ID: thread.ID, Project: project.ID, Read: true, Send: true}
			threads = append(threads, thread)
		}
	}

	sort.Slice(threads, func(i, j int) bool {
		if threads[i].UpdatedAt == threads[j].UpdatedAt {
			return threads[i].ID < threads[j].ID
		}
		return threads[i].UpdatedAt > threads[j].UpdatedAt
	})
	rows := []map[string]any{}
	response := map[string]any{}
	prior := pageCursor{}
	targets := make([]codex.WriterTarget, 0, limit(p.Limit, 35))
	host := e.host.WriterHost()
	for _, t := range threads {
		cfg := e.threadGrant(t.ID)
		if cfg.ID == "" {
			cfg = synced[t.ID]
		}
		if !keep(cfg) || !e.sameContext(t, cfg.Project) ||
			(cursor.After != "" && (t.UpdatedAt > cursor.Updated || (t.UpdatedAt == cursor.Updated && t.ID <= cursor.After))) {
			continue
		}
		if len(rows) == limit(p.Limit, 35) {
			response["next_cursor"] = e.sign(scope, prior)
			break
		}
		row := summary(t, cfg.Send && e.grant(grants, cfg.Project, v2).Send)
		row["project_id"] = cfg.Project
		target := codex.WriterTarget{Thread: t, Host: host}
		if project, ok := e.project(cfg.Project); ok && project.Native.Remote {
			target.Host = codex.WriterHost{}
		}
		targets = append(targets, target)
		rows = append(rows, row)
		prior = pageCursor{After: t.ID, Updated: t.UpdatedAt}
	}
	for i, owner := range codex.WriterOwners(ctx, targets) {
		if owner != "" {
			rows[i]["writer_owner"] = owner
		}
		if owner == "desktop" && targets[i].Thread.Status.Type == "notLoaded" {
			turn, err := codex.LatestTurn(ctx, e.host.Call, targets[i].Thread.ID)
			if err == nil {
				applyDesktopTurn(rows[i], turn)
			}
		}
	}
	spaces := []map[string]string{}
	for _, project := range e.projects {
		if (p.Project == "" || p.Project == project.ID) && e.grant(grants, project.ID, v2).Create {
			spaces = append(spaces, map[string]string{"id": project.ID, "label": e.ProjectLabel(project)})
		}
	}
	response["threads"] = rows
	response["workspaces"] = spaces
	return success(response)
}

func (e *Engine) readGrant(ctx context.Context, grants *map[string]Grant, p params) ThreadGrant {
	t := e.threadGrant(p.Thread)
	if t.ID == "" && p.Thread != "" {
		scheduled := e.desktopProjects(grants, p.Project)
		if len(scheduled) > 0 {
			native, err := codex.Read(ctx, e.host.Call, p.Thread)
			if err == nil {
				for _, project := range scheduled {
					if codex.MatchesDesktop(native, project.Path, *project.DesktopSyncSince) {
						t = ThreadGrant{ID: native.ID, Project: project.ID, Read: true}
						break
					}
				}
			}
		}
	}

	if t.ID == "" && p.Thread != "" && p.Project != "" && e.grant(grants, p.Project, false).Read {
		if project, ok := e.project(p.Project); ok && project.Native.ID != "" {
			if thread, err := codex.Read(ctx, e.host.Call, p.Thread); err == nil && thread.ID == p.Thread {
				if allowed, _ := project.Native.CanOpenThread(ctx, e.host.Call, thread); allowed {
					return ThreadGrant{ID: thread.ID, Project: p.Project, Read: true, Send: true}
				}
			}
		}
	}

	return t
}

func (e *Engine) read(ctx context.Context, device string, grants *map[string]Grant, v2 bool, p params, method string) Result {
	t := e.readGrant(ctx, grants, p)
	g := e.grant(grants, t.Project, v2)
	if !t.Read || !g.Read || (p.Project != "" && p.Project != t.Project) {
		return forbidden()
	}
	if p.Older != "" && p.Newer != "" {
		return Reject("BAD_REQUEST", "请选择一种翻页方向")
	}
	timeline := method != "threads.read"
	olderScope := device + "/older/" + t.ID
	newerScope := device + "/newer/" + t.ID
	if timeline {
		olderScope += "/" + method
		newerScope += "/" + method
	}
	older, ok := e.parse(olderScope, p.Older)
	newer, okNew := e.parse(newerScope, p.Newer)
	if !ok || !okNew {
		return Reject("BAD_REQUEST", "会话分页无效")
	}
	thread, result := e.authorizedThread(ctx, t)
	if !result.OK {
		return result
	}
	rows := []map[string]any{}
	var snapshots []codex.LiveEvent
	var receiptHistory []codex.Entry
	details := summary(thread, t.Send && g.Send)
	if project, ok := e.project(t.Project); ok && !project.Native.Remote && e.desktopQueue != nil && t.Send && g.Send {
		if host := codex.ExecutionHost(thread); host != "" {
			details["execution_host"] = host
		}
	}
	if v2 && p.Older == "" && t.Send && g.Send {
		if mode := e.host.SessionPermission(thread); mode != "" {
			details["permission_mode"] = mode
		}
	}
	response := map[string]any{"thread": details}
	if v2 && t.Send && g.Send && method != "threads.read" {
		response["interaction_count"] = len(e.host.PendingInteractions(ctx, thread))
	}
	cursor := older.After
	anchor := ""
	done := false
	count := limit(p.Limit, 25)
	for range 20 {
		// One raw page for each group of visible messages. Non-text items are skipped.
		fetch := count - len(rows)
		if p.Newer != "" && newer.After != "" {
			fetch = 50
		}
		page, err := codex.History(ctx, e.host.Call, t.ID, cursor, fetch)
		if err != nil {
			return hostFailure(err)
		}
		for _, entry := range page.Data {
			id := entry.TurnID + "/" + entry.Item.ID
			if p.Newer != "" && newer.After == id {
				done = true
				break
			}
			if !e.observing && p.Older == "" && t.Send && g.Send {
				receiptHistory = append(receiptHistory, entry)
			}
			if timeline && p.Older == "" && thread.Status.Type == "active" && len(snapshots) < 8 {
				if event := entry.Item.PendingEvent(entry.TurnID, id, entry.StartedAt, entry.CompletedAt); event != nil {
					snapshots = append(snapshots, *event)
				}
			}
			item := display(entry, v2)
			if timeline {
				if item == nil {
					item = timelineRow(thread.CWD, entry, method == "threads.read_progress")
				} else {
					addActivityTiming(item, entry)
				}
			}
			if item == nil {
				continue
			}
			if anchor == "" {
				anchor = id
			}
			rows = append(rows, item)
		}
		if done || page.Next == "" || page.Next == cursor {
			cursor = ""
			break
		}
		cursor = page.Next
		if len(rows) >= count && (p.Newer == "" || newer.After == "") {
			break
		}
	}
	if p.Newer != "" && newer.After != "" && !done {
		return Reject("CURSOR_INVALID", "会话进度已变化，请重新读取")
	}
	if len(rows) > count {
		rows = rows[len(rows)-count:]
		anchor = rows[0]["id"].(string)
	}
	if cursor != "" && p.Newer == "" {
		response["older_cursor"] = e.sign(olderScope, pageCursor{After: cursor})
	}
	if anchor == "" {
		anchor = newer.After
	}
	if p.Older == "" {
		response["newer_cursor"] = e.sign(newerScope, pageCursor{After: anchor})
	}
	if timeline && len(rows) != 0 {
		latest := e.fillTurnDurations(ctx, thread.ID, rows)
		if p.Older == "" && details["execution_host"] == "desktop" && thread.Status.Type == "notLoaded" {
			applyDesktopTurn(details, latest)
		}
	}
	e.confirmHistoryReplies(device, t, receiptHistory)
	slices.Reverse(rows)
	response["items"] = rows
	if timeline && p.Older == "" {
		if w := e.host.ContextWindow(thread); w != nil {
			response["context_window"] = w
		}
	}
	if timeline && p.Older == "" && thread.Status.Type == "active" {
		if live := codex.MergeLive(e.host.LiveEvents(t.ID), snapshots, ""); len(live) > 0 {
			response["live_events"] = live
		}
	}
	if p.Older == "" {
		codex.MarkRead(ctx, e.host.Call, t.ID)
	}
	return success(response)
}

func messageContent(entry codex.Entry) (string, string, []map[string]string) {
	item := entry.Item
	role, text := "assistant", item.Text
	var attachments []map[string]string
	switch item.Type {
	case "userMessage":
		role = "user"
		var lines []string
		for _, c := range item.Content {
			if c.Type == "text" {
				lines = append(lines, c.Text)
			}
		}
		text = strings.Join(lines, "\n")
		text, attachments = messageAttachments(entry, text)
	case "agentMessage", "plan":
	default:
		return "", "", nil
	}
	return role, text, attachments
}

func display(entry codex.Entry, supportsImages bool) map[string]any {
	item := entry.Item
	role, text, attachments := messageContent(entry)
	var images []string
	if supportsImages {
		images = nativeImages(item, attachments)
	}
	if text == "" && len(attachments) == 0 && len(images) == 0 {
		return nil
	}
	shortened := clip(text, 2500)
	row := map[string]any{"id": entry.TurnID + "/" + item.ID, "turn_id": entry.TurnID, "role": role, "text": shortened,
		"truncated": shortened != text, "phase": item.Phase}
	if len(attachments) != 0 {
		row["attachments"] = attachments
	}
	if len(images) != 0 {
		row["image_count"] = len(images)
	}
	return row
}

func clip(text string, n int) string {
	for i := range text {
		if n == 0 {
			return text[:i]
		}
		n--
	}
	return text
}

func (e *Engine) desktopProjects(grants *map[string]Grant, filter string) []Project {
	var projects []Project
	for _, p := range e.projects {
		if p.Host != "dsh" && p.DesktopSyncSince != nil && (filter == "" || filter == p.ID) && e.grant(grants, p.ID, false).Read {
			projects = append(projects, p)
		}
	}
	sort.Slice(projects, func(i, j int) bool {
		a, b := projects[i], projects[j]
		if a.DesktopSyncSince.Equal(*b.DesktopSyncSince) {
			return a.ID < b.ID
		}
		return a.DesktopSyncSince.Before(*b.DesktopSyncSince)
	})
	return projects
}
