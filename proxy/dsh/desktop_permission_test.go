package dsh

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/icocoding/agentmate/proxy/localstate"
)

func TestDesktopPermissionCatalogAndSet(t *testing.T) {
	const cookie = "v2.Zml4dHVyZQ.AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	type wireRequest struct {
		Type, RPCID, Method string
		Payload             struct {
			Args map[string]json.RawMessage
		}
	}
	setCalled := false
	desktop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := "http://" + r.Host
		credential, err := r.Cookie(RemoteCookieName(origin))
		if err != nil || credential.Value != cookie || r.Header.Get("Origin") != origin {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var wire wireRequest
		if json.NewDecoder(r.Body).Decode(&wire) != nil || wire.Type != "client-request" || DesktopRequestID(wire.RPCID) == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch {
		case r.URL.Path == "/api/permissionPresets/catalog" && wire.Method == "permissionPresets/catalog":
			json.NewEncoder(w).Encode(map[string]any{
				"type": "server-response", "rpcId": wire.RPCID,
				"result": map[string]any{"ok": true, "value": map[string]any{"options": []map[string]string{
					{"value": "read-only", "name": "read-only"},
					{"value": "workspace-write", "name": "workspace-write"},
					{"value": "danger-full-access", "name": "danger-full-access"},
				}}},
			})
		case r.URL.Path == "/api/permissionPresets/set" && wire.Method == "permissionPresets/set":
			var request struct{ SessionID, Preset string }
			if json.Unmarshal(wire.Payload.Args["request"], &request) != nil || request.SessionID != "session-desktop" || request.Preset != "read-only" {
				t.Error("Desktop received the wrong permission request")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			setCalled = true
			json.NewEncoder(w).Encode(map[string]any{
				"type": "server-response", "rpcId": wire.RPCID,
				"result": map[string]any{"ok": true, "value": map[string]string{"currentValue": "read-only"}},
			})
		default:
			t.Errorf("unexpected Desktop RPC %s %s", r.URL.Path, wire.Method)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer desktop.Close()
	state, err := localstate.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	if err := state.Save(DesktopRemoteFile, RemoteGrant{Origin: desktop.URL, Value: cookie, Expires: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	options, err := DesktopPermissionOptions(context.Background(), state.Path)
	if err != nil {
		t.Fatal(err)
	}
	values := make([]string, len(options))
	for i, option := range options {
		values[i] = option.Value
	}
	if want := []string{"read-only", "workspace-write", "danger-full-access"}; !reflect.DeepEqual(values, want) {
		t.Fatalf("permission catalog = %v, want %v", values, want)
	}
	current, err := SetDesktopPermission(context.Background(), state.Path, "session-desktop", "read-only")
	if err != nil || current != "read-only" || !setCalled {
		t.Fatalf("permission set = %q, called=%v, error=%v", current, setCalled, err)
	}
}
