package codex

import (
	"testing"
	"time"
)

func TestWatchHookDistinguishesReplayedTurnFromRecordedCompletion(t *testing.T) {
	now := time.Now()
	hook := WatchHook{Session: "fixture", Turn: "active-turn", Kind: "PermissionRequest", At: now.Add(-2 * time.Minute)}
	turn := TurnState{ID: hook.Turn, Status: "interrupted"}
	var row WatchedChat
	if !hook.ApplyWatchHook(now, turn, &row) || row.Status != "approval" || row.Approval == "" {
		t.Fatalf("external approval was lost while the turn was still unsettled: %+v", row)
	}
	completedAt := now.Unix()
	turn.CompletedAt = &completedAt
	if hook.ApplyWatchHook(now, turn, &WatchedChat{}) {
		t.Fatal("approval survived a confirmed interruption")
	}
	hook.At = now
	if hook.ApplyWatchHook(now, TurnState{ID: "next-turn", Status: "inProgress"}, &WatchedChat{}) {
		t.Fatal("previous approval overrode a different active turn")
	}
}
