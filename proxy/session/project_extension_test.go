package session

import (
	"context"
	"encoding/json"
	"testing"
)

type testExtension struct{ calls int }

func (*testExtension) ProjectCapabilities(context.Context, Project) map[string]any { return nil }
func (x *testExtension) ProjectRequest(_ context.Context, p Project, id, method string, params json.RawMessage) Result {
	x.calls++
	return success(p.ID)
}

func TestProjectExtensionRespectsPairing(t *testing.T) {
	ext := new(testExtension)
	e := Engine{Extension: ext, projects: []Project{{ID: "ok", Path: "/test"}, {ID: "dsh", Host: "dsh", Path: "/test"}}}
	grants := map[string]Grant{"ok": {Read: true, Send: true, Create: true}, "dsh": {Read: true, Send: true, Create: true}}
	call := func(id string, v2 bool) bool {
		data := []byte(`{"method":"projects.extension","params":{"project_id":"` + id + `","method":"test","params":{}}}`)
		return e.Dispatch(context.Background(), "paired", &grants, v2, data).OK
	}
	if !call("ok", true) || call("ok", false) || call("dsh", true) || call("unknown", true) {
		t.Fatal("scope error")
	}
	for _, g := range []Grant{{Read: true}, {Read: true, Send: true}, {Read: true, Create: true}, {}} {
		grants["ok"] = g
		if call("ok", true) {
			t.Fatal("ungranted access")
		}
	}
	if ext.calls != 1 {
		t.Fatal("unexpected extension dispatch")
	}
}
