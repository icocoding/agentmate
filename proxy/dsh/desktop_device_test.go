package dsh

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/icocoding/agentmate/proxy/localstate"
	"github.com/gorilla/websocket"
)

func TestRegisterExistingDesktopDevice(t *testing.T) {
	const cookie = "v2.Zml4dHVyZQ.AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	var presence atomic.Bool
	requests := make(chan string, 2)
	recognition := make(chan string, 1)
	upgrader := websocket.Upgrader{}
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := "http://" + r.Host
		got, err := r.Cookie(RemoteCookieName(origin))
		if err != nil || got.Value != cookie || r.Header.Get("Origin") != origin {
			t.Error("device registration did not use the paired listener and credential")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/remote.mux":
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				t.Error(err)
				return
			}
			defer conn.Close()
			var open struct{ Type, Endpoint, StreamID string }
			if err := conn.ReadJSON(&open); err != nil ||
				open.Type != "open" || open.Endpoint != "deviceHub/presence" {
				t.Errorf("unexpected presence request: %+v, %v", open, err)
				return
			}
			presence.Store(true)
			defer presence.Store(false)
			if err := conn.WriteJSON(map[string]any{
				"type": "item", "streamId": open.StreamID,
				"value": map[string]string{"recognition": desktopProfileSource},
			}); err != nil {
				t.Error(err)
				return
			}
			_, _, _ = conn.ReadMessage()
		case "/api/deviceHub/reportRecognition", "/api/deviceHub/reportBrowserDetails":
			var wire struct {
				Type, RPCID, Method string
				Payload             struct {
					Args struct {
						Source, Evidence string
						Details          struct {
							Browser struct{ Name string }
						}
					}
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&wire); err != nil ||
				wire.Type != "client-request" || r.URL.Path != "/api/"+wire.Method || !presence.Load() {
				t.Errorf("invalid device registration request: %+v, %v", wire, err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if wire.Method == "deviceHub/reportRecognition" {
				if wire.Payload.Args.Source != desktopProfileSource || !desktopProfileKey.MatchString(wire.Payload.Args.Evidence) {
					t.Error("invalid local device profile")
				}
				recognition <- wire.Payload.Args.Evidence
			} else if wire.Payload.Args.Details.Browser.Name != "Agma Proxy" {
				t.Error("device should be identified as Agma Proxy")
			}
			requests <- wire.Method
			json.NewEncoder(w).Encode(map[string]any{
				"type": "server-response", "rpcId": wire.RPCID,
				"result": map[string]bool{"ok": true},
			})
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer host.Close()

	state := t.TempDir()
	grant := RemoteGrant{Origin: host.URL, Value: cookie, Expires: time.Now().Add(time.Hour)}
	if err := localstate.SaveFile(filepath.Join(state, DesktopRemoteFile), grant); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := PairDesktopCommand(context.Background(), []string{"--register-device", "--state-dir", state}, &output, ""); err != nil {
		t.Fatal(err)
	}
	if got := []string{<-requests, <-requests}; !reflect.DeepEqual(got, []string{"deviceHub/reportRecognition", "deviceHub/reportBrowserDetails"}) {
		t.Fatalf("unexpected device request order: %v", got)
	}
	if got := <-recognition; got != grant.deviceProfile() || strings.Contains(output.String(), got) {
		t.Fatal("registration did not retain the existing private device profile")
	}
	existing, _, err := LoadDesktopRemote(state)
	if err != nil || existing.Value != grant.Value || existing.DeviceProfile != "" {
		t.Fatalf("registering unexpectedly changed the pairing: %v", err)
	}
}
