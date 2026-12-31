package codex

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

type InteractionOption struct {
	Label       string `json:"label"`
	Description string `json:"description"`
}

type InteractionQuestion struct {
	ID       string              `json:"id"`
	Header   string              `json:"header"`
	Question string              `json:"question"`
	Other    bool                `json:"isOther"`
	Secret   bool                `json:"isSecret"`
	Options  []InteractionOption `json:"options"`
}

type Interaction struct {
	ID           string                `json:"id"`
	Kind         string                `json:"kind"`
	Tool         string                `json:"tool,omitempty"`
	OneShot      bool                  `json:"one_shot,omitempty"`
	Reason       string                `json:"reason,omitempty"`
	Detail       string                `json:"detail,omitempty"`
	Directory    string                `json:"cwd,omitempty"`
	Options      []string              `json:"options,omitempty"`
	Questions    []InteractionQuestion `json:"questions,omitempty"`
	rawID        json.RawMessage
	permissions  json.RawMessage
	thread, turn string
	order        int64
	sent         bool
}

// InteractionQueue tracks requests received on a single App Server connection.
type InteractionQueue struct {
	mu        sync.Mutex
	actions   map[string]Interaction
	proposals map[string]string
}

var (
	ErrInteractionGone      = errors.New("Codex request is no longer pending")
	ErrInteractionInvalid   = errors.New("Codex request decision or answers are invalid")
	ErrInteractionForbidden = errors.New("Codex request is not permitted")
)

func (r *InteractionQueue) Observe(id json.RawMessage, method string, rawParams json.RawMessage) {
	var params struct {
		Thread   string `json:"threadId"`
		Turn     string `json:"turnId"`
		TurnInfo struct {
			ID string `json:"id"`
		} `json:"turn"`
		ItemID      string                `json:"itemId"`
		RequestID   json.RawMessage       `json:"requestId"`
		Command     string                `json:"command"`
		Reason      string                `json:"reason"`
		Directory   string                `json:"cwd"`
		Decisions   []json.RawMessage     `json:"availableDecisions"`
		Questions   []InteractionQuestion `json:"questions"`
		Permissions json.RawMessage       `json:"permissions"`
		Additional  json.RawMessage       `json:"additionalPermissions"`
		Network     json.RawMessage       `json:"networkApprovalContext"`
		Item        Item                  `json:"item"`
	}
	if len(rawParams) == 0 || json.Unmarshal(rawParams, &params) != nil || params.Thread == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.actions == nil {
		r.actions = make(map[string]Interaction)
		r.proposals = make(map[string]string)
	}
	key := params.Thread + "\n" + params.Item.ID
	switch method {
	case "item/started":
		if len(r.proposals) < 64 {
			var content string
			switch params.Item.Type {
			case "commandExecution":
				content = params.Item.Command
			case "fileChange":
				var paths []string
				for _, change := range params.Item.Changes {
					paths = append(paths, strings.TrimSpace(change.Path+"\n"+change.Diff))
				}
				content = strings.Join(paths, "\n\n")
			}
			if content != "" && FitJSONString(content, 10*1024) == content {
				r.proposals[key] = content
			}
		}
		return
	case "item/completed":
		delete(r.proposals, key)
		return
	case "serverRequest/resolved":
		if request, exists := r.actions[string(params.RequestID)]; exists && request.thread == params.Thread {
			delete(r.actions, string(params.RequestID))
		}
		return
	case "turn/completed":
		turn := params.Turn
		if turn == "" {
			turn = params.TurnInfo.ID
		}
		for id, request := range r.actions {
			if request.thread == params.Thread && request.turn == turn {
				delete(r.actions, id)
			}
		}
		return
	}
	if len(id) == 0 || string(id) == "null" || len(r.actions) >= 32 {
		return
	}
	rawID := string(id)
	if _, exists := r.actions[rawID]; exists {
		return
	}
	var nonce [15]byte
	_, err := rand.Read(nonce[:])
	if err != nil {
		return
	}
	request := Interaction{ID: base64.RawURLEncoding.EncodeToString(nonce[:]), rawID: id,
		Reason: FitJSONString(params.Reason, 2000), Directory: FitJSONString(params.Directory, 1500),
		thread: params.Thread, turn: params.Turn, order: time.Now().UnixNano()}
	complete := true
	switch method {
	case "mcpServer/elicitation/request":
		if !request.mcpToolApproval(rawParams) {
			return
		}
	case "item/commandExecution/requestApproval":
		request.Kind, request.Detail = "command", params.Command
		if request.Detail == "" {
			request.Detail = r.proposals[params.Thread+"\n"+params.ItemID]
		}
		complete = strings.TrimSpace(request.Detail) != ""
		if presentInteractionJSON(params.Network) {
			request.Kind = "network"
			request.Detail += "\n" + formattedInteractionJSON(params.Network)
			complete = true
		}
		if presentInteractionJSON(params.Additional) {
			request.Detail += "\n" + formattedInteractionJSON(params.Additional)
		}
	case "item/fileChange/requestApproval":
		request.Kind, request.Detail = "files", r.proposals[params.Thread+"\n"+params.ItemID]
	case "item/permissions/requestApproval":
		request.Kind, request.permissions = "permissions", params.Permissions
		if presentInteractionJSON(params.Permissions) {
			request.Detail = formattedInteractionJSON(params.Permissions)
		}
	case "item/tool/requestUserInput":
		if len(params.Questions) < 1 || len(params.Questions) > 3 {
			return
		}
		var seen = map[string]bool{}
		for _, question := range params.Questions {
			if question.ID == "" || question.Question == "" || seen[question.ID] {
				return
			}
			seen[question.ID] = true
		}
		if content, _ := json.Marshal(params.Questions); len(content) > 10*1024 {
			return
		}
		request.Kind, request.Questions = "questions", params.Questions
	default:
		return
	}
	if request.Kind != "questions" && request.Kind != "mcp_tool" && request.Kind != "codex_master" {
		request.Detail = strings.TrimSpace(request.Detail)
		reviewable := complete && request.Detail != "" && FitJSONString(request.Detail, 10*1024) == request.Detail
		if !reviewable && request.Detail != "" {
			request.Detail = "请求详情过长，请在电脑上查看完整内容。"
		}
		for _, option := range []string{"accept", "decline", "cancel"} {
			if option == "accept" && !reviewable {
				continue
			}
			if request.Kind == "permissions" && option == "cancel" {
				continue
			}
			if request.Kind == "computer_use" && option == "cancel" {
				continue
			}
			if params.Decisions != nil && !slices.ContainsFunc(params.Decisions, func(decision json.RawMessage) bool {
				return string(decision) == `"`+option+`"`
			}) {
				continue
			}
			request.Options = append(request.Options, option)
		}
	}
	r.actions[rawID] = request
}

