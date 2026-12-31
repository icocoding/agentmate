package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/icocoding/agentmate/proxy/session"
)

func TestTaskPageShowsEmptyAndSelectedProgress(t *testing.T) {
	empty := httptest.NewRecorder()
	WriteTasks(empty, http.StatusOK, TaskPageFrom("Agma 社区版", true, "", "", "", session.Observation{
		Note: "当前没有可观察的会话。",
	}))
	body := empty.Body.String()
	for _, text := range []string{"任务观察", "当前没有可观察的会话。", "会话队列", `href="/tasks"`, "aria-current=\"page\"", `src="/assets/tasks.js"`} {
		if !strings.Contains(body, text) {
			t.Errorf("empty task page is missing %q", text)
		}
	}

	page := httptest.NewRecorder()
	WriteTasks(page, http.StatusOK, TaskPageFrom("Agma 社区版", true, "default", "thread-1", "", session.Observation{
		Counts: session.ObservationCounts{Total: 1, Active: 1},
		Tasks: []session.ObservedTask{{
			ProjectID: "default", Project: "AgentMate", Host: "codex", ThreadID: "thread-1",
			Title: "观察面板", Status: "running",
		}},
		Selected: &session.ObservedTask{
			ProjectID: "default", Project: "AgentMate", Host: "codex", ThreadID: "thread-1",
			Title: "观察面板", Status: "running", Model: "gpt", Effort: "high",
		},
		Events: []session.ObservedEvent{{Role: "activity", Kind: "command", Status: "inProgress", Preview: "go test ./proxy/session"}},
		Receipts: []session.ObservedReceipt{{
			RequestID: "abcdef0123456789abcdef0123456789", ProjectID: "default", Method: "messages.send", State: "queued",
		}},
	}))
	body = page.Body.String()
	for _, text := range []string{"观察面板", "运行中", "正在执行", "正在执行命令", "go test ./proxy/session", "排队中", "abcdef01", "此刻"} {
		if !strings.Contains(body, text) {
			t.Errorf("selected task page is missing %q", text)
		}
	}
}
