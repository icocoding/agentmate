package codex

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
)

type ThreadStatus struct {
	Type  string   `json:"type"`
	Flags []string `json:"activeFlags"`
}

func RunStatus(status ThreadStatus) string {
	switch status.Type {
	case "active":
		if slices.Contains(status.Flags, "waitingOnApproval") {
			return "approval"
		}
		if slices.Contains(status.Flags, "waitingOnUserInput") {
			return "input"
		}
		return "running"
	case "idle":
		return "idle"
	case "notLoaded":
		return "not_loaded"
	case "systemError":
		return "error"
	default:
		return "unavailable"
	}
}

type ThreadPage struct {
	Data       []Thread `json:"data"`
	Next       string   `json:"nextCursor"`
	ReadStates map[string]struct {
		FirstUnread *struct{} `json:"firstUnread"`
		Revision    string    `json:"revision"`
	} `json:"readStates"`
}

// MarkRead clears the Codex unread marker after the phone opens the conversation.
// A missing read state, or a thread that is already read, is left unchanged.
func MarkRead(ctx context.Context, call Call, id string) {
	for attempt := 0; attempt < 2; attempt++ {
		var page ThreadPage
		if err := call(ctx, "thread/list", map[string]any{
			"includedThreadIds": []string{id}, "limit": 1,
		}, &page); err != nil {
			return
		}
		state := page.ReadStates[id]
		if state.FirstUnread == nil || state.Revision == "" {
			return
		}
		var updated json.RawMessage
		err := call(ctx, "thread/readState/update", map[string]any{
			"threadId": id, "expectedRevision": state.Revision,
			"operation": map[string]string{"type": "read"},
		}, &updated)
		if err == nil {
			return
		}
	}
}

func (p ThreadPage) WithReadState() []Thread {
	for i, thread := range p.Data {
		p.Data[i].Unread = p.ReadStates[thread.ID].FirstUnread != nil
	}
	return p.Data
}

type Thread struct {
	Unread          bool         `json:"-"`
	Model           string       `json:"model"`
	ModelProvider   string       `json:"modelProvider"`
	ReasoningEffort string       `json:"reasoningEffort"`
	ID              string       `json:"id"`
	ProjectID       string       `json:"projectId"`
	Name            string       `json:"name"`
	Preview         string       `json:"preview"`
	UpdatedAt       int64        `json:"updatedAt"`
	CreatedAt       int64        `json:"createdAt"`
	Originator      string       `json:"originator"`
	Parent          string       `json:"parentThreadId"`
	AttachedTo      string       `json:"attachedToThreadId"`
	Ephemeral       bool         `json:"ephemeral"`
	History         string       `json:"historyMode"`
	Path            string       `json:"path"`
	CWD             string       `json:"cwd"`
	Status          ThreadStatus `json:"status"`
}

func List(ctx context.Context, call Call, ids []string) ([]Thread, error) {
	var threads []Thread
	for len(ids) > 0 {
		n := min(len(ids), 100)
		allowed := ids[:n]
		ids = ids[n:]
		found, err := listBatch(ctx, call, allowed, false)
		if err != nil {
			return nil, err
		}
		threads = append(threads, found...)
		if len(found) == len(allowed) {
			continue
		}
		seen := make(map[string]bool, len(found))
		for _, thread := range found {
			seen[thread.ID] = true
		}
		var remaining []string
		for _, id := range allowed {
			if !seen[id] {
				remaining = append(remaining, id)
			}
		}
		archived, err := listBatch(ctx, call, remaining, true)
		if err != nil {
			return nil, err
		}
		threads = append(threads, archived...)
	}
	return threads, nil
}

func listBatch(ctx context.Context, call Call, allowed []string, archived bool) ([]Thread, error) {
	var threads []Thread
	seen := make(map[string]bool, len(allowed))
	cursor := ""
	for attempt := 0; attempt <= len(allowed); attempt++ {
		params := map[string]any{
			"includedThreadIds": allowed,
			"limit":             len(allowed), "sortKey": "updated_at", "sortDirection": "desc",
			"sourceKinds": []string{"cli", "vscode", "exec", "appServer", "unknown"},
			"archived":    archived,
		}
		if cursor != "" {
			params["cursor"] = cursor
		}
		var response ThreadPage
		if err := call(ctx, "thread/list", params, &response); err != nil {
			return nil, err
		}
		for _, thread := range response.WithReadState() {
			if !seen[thread.ID] && slices.Contains(allowed, thread.ID) {
				threads = append(threads, thread)
				seen[thread.ID] = true
			}
		}
		if response.Next == "" || len(threads) == len(allowed) {
			return threads, nil
		}
		if response.Next == cursor {
			break
		}
		cursor = response.Next
	}
	return nil, errors.New("invalid thread listing cursor")
}

func Read(ctx context.Context, call Call, id string) (Thread, error) {
	var response struct {
		Thread Thread `json:"thread"`
	}
	err := call(ctx, "thread/read", map[string]any{"threadId": id, "includeTurns": false}, &response)
	if err == nil && response.Thread.ID != id {
		err = errors.New("Codex App Server returned a different thread ID")
	}
	return response.Thread, err
}
