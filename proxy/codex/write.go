package codex

import (
	"context"
	"errors"
	"maps"
)

type Call func(context.Context, string, any, any) error

func Create(ctx context.Context, call Call, cwd, model string, settings map[string]any, checkPath bool) (string, error) {
	var response struct {
		Thread Thread `json:"thread"`
	}
	params := map[string]any{"cwd": cwd}
	maps.Copy(params, settings)
	if model != "" {
		params["model"] = model
	}
	err := call(ctx, "thread/start", params, &response)
	if err == nil && (response.Thread.ID == "" ||
		(checkPath && (response.Thread.CWD != cwd || len(response.Thread.ID) > 256)) ||
		(params["projectId"] != nil && params["projectId"] != response.Thread.ProjectID)) {
		return "", ErrUncertain
	}
	return response.Thread.ID, err
}

func TextInput(thread, request, text string) map[string]any {
	return map[string]any{
		"threadId": thread, "clientUserMessageId": request,
		"input": []map[string]any{{"type": "text", "text": text, "text_elements": []any{}}},
	}
}

func FirstMessage(ctx context.Context, call Call, thread, request, text, effort string) (string, error) {
	params := TextInput(thread, request, text)
	if effort != "" {
		params["effort"] = effort
	}
	return StartTurn(ctx, call, params)
}

func StartTurn(ctx context.Context, call Call, params map[string]any) (string, error) {
	var response struct {
		Turn struct {
			ID string `json:"id"`
		} `json:"turn"`
	}
	err := call(ctx, "turn/start", params, &response)
	if err == nil && response.Turn.ID == "" {
		err = ErrUncertain
	}
	return response.Turn.ID, err
}

var ErrQueueUnsupported = errors.New("Codex does not support the native queue")

func Queue(ctx context.Context, call Call, thread, request string, input []map[string]any) error {
	if err := Enqueue(ctx, call, thread, request, input); err != nil {
		return err
	}
	// The host accepted this request. A failed wake-up must never cause a
	// second submission, including when another process owns the writer.
	startIdleQueue(ctx, call, thread)
	return nil
}

// Enqueue asks the current writer to execute the message without loading
// a stored thread into the Proxy's App Server.
func Enqueue(ctx context.Context, call Call, thread, request string, input []map[string]any) error {
	_, err := enqueueSubmission(ctx, call, thread, request, input)
	return err
}

func enqueueSubmission(ctx context.Context, call Call, thread, request string, input []map[string]any) (string, error) {
	var response struct {
		Submission struct {
			ID       string `json:"id"`
			ClientID string `json:"clientUserMessageId"`
		} `json:"queuedSubmission"`
	}
	err := call(ctx, "thread/queue/add", map[string]any{
		"threadId": thread, "clientUserMessageId": request, "input": input,
	}, &response)
	if Unsupported(err) {
		return "", ErrQueueUnsupported
	}
	if err != nil {
		return "", err
	}
	if response.Submission.ID == "" || response.Submission.ClientID != request {
		return "", ErrUncertain
	}
	return response.Submission.ID, nil
}
