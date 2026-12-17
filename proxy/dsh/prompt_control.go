package dsh

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
)

var ErrStopUnconfirmed = errors.New("DSH did not confirm that the prompt stopped")

type PermissionDecision struct {
	ID    string
	Allow bool
}

type PromptControls struct {
	Stop          <-chan struct{}
	Decisions     <-chan PermissionDecision
	Publish       func(id, detail string) bool
	Dismiss       func(id string)
	UpdateContext func(*ContextUsage)
}

type promptReview struct {
	controls *PromptControls
	tools    ToolProposals
	requests map[string]pendingPermission
}

type pendingPermission struct {
	rawID       json.RawMessage
	allow, deny string
}

func newPromptReview(controls *PromptControls) *promptReview {
	return &promptReview{controls: controls, tools: ToolProposals{}, requests: map[string]pendingPermission{}}
}

func (p *promptReview) offer(request frame, allow, deny string) bool {
	for _, pending := range p.requests {
		if string(pending.rawID) == string(request.ID) {
			return true
		}
	}
	detail := p.tools.Take(request.Params.Tool.CallID)
	if allow == "" || deny == "" || detail == "" || len(p.requests) >= 8 || p.controls.Publish == nil {
		return false
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return false
	}
	id := base64.RawURLEncoding.EncodeToString(nonce[:])
	if !p.controls.Publish(id, detail) {
		return false
	}
	p.requests[id] = pendingPermission{rawID: request.ID, allow: allow, deny: deny}
	return true
}

func (p *promptReview) dismiss(id string) {
	delete(p.requests, id)
	if p.controls.Dismiss != nil {
		p.controls.Dismiss(id)
	}
}

func (p *promptReview) clear() {
	for id := range p.requests {
		p.dismiss(id)
	}
}
