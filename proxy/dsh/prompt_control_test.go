package dsh

import (
	"context"
	"encoding/json"
	"io"
	"testing"
	"time"
)

func TestNativePromptPermissionAndStop(t *testing.T) {
	for _, stopping := range []bool{false, true} {
		name := "approve once"
		if stopping {
			name = "stop during approval"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			reader, writer := io.Pipe()
			defer reader.Close()
			defer writer.Close()
			messages := make(chan map[string]any, 8)
			go func() {
				decoder := json.NewDecoder(reader)
				for {
					var msg map[string]any
					if decoder.Decode(&msg) != nil {
						return
					}
					select {
					case messages <- msg:
					case <-ctx.Done():
						return
					}
				}
			}()
			getMessage := func() map[string]any {
				t.Helper()
				select {
				case message := <-messages:
					return message
				case <-ctx.Done():
					t.Fatal("ACP did not write the expected protocol message")
					return nil
				}
			}
			client := &ACP{ID: "native-fixture", frames: make(chan frame, 8), send: json.NewEncoder(writer)}
			feed := func(raw string) {
				t.Helper()
				var incoming frame
				if err := json.Unmarshal([]byte(raw), &incoming); err != nil {
					t.Fatal(err)
				}
				client.frames <- incoming
			}
			stop := make(chan struct{})
			decisions := make(chan PermissionDecision, 4)
			published := make(chan [2]string, 1)
			dismissed := make(chan string, 1)
			result := make(chan string, 1)
			go func() {
				reason, err := client.WaitPrompt(ctx, 11, &PromptControls{
					Stop: stop, Decisions: decisions,
					Publish: func(id, detail string) bool {
						published <- [2]string{id, detail}
						return true
					},
					Dismiss: func(id string) { dismissed <- id },
				})
				if err != nil {
					result <- err.Error()
					return
				}
				result <- reason
			}()
			feed(`{"method":"session/update","params":{"sessionId":"native-fixture","update":{"sessionUpdate":"tool_call","toolCallId":"tool","title":"List files","rawInput":{"path":"fixture"}}}}`)
			feed(`{"id":81,"method":"session/request_permission","params":{"sessionId":"native-fixture","toolCall":{"toolCallId":"tool"},"options":[{"kind":"allow_once","optionId":"once"},{"kind":"allow_always","optionId":"always"},{"kind":"reject_once","optionId":"no"}]}}`)
			var id string
			select {
			case info := <-published:
				if info[1] != "List files\n{\"path\":\"fixture\"}" {
					t.Fatalf("review lost tool input: %v", info)
				}
				id = info[0]
			case <-ctx.Done():
				t.Fatal("approval was not published")
			}
			if stopping {
				close(stop)
			} else {
				decisions <- PermissionDecision{ID: id, Allow: true}
			}
			response := getMessage()
			outcome := response["result"].(map[string]any)["outcome"].(map[string]any)
			if response["id"] != float64(81) {
				t.Fatalf("approval attached to unexpected ACP request: %v", response)
			}
			if stopping {
				if outcome["outcome"] != "cancelled" {
					t.Fatalf("pending permission was not cancelled: %v", outcome)
				}
				notification := getMessage()
				if notification["method"] != "session/cancel" ||
					notification["params"].(map[string]any)["sessionId"] != "native-fixture" {
					t.Fatalf("stop reached the wrong native session: %v", notification)
				}
				feed(`{"id":11,"result":{"stopReason":"cancelled"}}`)
			} else {
				if outcome["outcome"] != "selected" || outcome["optionId"] != "once" {
					t.Fatalf("approval did not use the one-shot native option: %v", outcome)
				}
				feed(`{"id":82,"method":"session/request_permission","params":{"sessionId":"native-fixture","toolCall":{"toolCallId":"tool"},"options":[{"kind":"allow_once","optionId":"once"},{"kind":"reject_once","optionId":"no"}]}}`)
				next := getMessage()["result"].(map[string]any)["outcome"].(map[string]any)
				if next["optionId"] != "no" {
					t.Fatalf("a repeat permission without new tool arguments was not rejected: %v", next)
				}
				feed(`{"id":11,"result":{"stopReason":"end_turn"}}`)
			}
			select {
			case actual := <-result:
				if stopping && actual != "cancelled" || !stopping && actual != "end_turn" {
					t.Fatalf("unexpected native stop reason: %s", actual)
				}
			case <-ctx.Done():
				t.Fatal("prompt did not finish")
			}
			select {
			case cleared := <-dismissed:
				if cleared != id {
					t.Fatal("the wrong permission was cleared")
				}
			default:
				t.Fatal("the pending permission was retained")
			}
		})
	}
}
