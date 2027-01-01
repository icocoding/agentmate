package codex

import (
	"context"
	"encoding/json"
	"errors"
)

type QueueEntry struct {
	ID       string            `json:"id"`
	ClientID string            `json:"clientUserMessageId"`
	Input    []json.RawMessage `json:"input"`
}

func (q QueueEntry) Text() (string, bool) {
	var item struct{ Type, Text string }
	ok := len(q.Input) == 1 && json.Unmarshal(q.Input[0], &item) == nil && item.Type == "text"
	return item.Text, ok
}

type QueuePage struct {
	Data []QueueEntry `json:"data"`
	Next string       `json:"nextCursor"`
}

// startIdleQueue starts the paused queue head when the thread is not running.
// An interrupt can leave later phone messages queued until this start.
func startIdleQueue(ctx context.Context, call Call, thread string) {
	current, err := Read(ctx, call, thread)
	if err != nil || current.Status.Type == "active" {
		return
	}
	if current.Status.Type == "notLoaded" {
		if ExecutionHost(current) == "desktop" {
			return
		}
		var resumed struct{ Thread Thread }
		if err := call(ctx, "thread/resume", map[string]any{"threadId": thread, "excludeTurns": true}, &resumed); err != nil {
			return
		}
		if resumed.Thread.ID != thread || resumed.Thread.CWD != current.CWD {
			return
		}
		current, err = Read(ctx, call, thread)
	}
	if err != nil || current.Status.Type != "idle" {
		return
	}
	var page QueuePage
	err = call(ctx, "thread/queue/list", map[string]any{"threadId": thread, "limit": 1}, &page)
	if err != nil || len(page.Data) == 0 || page.Data[0].ID == "" {
		return
	}
	_ = startSubmission(ctx, call, thread, page.Data[0].ID)
}

func startSubmission(ctx context.Context, call Call, thread, submission string) error {
	var started json.RawMessage
	return call(ctx, "thread/queue/start", map[string]string{
		"threadId": thread, "queuedSubmissionId": submission,
	}, &started)
}

func ReadQueue(ctx context.Context, call Call, thread, cursor string) (QueuePage, error) {
	params := map[string]any{"threadId": thread, "limit": 50}
	if cursor != "" {
		params["cursor"] = cursor
	}
	var page QueuePage
	err := call(ctx, "thread/queue/list", params, &page)
	return page, err
}

type TurnState struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	CompletedAt *int64 `json:"completedAt"`
	Duration    *int64 `json:"durationMs"`
}

func LatestTurn(ctx context.Context, call Call, id string) (TurnState, error) {
	var response struct {
		Data []TurnState
	}
	err := call(ctx, "thread/turns/list", map[string]any{
		"threadId": id, "limit": 1, "sortDirection": "desc", "itemsView": "notLoaded",
	}, &response)
	if err != nil || len(response.Data) != 1 {
		return TurnState{}, err
	}
	return response.Data[0], nil
}

func LatestActiveTurn(ctx context.Context, call Call, id string) (string, error) {
	turn, err := LatestTurn(ctx, call, id)
	if err != nil || turn.Status != "inProgress" {
		return "", err
	}
	return turn.ID, nil
}

func Interrupt(ctx context.Context, call Call, thread, turn string) error {
	var response struct{}
	return call(ctx, "turn/interrupt", map[string]string{"threadId": thread, "turnId": turn}, &response)
}

func Steer(ctx context.Context, call Call, thread, turn, request string, input []map[string]any) (string, error) {
	var response struct {
		TurnID string `json:"turnId"`
	}
	err := call(ctx, "turn/steer", map[string]any{
		"threadId": thread, "expectedTurnId": turn, "clientUserMessageId": request, "input": input,
	}, &response)
	if err == nil && response.TurnID != turn {
		err = ErrUncertain
	}
	return response.TurnID, err
}

// PreviewText is only for locating an existing Desktop row. Desktop owns the
// entire submission, including images. Never recreate its input from this text.
func (q QueueEntry) PreviewText() string {
	var text string
	for _, raw := range q.Input {
		var part struct{ Type, Text string }
		if json.Unmarshal(raw, &part) != nil {
			return ""
		}
		switch part.Type {
		case "text":
			if text != "" {
				return ""
			}
			text = part.Text
		case "image", "localImage":
		default:
			return ""
		}
	}
	return text
}

// SteerQueued preserves every native input part and the original client ID.
// Acknowledgement by the expected turn must precede removal from the queue.
func SteerQueued(ctx context.Context, call Call, thread, turn string, q QueueEntry) error {
	if q.ClientID == "" || q.ID == "" || len(q.Input) == 0 || turn == "" {
		return errors.New("missing queued input")
	}
	var response struct {
		TurnID string `json:"turnId"`
	}
	err := call(ctx, "turn/steer", map[string]any{
		"threadId": thread, "expectedTurnId": turn, "clientUserMessageId": q.ClientID, "input": q.Input,
	}, &response)
	if err != nil {
		return err
	}
	if response.TurnID != turn {
		return ErrUncertain
	}
	return nil
}

// RemoveSteeredQueueEntry is safe to retry after a lost acknowledgement.
// Never remove a different queue entry or retry the actual steer here.
func RemoveSteeredQueueEntry(ctx context.Context, call Call, thread, id string) error {
	var response struct{ Deleted bool }
	return call(ctx, "thread/queue/delete", map[string]any{"threadId": thread, "queuedSubmissionId": id}, &response)
}
