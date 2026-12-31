package codex

import (
	"context"
	"errors"
)

var ErrLeaveBusy = errors.New("thread has active or queued work")
var errInvalidUnsubscribe = errors.New("unknown thread unsubscribe status")

// LeaveThread releases only the caller's subscription. The App Server decides
// when to unload the thread after the last subscriber leaves.
func LeaveThread(ctx context.Context, call Call, thread Thread) error {
	switch thread.Status.Type {
	case "active":
		return ErrLeaveBusy
	case "idle", "notLoaded", "systemError":
	default:
		return errors.New("unknown thread status")
	}
	page, err := ReadQueue(ctx, call, thread.ID, "")
	if err != nil && !Unsupported(err) {
		return err
	}
	if len(page.Data) != 0 || page.Next != "" {
		return ErrLeaveBusy
	}
	var reply struct {
		Status string `json:"status"`
	}
	if err := call(ctx, "thread/unsubscribe", map[string]string{"threadId": thread.ID}, &reply); err != nil {
		return err
	}
	switch reply.Status {
	case "unsubscribed", "notLoaded", "notSubscribed":
		return nil
	default:
		return errInvalidUnsubscribe
	}
}

func (c *Client) LeaveThread(ctx context.Context, thread Thread) error {
	if err := LeaveThread(ctx, c.Call, thread); err != nil {
		return err
	}
	delete(c.conn.watched, thread.ID)
	return nil
}
