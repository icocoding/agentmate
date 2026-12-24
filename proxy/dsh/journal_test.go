package dsh

import (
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

func quotedJSON(t *testing.T, value string) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
