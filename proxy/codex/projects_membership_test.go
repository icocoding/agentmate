package codex

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDesktopProjectUnassignedThreadRequiresAnUnambiguousRootAndAccount(t *testing.T) {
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
	shared := dir("shared")
	type object = map[string]any
	native := func(id, project, folder string) Thread { return Thread{ID: id, ProjectID: project, CWD: folder} }
	inAccount := true
	seenScopedOpen := false
	call := func(_ context.Context, method string, input, output any) error {
		params := input.(map[string]any)
		var result any
		switch method {
		case "project/list":
			project := func(id, folder string) object {
				return object{"id": id, "name": id, "roots": []object{{"path": folder}}}
			}
			result = object{"data": []object{project("work", work), project("shared-a", shared), project("shared-b", shared)}}
		case "thread/list":
			if params["currentAccountOnly"] != true || params["archived"] != false {
				t.Fatalf("thread request lost account or archive scope: %v", params)
			}
			threads := []Thread{}
			if params["projectId"] == "work" {
				threads = []Thread{native("tagged", "work", subfolder)}
			} else if params["cwd"] == work {
				if _, scoped := params["includedThreadIds"]; scoped {
					seenScopedOpen = true
					if inAccount {
						threads = []Thread{native("old", "", work)}
					}
				} else {
					threads = []Thread{native("old", "", work), native("foreign", "other", work),
						native("nested", "", subfolder), native("tagged", "work", subfolder)}
				}
			} else if params["cwd"] == shared {
				t.Fatal("ambiguous project root requested an unassigned conversation")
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
	members, err := projects[0].Threads(ctx, call)
	ids := []string{}
	for _, member := range members {
		ids = append(ids, member.ID)
	}
	if err != nil || !reflect.DeepEqual(ids, []string{"tagged", "old"}) {
		t.Fatalf("project roster = %v, error = %v", ids, err)
	}
	for _, project := range projects[1:] {
		if project.ContainsThread(native("shared-old", "", shared)) {
			t.Fatal("an unassigned conversation was exposed through a shared root")
		}
	}
	old := native("old", "", work)
	if ok, err := projects[0].CanOpenThread(ctx, call, old); !ok || err != nil || !seenScopedOpen {
		t.Fatalf("could not reopen the account's unassigned conversation: %v %v", ok, err)
	}
	inAccount = false
	if ok, err := projects[0].CanOpenThread(ctx, call, old); ok || err != nil {
		t.Fatalf("another account's thread was accepted: %v %v", ok, err)
	}
}
