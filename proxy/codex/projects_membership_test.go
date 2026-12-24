package codex

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDesktopProjectUnassignedThreadUsesPrimaryRootAndAccount(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	dir := func(name string) string {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(p, 0700); err != nil {
			t.Fatal(err)
		}
		return p
	}
	work := dir("WorkBots")
	subfolder := dir("WorkBots/child")
	myWork := dir("MyWork")
	other := dir("Other")
	sharedSecondary := dir("shared-secondary")
	ownedA := dir("owned-a")
	ownedB := dir("owned-b")
	sharedPrimary := dir("shared-primary")
	type object = map[string]any
	native := func(id, project, folder string) Thread { return Thread{ID: id, ProjectID: project, CWD: folder} }
	inAccount := true
	seenScopedOpen := false
	call := func(_ context.Context, method string, input, output any) error {
		params := input.(map[string]any)
		project := func(id string, roots ...string) object {
			rows := make([]object, 0, len(roots))
			for _, root := range roots {
				rows = append(rows, object{"path": root})
			}
			return object{"id": id, "name": id, "roots": rows}
		}
		var result any
		switch method {
		case "project/list":
			result = object{"data": []object{
				project("work", work),
				project("shared-a", ownedA, sharedSecondary),
				project("shared-b", ownedB, sharedSecondary),
				project("mywork", myWork),
				project("aggregate", other, myWork),
				project("shared-primary-a", sharedPrimary),
				project("shared-primary-b", sharedPrimary),
			}}
		case "thread/list":
			if params["currentAccountOnly"] != true || params["archived"] != false {
				t.Fatalf("thread request lost account or archive scope: %v", params)
			}
			threads := []Thread{}
			switch {
			case params["projectId"] == "work":
				threads = []Thread{native("tagged", "work", subfolder)}
			case params["cwd"] == work:
				if _, scoped := params["includedThreadIds"]; scoped {
					seenScopedOpen = true
					if inAccount {
						threads = []Thread{native("old", "", work)}
					}
				} else {
					threads = []Thread{native("old", "", work), native("foreign", "other", work),
						native("nested", "", subfolder), native("tagged", "work", subfolder)}
				}
			case params["cwd"] == sharedSecondary:
				t.Fatal("a shared secondary root requested an unassigned conversation")
			case params["cwd"] == myWork:
				threads = []Thread{native("mywork-old", "", myWork)}
			case params["cwd"] == sharedPrimary:
				threads = []Thread{native("markai-old", "", sharedPrimary)}
			}
			result = object{"data": threads}
		default:
			t.Fatalf("unexpected host RPC %s", method)
		}
		data, err := json.Marshal(result)
		if err != nil {
			return err
		}
		return json.Unmarshal(data, output)
	}
	ctx := context.Background()
	projects, err := DesktopProjects(ctx, call)
	if err != nil {
		t.Fatal(err)
	}
	byID := make(map[string]DesktopProject, len(projects))
	for _, project := range projects {
		byID[project.ID] = project
	}
	threadIDs := func(project DesktopProject) []string {
		members, err := project.Threads(ctx, call)
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]string, 0, len(members))
		for _, member := range members {
			ids = append(ids, member.ID)
		}
		return ids
	}
	if ids := threadIDs(byID["work"]); !reflect.DeepEqual(ids, []string{"tagged", "old"}) {
		t.Fatalf("uniquely owned project roster = %v", ids)
	}
	if ids := threadIDs(byID["mywork"]); !reflect.DeepEqual(ids, []string{"mywork-old"}) {
		t.Fatalf("primary owner roster = %v", ids)
	}
	if byID["aggregate"].ContainsThread(native("mywork-old", "", myWork)) {
		t.Fatal("a secondary root exposed another project's unassigned conversation")
	}
	for _, id := range []string{"shared-a", "shared-b"} {
		if byID[id].ContainsThread(native("shared-old", "", sharedSecondary)) {
			t.Fatal("an ambiguous secondary root exposed an unassigned conversation")
		}
	}
	for _, id := range []string{"shared-primary-a", "shared-primary-b"} {
		if ids := threadIDs(byID[id]); !reflect.DeepEqual(ids, []string{"markai-old"}) {
			t.Fatalf("shared primary owner %s roster = %v", id, ids)
		}
	}
	old := native("old", "", work)
	if ok, err := byID["work"].CanOpenThread(ctx, call, old); !ok || err != nil || !seenScopedOpen {
		t.Fatalf("could not reopen the account's unassigned conversation: %v %v", ok, err)
	}
	inAccount = false
	if ok, err := byID["work"].CanOpenThread(ctx, call, old); ok || err != nil {
		t.Fatalf("another account's thread was accepted: %v %v", ok, err)
	}
}
