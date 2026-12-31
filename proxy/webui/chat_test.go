package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/icocoding/agentmate/proxy/session"
)

func TestChatPageShowsSidebarAndConversation(t *testing.T) {
	observed := session.Observation{
		Tasks: []session.ObservedTask{
			{ProjectID: "p1", Project: "AgentMate", Host: "dsh", ThreadID: "t1", Title: "会话一", Status: "approval"},
			{ProjectID: "p1", Project: "AgentMate", Host: "dsh", ThreadID: "t2", Title: "会话二", Status: "idle"},
		},
	}
	raw := []map[string]any{{"id": "1", "role": "user", "text": "你好"}}
	w := httptest.NewRecorder()
	WriteChat(w, http.StatusOK, ChatPageFrom("Agma 社区版", true, observed, "p1", "t1", "", false, raw, ChatSettings{}))
	body := w.Body.String()
	for _, text := range []string{
		"会话一", "会话二", `href="/chat?project=p1&amp;thread=t1"`, `aria-label="消息记录"`,
		"你好", `action="/chat/send"`, `src="/assets/chat.js"`, `src="/assets/chat-marked.js"`,
	} {
		if !strings.Contains(body, text) {
			t.Errorf("chat page is missing %q", text)
		}
	}
}
