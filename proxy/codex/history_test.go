package codex

import (
	"context"
	"encoding/json"
	"testing"
)

func TestHistoryDecodesStringAndObjectContent(t *testing.T) {
	call := func(_ context.Context, method string, _, output any) error {
		if method != "thread/items/list" {
			t.Fatalf("unexpected method %s", method)
		}
		result := map[string]any{"data": []map[string]any{
			{"turnId": "turn-1", "item": map[string]any{"id": "reasoning-1", "type": "reasoning", "content": []string{"checking the log", "checking the parser"}}},
			{"turnId": "turn-1", "item": map[string]any{"id": "message-1", "type": "agentMessage", "text": "Done", "content": []map[string]any{{"type": "text", "text": "Done"}}}},
		}}
		data, err := json.Marshal(result)
		if err != nil {
			return err
		}
		return json.Unmarshal(data, output)
	}
	page, err := History(context.Background(), call, "thread-1", "", 25)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Data) != 2 {
		t.Fatalf("item count = %d, want 2", len(page.Data))
	}
	reasoning := page.Data[0].Item
	if len(reasoning.Content) != 2 || reasoning.Content[0] != (Content{Type: "text", Text: "checking the log"}) || reasoning.Content[1].Text != "checking the parser" {
		t.Fatalf("string content = %#v", reasoning.Content)
	}
	message := page.Data[1].Item
	if message.Text != "Done" || len(message.Content) != 1 || message.Content[0] != (Content{Type: "text", Text: "Done"}) {
		t.Fatalf("object content = %#v, text = %q", message.Content, message.Text)
	}
}
