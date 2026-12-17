package codex

import (
	"encoding/json"
	"flag"
	"io"
	"path/filepath"
	"regexp"
	"time"

	"github.com/icocoding/agentmate/proxy/localstate"
)

var watchHookID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

type WatchHook struct {
	Session string    `json:"session_id"`
	Turn    string    `json:"turn_id"`
	Kind    string    `json:"hook_event_name"`
	At      time.Time `json:"at"`
}

func WatchHookFile(session string) string {
	if !watchHookID.MatchString(session) {
		return ""
	}
	return "watch-hook-" + session + ".json"
}

func (h WatchHook) valid() bool {
	if !watchHookID.MatchString(h.Session) || !watchHookID.MatchString(h.Turn) {
		return false
	}
	switch h.Kind {
	case "UserPromptSubmit", "PermissionRequest", "PostToolUse", "Stop", "Interrupt":
		return true
	}
	return false
}

// HandleWatchHook records only identifiers and an event name for a watched
// session. Its output leaves the native Codex operation to its current owner.
func HandleWatchHook(args []string, input io.Reader, output io.Writer, watched func(string, string) bool) {
	defer func() { _, _ = io.WriteString(output, "{}\n") }()
	flags := flag.NewFlagSet("codex-watch-hook", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("state-dir", "", "private Proxy state directory")
	if flags.Parse(args) != nil || flags.NArg() != 0 || !filepath.IsAbs(*dir) {
		return
	}
	var event WatchHook
	if json.NewDecoder(io.LimitReader(input, 2*1024*1024)).Decode(&event) != nil || !event.valid() ||
		localstate.CheckPrivateDir(*dir) != nil || !watched(*dir, event.Session) {
		return
	}
	event.At = time.Now().UTC()
	if event.At.After(ReadWatchHook(*dir, event.Session).At) {
		_ = localstate.SaveFile(filepath.Join(*dir, WatchHookFile(event.Session)), event)
	}
}

func ReadWatchHook(dir, session string) WatchHook {
	var event WatchHook
	name := WatchHookFile(session)
	if name == "" {
		return event
	}
	data, err := localstate.Read(filepath.Join(dir, name), 2048)
	if err != nil || json.Unmarshal(data, &event) != nil || event.Session != session || !event.valid() {
		return WatchHook{}
	}
	return event
}

func (h WatchHook) finished(turn TurnState) bool {
	if h.Turn != turn.ID {
		return false
	}
	switch turn.Status {
	case "completed", "failed":
		return true
	case "interrupted":
		return turn.CompletedAt != nil || turn.Duration != nil
	}
	return false
}

func (h WatchHook) currentUnsettledTurn(turn TurnState) bool {
	// A separate App Server can replay a desktop-owned turn as interrupted
	// before its owner has written a terminal event to disk.
	return h.Turn == turn.ID && (turn.Status == "inProgress" ||
		(turn.Status == "interrupted" && !h.finished(turn)))
}

func (h WatchHook) AwaitingTerminalTurn(now time.Time, turn TurnState) bool {
	return (h.Kind == "Stop" || h.Kind == "Interrupt") &&
		now.Sub(h.At) < 10*time.Second && !h.finished(turn)
}

// ApplyWatchHook fills the part of the status only the owning Codex instance
// can observe. A settled turn or a different active turn takes precedence.
func (h WatchHook) ApplyWatchHook(now time.Time, turn TurnState, row *WatchedChat) bool {
	if h.At.IsZero() || (now.Sub(h.At) >= time.Minute && !h.currentUnsettledTurn(turn)) || h.finished(turn) ||
		(turn.ID != "" && turn.ID != h.Turn && turn.Status == "inProgress") {
		return false
	}
	switch h.Kind {
	case "PermissionRequest":
		row.TurnID, row.Status = h.Turn, "approval"
		row.Approval = h.Turn + ":" + h.At.Format(time.RFC3339Nano)
		return true
	case "UserPromptSubmit", "PostToolUse":
		row.TurnID, row.Status = h.Turn, "running"
		return true
	case "Stop", "Interrupt":
		if h.AwaitingTerminalTurn(now, turn) {
			row.TurnID, row.Status = h.Turn, "running"
			return true
		}
	}
	return false
}
