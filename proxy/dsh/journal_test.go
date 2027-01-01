package dsh

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestReadSessionModelSettings(t *testing.T) {
	tests := []struct {
		name          string
		events        string
		wantModel     string
		wantReasoning string
	}{
		{
			name:          "request header is the only settings event",
			events:        `{"type":"request/header","seq":2,"data":{"reason":"initial","header":{"config":{"provider":"tencent-ai","model":"hy4","reasoningEffort":"high"}}}}`,
			wantModel:     "hy4",
			wantReasoning: "high",
		},
		{
			name: "latest request header overrides earlier selection events",
			events: `{"type":"model/selection","seq":2,"data":{"model":"gpt-6.2-sol","reasoningEffort":"medium"}}
{"type":"request/header","seq":3,"data":{"reason":"change","header":{"config":{"model":"hy4","reasoningEffort":"high"}}}}`,
			wantModel:     "hy4",
			wantReasoning: "high",
		},
		{
			name:          "model selection remains supported",
			events:        `{"type":"model/selection","seq":2,"data":{"model":"deepseek-flash","reasoningEffort":"off"}}`,
			wantModel:     "deepseek-flash",
			wantReasoning: "off",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			project, err := filepath.EvalSymlinks(dir)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "session.v4.jsonl")
			contents := `{"type":"session","id":"session-test","cwd":` + quotedJSON(t, dir) + `,"origin":"desktop"}` + "\n" + test.events + "\n"
			if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
				t.Fatal(err)
			}
			row, err := readSession(path, project, func(id string) bool { return id == "session-test" }, false)
			if err != nil {
				t.Fatal(err)
			}
			if row.Model != test.wantModel || row.Effort != test.wantReasoning {
				t.Fatalf("model settings = (%q, %q), want (%q, %q)", row.Model, row.Effort, test.wantModel, test.wantReasoning)
			}
		})
	}
}

func TestReadSessionLastTurnFailure(t *testing.T) {
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(project, "session.jsonl")
	log := `{"type":"session","id":"session-test","cwd":` + quotedJSON(t, project) + "}\n"
	log += `{"type":"turn/start","data":{"turn":1}}` + "\n"
	log += `{"type":"turn/end","data":{"turn":1,"reason":{"kind":"error"}}}` + "\n"
	for _, failed := range []bool{true, false} {
		if err := os.WriteFile(path, []byte(log), 0600); err != nil {
			t.Fatal(err)
		}
		row, err := readSession(path, project, func(id string) bool { return id == "session-test" }, false)
		if err != nil || row.LastTurnFailed != failed {
			t.Fatalf("last turn failed = %v, want %v, err = %v", row.LastTurnFailed, failed, err)
		}
		log += `{"type":"turn/start","data":{"turn":2}}` + "\n"
		log += `{"type":"turn/end","data":{"turn":2,"reason":{"kind":"completed"}}}` + "\n"
	}
}

func TestReadSessionPendingDesktopApproval(t *testing.T) {
	dir := t.TempDir()
	project, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "session.v4.jsonl")
	header := `{"type":"session","id":"session-test","cwd":` + quotedJSON(t, dir) + `,"origin":"desktop"}` + "\n"
	asked := `{"type":"turn/start","seq":2,"data":{"turn":1}}
{"type":"approval/asked","seq":3,"data":{"id":"ask-1","toolName":"bash","callId":"call-1","reason":"escalate sandbox"}}
`
	if err := os.WriteFile(path, []byte(header+asked), 0o600); err != nil {
		t.Fatal(err)
	}
	row, err := readSession(path, project, func(id string) bool { return id == "session-test" }, false)
	if err != nil {
		t.Fatal(err)
	}
	if row.PendingApprovals != 1 || row.OpenTurn != "1" {
		t.Fatalf("pending approval = (%d, %q), want (1, \"1\")", row.PendingApprovals, row.OpenTurn)
	}
	decided := asked + `{"type":"approval/decided","seq":4,"data":{"id":"ask-1","outcome":"allowed-once"}}` + "\n"
	if err := os.WriteFile(path, []byte(header+decided), 0o600); err != nil {
		t.Fatal(err)
	}
	row, err = readSession(path, project, func(id string) bool { return id == "session-test" }, false)
	if err != nil {
		t.Fatal(err)
	}
	if row.PendingApprovals != 0 {
		t.Fatalf("decided approval still pending: %d", row.PendingApprovals)
	}
}

func TestSessionIndexesSkipUnchangedJournalParse(t *testing.T) {
	home := t.TempDir()
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "storages"), 0o700); err != nil {
		t.Fatal(err)
	}
	roster := `{"unit":{"name":"workspace","version":2},"global":{"workspaceIds":["fixture"]},"tables":{"workspaces":{"fixture":{"path":` + quotedJSON(t, project) + `,"title":"fixture","sessionIds":["session-a","session-b"]}}}}`
	if err := os.WriteFile(filepath.Join(home, "storages", "workspace.json"), []byte(roster), 0o600); err != nil {
		t.Fatal(err)
	}
	write := func(id, text string) {
		dir := filepath.Join(home, "sessions", "--fixture--", id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		body := `{"type":"session","id":"` + id + `","cwd":` + quotedJSON(t, project) + `,"origin":"desktop"}` + "\n" +
			`{"type":"user/message","seq":2,"data":{"content":[{"type":"text","text":"` + text + `"}]}}` + "\n"
		if err := os.WriteFile(filepath.Join(dir, "session.v4.jsonl"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("session-a", "first")
	write("session-b", "second")
	cfg := Config{Home: home}
	indexes, err := cfg.SessionIndexes(context.Background(), project, nil)
	if err != nil || len(indexes) != 2 {
		t.Fatalf("indexes = (%d, %v), want 2", len(indexes), err)
	}
	row, err := cfg.ReadSession(context.Background(), project, "session-b", nil, false)
	if err != nil || row.Title != "second" {
		t.Fatalf("directed read = (%q, %v), want second", row.Title, err)
	}
	odd := filepath.Join(home, "sessions", "--fixture--", "native-log-directory")
	if err := os.MkdirAll(odd, 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"type":"session","id":"session-a","cwd":` + quotedJSON(t, project) + `,"origin":"desktop"}` + "\n" +
		`{"type":"user/message","seq":2,"data":{"content":[{"type":"text","text":"moved"}]}}` + "\n"
	if err := os.WriteFile(filepath.Join(odd, "session.v4.jsonl"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	row, err = cfg.ReadSession(context.Background(), project, "session-a", nil, false)
	if err != nil || row.ID != "session-a" {
		t.Fatalf("session in an alternate directory = (%q, %v)", row.ID, err)
	}
}

func quotedJSON(t *testing.T, value string) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