func presentInteractionJSON(data json.RawMessage) bool {
	return len(data) > 0 && string(data) != "null"
}

func formattedInteractionJSON(data json.RawMessage) string {
	var text bytes.Buffer
	if json.Indent(&text, data, "", "  ") != nil {
		return ""
	}
	return text.String()
}

func (r *InteractionQueue) Pending(thread string) []Interaction {
	r.mu.Lock()
	defer r.mu.Unlock()
	list := []Interaction{}
	for _, request := range r.actions {
		if request.thread == thread && !request.sent {
			list = append(list, request)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].order < list[j].order })
	return list[:min(len(list), 5)]
}

func (a Interaction) response(decision string, provided map[string]string) (any, bool) {
	if a.Kind == "questions" {
		answers := map[string]any{}
		if decision != "" || len(provided) != len(a.Questions) {
			return nil, false
		}
		for _, q := range a.Questions {
			value := strings.TrimSpace(provided[q.ID])
			if value == "" || len(value) > 2048 || (len(q.Options) > 0 && !q.Other && !slices.ContainsFunc(q.Options, func(option InteractionOption) bool { return option.Label == value })) {
				return nil, false
			}
			answers[q.ID] = map[string]any{"answers": []string{value}}
		}
		return map[string]any{"answers": answers}, true
	}
	if len(provided) != 0 || !slices.Contains(a.Options, decision) {
		return nil, false
	}
	if a.Kind == "computer_use" || a.Kind == "codex_master" {
		response := map[string]any{"action": decision}
		if decision == "accept" {
			response["content"] = map[string]any{}
		}
		return response, true
	}
	if a.Kind == "permissions" {
		granted := json.RawMessage(`{}`)
		if decision == "accept" {
			granted = a.permissions
		}
		return map[string]any{"permissions": granted, "scope": "turn"}, true
	}
	return map[string]string{"decision": decision}, true
}

// Respond spends an opaque request ID on its original conversation and RPC.
func (r *InteractionQueue) Respond(ctx context.Context, thread, id, decision string, answers map[string]string, allowed func(Interaction) bool, write func(any) error) error {
	if ctx.Err() != nil {
		return ErrOffline
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for key, action := range r.actions {
		if action.ID != id || action.thread != thread || action.sent {
			continue
		}
		if allowed != nil && !allowed(action) {
			return ErrInteractionForbidden
		}
		response, valid := action.response(decision, answers)
		if !valid {
			return ErrInteractionInvalid
		}
		if ctx.Err() != nil {
			return ErrOffline
		}
		action.sent = true
		r.actions[key] = action
		if err := write(map[string]any{"jsonrpc": "2.0", "id": action.rawID, "result": response}); err != nil {
			return ErrUncertain
		}
		return nil
	}
	return ErrInteractionGone
}
