package codex

import (
	"encoding/json"
	"io"
	"time"
)

// A display value only. Never use an observation as a send override.
type permissionObservation struct {
	mode string
	at   time.Time
}

func permissionMode(profile, sandbox string) string {
	switch profile {
	case ":danger-full-access":
		return "full"
	case ":workspace":
		return "workspace-write"
	case ":read-only":
		return "read-only"
	case "":
	default:
		return "custom"
	}
	switch sandbox {
	case "dangerFullAccess", "danger-full-access":
		return "full"
	case "workspaceWrite", "workspace-write":
		return "workspace-write"
	case "readOnly", "read-only":
		return "read-only"
	case "externalSandbox", "external":
		return "custom"
	}
	return ""
}

type permissionSettings struct {
	Profile struct{ ID string }   `json:"activePermissionProfile"`
	Sandbox struct{ Type string } `json:"sandboxPolicy"`
}

func (l *LiveProgress) observePermission(method string, raw json.RawMessage) {
	var e struct {
		ThreadID       string
		ThreadSettings permissionSettings
	}
	if json.Unmarshal(raw, &e) != nil || e.ThreadID == "" {
		return
	}
	if method == "thread/closed" {
		l.mu.Lock()
		delete(l.permissions, e.ThreadID)
		l.mu.Unlock()
		return
	}
	l.recordPermission(e.ThreadID, permissionMode(e.ThreadSettings.Profile.ID, e.ThreadSettings.Sandbox.Type))
}

// Use only replies to operations already issued. Reading history must never
// open, resume or take ownership of another client's thread.
func (l *LiveProgress) ObservePermissionReply(raw json.RawMessage) {
	var reply struct {
		Thread  struct{ ID string }
		Profile struct{ ID string } `json:"activePermissionProfile"`
		Sandbox struct{ Type string }
	}
	if json.Unmarshal(raw, &reply) != nil || reply.Thread.ID == "" {
		return
	}
	if mode := permissionMode(reply.Profile.ID, reply.Sandbox.Type); mode != "" {
		l.recordPermission(reply.Thread.ID, mode)
	}
}

func (l *LiveProgress) recordPermission(id, mode string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.permissions == nil {
		l.permissions = make(map[string]permissionObservation)
	}
	if len(l.permissions) >= 256 {
		for key := range l.permissions {
			delete(l.permissions, key)
			break
		}
	}
	l.permissions[id] = permissionObservation{mode, time.Now()}
}

func (c *Client) SessionPermission(t Thread) string {
	if !c.Connected() {
		return ""
	}
	return c.conn.live.SessionPermission(t, c.remote == nil)
}

// A verified turn can supersede an older settings event. Never substitute
// project defaults, available choices, or another machine's local files.
func (l *LiveProgress) SessionPermission(t Thread, local bool) string {
	l.mu.Lock()
	live, ok := l.permissions[t.ID]
	l.mu.Unlock()
	if local {
		if saved := localObservation(t, lastPermission); saved != nil && (!ok || saved.at.After(live.at)) {
			return saved.mode
		}
	}
	return live.mode
}

func lastPermission(file io.ReaderAt, size int64) *permissionObservation {
	return lastObservation(file, size, 16<<20, []byte(`"turn_context"`), func(line []byte) (*permissionObservation, bool) {
		var e struct {
			Type      string
			Timestamp time.Time
			Payload   struct {
				Profile struct{ ID string }   `json:"active_permission_profile"`
				Sandbox struct{ Type string } `json:"sandbox_policy"`
			}
		}
		if json.Unmarshal(line, &e) != nil || e.Type != "turn_context" {
			return nil, false
		}
		return &permissionObservation{permissionMode(e.Payload.Profile.ID, e.Payload.Sandbox.Type), e.Timestamp}, true
	})
}
