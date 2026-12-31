package codex

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"
)

// Only the public summary is displayable. Never forward reasoning content,
// raw reasoning deltas, tool parameters, or unfinished command output.
func (item Item) SummaryPreview() string {
	if item.Type != "reasoning" {
		return ""
	}
	var parts []string
	for _, part := range item.Summary {
		if text := strings.TrimSpace(part.Text); text != "" {
			parts = append(parts, text)
		}
	}
	return FitJSONString(strings.Join(parts, "\n"), 2048)
}

type liveStep struct {
	thread, turn, id, kind string
	updated                time.Time
	index                  int
	phase                  string
	text                   string
}

// Bound transient data to this RPC connection. History remains authoritative.
type LiveProgress struct {
	mu          sync.Mutex
	steps       []liveStep
	windows     map[string]ContextWindow
	permissions map[string]permissionObservation
}
type LiveEvent struct {
	ID       string            `json:"id"`
	Turn     string            `json:"turn_id"`
	Role     string            `json:"role"`
	Activity *TimelineActivity `json:"activity,omitempty"`
	Text     string            `json:"text,omitempty"`
	Phase    string            `json:"phase,omitempty"`
}

func (l *LiveProgress) Observe(method string, raw json.RawMessage) {
	switch method {
	case "thread/settings/updated", "thread/closed":
		l.observePermission(method, raw)
		return
	case "thread/tokenUsage/updated":
		l.observeTokens(raw)
		return
	case "item/started", "item/completed", "turn/completed", "item/agentMessage/delta", "item/reasoning/summaryTextDelta":
	default:
		return
	}
	var p struct {
		ThreadID, TurnID, ItemID, Delta string
		SummaryIndex                    int
		Item                            struct {
			ID, Type, Phase string
			Summary         []Content
		}
		Turn struct{ ID string }
	}
	if json.Unmarshal(raw, &p) != nil || p.ThreadID == "" {
		return
	}
	if method == "turn/completed" {
		p.TurnID = p.Turn.ID
	}
	if method == "item/started" || method == "item/completed" {
		p.ItemID = p.Item.ID
	}
	if p.TurnID == "" || (method != "turn/completed" && p.ItemID == "") {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.steps = slices.DeleteFunc(l.steps, func(v liveStep) bool {
		if now.Sub(v.updated) > 10*time.Minute {
			return true
		}
		if v.thread != p.ThreadID {
			return false
		}
		if v.turn != p.TurnID {
			return method == "item/started"
		}
		return method == "turn/completed" || method == "item/completed" && p.ItemID == v.id
	})
	if method == "turn/completed" || method == "item/completed" {
		return
	}
	kind := "reasoning"
	if method == "item/agentMessage/delta" {
		kind = "assistant"
	}
	if method == "item/started" {
		switch p.Item.Type {
		case "reasoning":
		case "agentMessage":
			if p.Item.Phase != "commentary" && p.Item.Phase != "final_answer" && p.Item.Phase != "" {
				return
			}
			kind = "assistant"
		case "commandExecution":
			kind = "command"
		default:
			return
		}
	}
	i := slices.IndexFunc(l.steps, func(v liveStep) bool { return v.thread == p.ThreadID && v.turn == p.TurnID && v.id == p.ItemID })
	if i < 0 {
		// Never show a partial reply missing its beginning or an unrecognized phase.
		if method == "item/agentMessage/delta" {
			return
		}
		if len(l.steps) >= 128 {
			l.steps = slices.Delete(l.steps, 0, 1)
		}
		l.steps = append(l.steps, liveStep{thread: p.ThreadID, turn: p.TurnID, id: p.ItemID, kind: kind, phase: p.Item.Phase})
		i = len(l.steps) - 1
	}
	step := &l.steps[i]
	step.updated = now
	if method == "item/agentMessage/delta" && step.kind == "assistant" {
		step.text = FitJSONString(step.text+p.Delta, 8192)
	} else if method == "item/reasoning/summaryTextDelta" && step.kind == "reasoning" {
		if p.SummaryIndex != step.index {
			step.text += "\n"
			step.index = p.SummaryIndex
		}
		step.text = FitJSONString(step.text+p.Delta, 2048)
	} else if kind == "reasoning" && step.text == "" {
		step.text = Item{Type: "reasoning", Summary: p.Item.Summary}.SummaryPreview()
	}
}

func (l *LiveProgress) Events(thread, turn string, encode func(string, string) string) []LiveEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	var events []LiveEvent
	for _, step := range l.steps {
		if step.thread != thread || turn != "" && step.turn != turn || time.Since(step.updated) > 10*time.Minute {
			continue
		}
		if step.kind == "assistant" {
			if step.text != "" {
				events = append(events, LiveEvent{ID: encode(step.turn, step.id), Turn: step.turn, Role: "assistant", Text: step.text, Phase: step.phase})
			}
			continue
		}
		events = append(events, LiveEvent{ID: encode(step.turn, step.id), Turn: step.turn, Role: "activity", Activity: &TimelineActivity{Kind: step.kind, Status: "inProgress", Preview: strings.TrimSpace(step.text)}})
	}
	if len(events) > 8 {
		events = events[len(events)-8:]
	}
	return events
}

// Snapshot-only connections may not receive the start notification.
// Do not resume or claim an existing desktop session to subscribe to it.
func (item Item) PendingEvent(turn, id string, started, completed *int64) *LiveEvent {
	reasoningStarted := item.Type == "reasoning" && item.Status == "" && started != nil && completed == nil
	if (!reasoningStarted && item.Status != "inProgress") || turn == "" || item.ID == "" {
		return nil
	}
	kind := "command"
	switch item.Type {
	case "commandExecution":
	case "reasoning":
		kind = "reasoning"
	default:
		return nil
	}
	return &LiveEvent{ID: id, Turn: turn, Role: "activity", Activity: &TimelineActivity{Kind: kind, Status: "inProgress", Preview: item.SummaryPreview()}}
}

// The history API returns snapshots newest first. Prefer the RPC delta when
// both sources describe the same unfinished event.
func MergeLive(stream, snapshots []LiveEvent, turn string) []LiveEvent {
	for i := len(snapshots) - 1; i >= 0 && len(stream) < 8; i-- {
		event := snapshots[i]
		if turn != "" && event.Turn != turn {
			continue
		}
		if !slices.ContainsFunc(stream, func(e LiveEvent) bool { return e.ID == event.ID }) {
			stream = append(stream, event)
		}
	}
	return stream
}

func (c *Client) LiveEvents(thread string) []LiveEvent {
	if !c.Connected() {
		return nil
	}
	return c.conn.live.Events(thread, "", func(t, i string) string { return t + "/" + i })
}
