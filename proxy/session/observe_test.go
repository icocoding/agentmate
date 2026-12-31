package session

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/icocoding/agentmate/proxy/dsh"
	"github.com/icocoding/agentmate/proxy/localstate"
)

func TestObserveEmptyEngineHasNoTasks(t *testing.T) {
	state, err := localstate.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	engine, err := Open(state, Config{DSH: dsh.Config{Disabled: true}}, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	observed := engine.Observe(context.Background(), "", "")
	if len(observed.Tasks) != 0 {
		t.Fatalf("empty engine listed tasks: %+v", observed.Tasks)
	}
	if observed.Note == "" {
		t.Fatal("empty engine should explain that no sessions are available")
	}
	if observed.Incomplete {
		t.Fatal("empty engine should not mark the snapshot incomplete")
	}
}

func TestObserveReusesUnchangedDSHSessions(t *testing.T) {
	home := t.TempDir()
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dshTestWorkspace(t, home, project, []string{"session-a", "session-b"})
	write := func(id, text string) string {
		dir := filepath.Join(home, "sessions", "--fixture--", id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "session.v4.jsonl")
		header, _ := json.Marshal(map[string]string{"type": "session", "id": id, "cwd": project})
		body := string(header) + "\n" + `{"type":"user/message","seq":2,"data":{"content":[{"type":"text","text":"` + text + `"}]}}` + "\n"
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write("session-a", "alpha")
	changed := write("session-b", "bravo")
	state, err := localstate.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	engine, err := Open(state, Config{DSH: dsh.Config{Home: home}}, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	ctx := context.Background()
	if err := engine.RefreshDesktopProjects(ctx); err != nil {
		t.Fatal(err)
	}
	projectID := dsh.WorkspaceProjectID(home, project)
	first := engine.Observe(ctx, projectID, dshThread(projectID, "session-a"))
	if len(first.Tasks) != 2 || first.Selected == nil || first.Selected.Title != "alpha" {
		t.Fatalf("first observe = %+v selected=%+v", first.Tasks, first.Selected)
	}
	second := engine.Observe(ctx, projectID, dshThread(projectID, "session-b"))
	if second.Selected == nil || second.Selected.Title != "bravo" {
		t.Fatalf("switch selected = %+v", second.Selected)
	}
	header, _ := json.Marshal(map[string]string{"type": "session", "id": "session-b", "cwd": project})
	updated := string(header) + "\n" + `{"type":"user/message","seq":2,"data":{"content":[{"type":"text","text":"bravo"}]}}` + "\n" +
		`{"type":"session/title","seq":3,"data":{"title":"bravo-changed"}}` + "\n"
	if err := os.WriteFile(changed, []byte(updated), 0o600); err != nil {
		t.Fatal(err)
	}
	third := engine.Observe(ctx, projectID, dshThread(projectID, "session-b"))
	if third.Selected == nil || third.Selected.Title != "bravo-changed" {
		t.Fatalf("changed session title = %+v", third.Selected)
	}
	found := false
	for _, task := range third.Tasks {
		if task.Title == "alpha" {
			found = true
		}
	}
	if !found {
		t.Fatal("unchanged session disappeared after incremental refresh")
	}
}
