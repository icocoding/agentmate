package lan

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/icocoding/agentmate/proxy/codex"
	"github.com/icocoding/agentmate/proxy/localstate"
	"github.com/icocoding/agentmate/proxy/session"
)

type fields map[string]any

type fakeHost struct {
	mu             sync.Mutex
	threads        map[string]codex.Thread
	projects       []fields
	history        map[string][]fields
	hostRequests   map[string][]fields
	hostResponses  map[int]fields
	queued         map[string][]fields
	lastPermission string
	writes         int
	creates        int
	partial        bool
	unknown        bool
}

func (f *fakeHost) server() *httptest.Server {
	listener := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture-host" {
			w.WriteHeader(401)
			return
		}
		upgrader := websocket.Upgrader{}
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		for {
			var req struct {
				ID     *int
				Method string
				Params fields
				Result fields
			}
			if err := ws.ReadJSON(&req); err != nil {
				return
			}
			if req.ID == nil {
				continue
			}
			f.mu.Lock()
			if req.Method == "" {
				if f.hostResponses != nil {
					f.hostResponses[*req.ID] = req.Result
				}
				f.mu.Unlock()
				continue
			}
			result := fields{}
			failure := fields{}
			thread, _ := req.Params["threadId"].(string)
			request, _ := req.Params["clientUserMessageId"].(string)
			switch req.Method {
			case "initialize":
			case "project/list":
				result["data"] = append([]fields{}, f.projects...)
			case "thread/list":
				rows := []codex.Thread{}
				if allowed, ok := req.Params["includedThreadIds"].([]any); ok {
					for _, id := range allowed {
						if thread, ok := f.threads[id.(string)]; ok {
							rows = append(rows, thread)
						}
					}
				} else if project, ok := req.Params["projectId"].(string); ok {
					for _, thread := range f.threads {
						if thread.ProjectID == project {
							rows = append(rows, thread)
						}
					}
				} else if cwd, ok := req.Params["cwd"].(string); ok {
					for _, thread := range f.threads {
						if thread.CWD == cwd {
							rows = append(rows, thread)
						}
					}
				} else if req.Params["cwd"] != nil {
					rows = append(rows, f.threads["desktop-synced"])
				}
				result["data"] = rows
			case "permissionProfile/list":
				result["data"] = []fields{{"id": ":workspace", "allowed": true}, {"id": ":danger-full-access", "allowed": true}}
			case "config/read":
				result["config"] = fields{"model": "fixture-default", "sandbox_mode": "workspace-write",
					"approval_policy": "on-request", "approvals_reviewer": "user"}
			case "model/list":
				result["data"] = []fields{
					{"model": "fixture-default", "displayName": "Fixture Default", "isDefault": true},
					{"model": "fixture-option", "displayName": "Fixture Option", "supportedReasoningEfforts": []fields{{"reasoningEffort": "high"}}},
					{"model": "fixture-hidden", "displayName": "Fixture Hidden", "hidden": true},
				}
			case "thread/read", "thread/resume":
				if req.Method == "thread/read" {
					for _, request := range f.hostRequests[thread] {
						_ = ws.WriteJSON(request)
					}
					delete(f.hostRequests, thread)
				}
				result["thread"] = f.threads[thread]
				if req.Method == "thread/resume" {
					if len(req.Params) != 2 || req.Params["excludeTurns"] != true {
						failure = fields{"code": -32602, "message": "unexpected resume override"}
					}
					result["sandbox"] = fields{"type": "readOnly"}
					result["approvalPolicy"] = "never"
				}
			case "thread/items/list":
				items := f.history[thread]
				if len(items) == 0 {
					items = []fields{}
				}
				result["data"] = items
			case "thread/items/read":
				rows := []fields{}
				ids, _ := req.Params["itemIds"].([]any)
				for _, entry := range f.history[thread] {
					item, _ := entry["item"].(fields)
					for _, id := range ids {
						if item["id"] == id && entry["turnId"] == req.Params["turnId"] {
							rows = append(rows, entry)
						}
					}
				}
				result["data"] = rows
			case "thread/turns/list":
				turns := []fields{}
				if f.threads[thread].Status.Type == "active" {
					turns = append(turns, fields{"id": "active-turn-id", "status": "inProgress"})
				}
				result["data"] = turns
			case "turn/interrupt":
				if req.Params["turnId"] != "active-turn-id" || f.threads[thread].Status.Type != "active" {
					failure = fields{"code": -32602, "message": "wrong target turn"}
					break
				}
				native := f.threads[thread]
				native.Status.Type = "idle"
				f.threads[thread] = native

			case "thread/queue/list":
				result["data"] = append([]fields{}, f.queued[thread]...)
			case "thread/queue/update", "thread/queue/delete":
				result["deleted"] = false
				for i, entry := range f.queued[thread] {
					if entry["id"] != req.Params["queuedSubmissionId"] {
						continue
					}
					if req.Method == "thread/queue/update" {
						entry["input"] = req.Params["input"]
						result["queuedSubmission"] = entry
					} else {
						f.queued[thread] = append(f.queued[thread][:i], f.queued[thread][i+1:]...)
						result["deleted"] = true
					}
					break
				}
			case "thread/start":
				f.creates++
				id := fmt.Sprintf("native-%d", f.creates)
				created := codex.Thread{ID: id, CWD: req.Params["cwd"].(string), Status: codex.ThreadStatus{Type: "idle"}}
				created.Model, _ = req.Params["model"].(string)
				created.ProjectID, _ = req.Params["projectId"].(string)
				f.threads[id] = created
				result["thread"] = created
			case "thread/settings/update":
				native := f.threads[thread]
				if model, ok := req.Params["model"].(string); ok {
					native.Model = model
				}
				if effort, ok := req.Params["effort"].(string); ok {
					native.ReasoningEffort = effort
				}
				if profile, ok := req.Params["permissions"].(string); ok {
					f.lastPermission = profile
				}
				f.threads[thread] = native
			case "turn/start", "thread/queue/add", "turn/steer":
				if req.Method == "thread/queue/add" && f.threads[thread].Status.Type == "active" {
					entry := fields{"id": "queue-" + request, "clientUserMessageId": request, "input": req.Params["input"]}
					f.queued[thread] = append(f.queued[thread], entry)
					result["queuedSubmission"] = entry
					break
				}
				if req.Method == "turn/steer" && req.Params["expectedTurnId"] != "active-turn-id" {
					failure = fields{"code": -32602, "message": "wrong target turn"}
					break
				}
				if req.Method == "turn/start" {
					f.lastPermission, _ = req.Params["permissions"].(string)
				}
				if f.partial {
					f.partial = false
					failure = fields{"code": -32602, "message": "synthetic rejection"}
					break
				}
				native := f.threads[thread]
				if model, ok := req.Params["model"].(string); ok {
					native.Model = model
				}
				if effort, ok := req.Params["effort"].(string); ok {
					native.ReasoningEffort = effort
				}
				f.threads[thread] = native
				f.writes++
				turn := fmt.Sprintf("turn-%d", f.writes)
				if req.Method == "turn/steer" {
					turn = "active-turn-id"
				}
				input := req.Params["input"].([]any)
				text, _ := input[0].(map[string]any)["text"].(string)
				add := func(item fields) {
					f.history[thread] = append([]fields{{"turnId": turn, "item": item}}, f.history[thread]...)
				}
				user := fields{"type": "userMessage", "id": "question", "content": input, "clientId": request}
				if f.unknown {
					delete(user, "clientId")
					user["clientUserMessageId"] = request
				}
				add(user)
				if f.unknown {
					f.unknown = false
					// Keep a dispatch with an unobservable outcome for a separate check.
					if strings.Contains(text, "unobservable") {
						f.history[thread] = f.history[thread][1:]
					}
					f.mu.Unlock()
					return
				}
				add(fields{"type": "agentMessage", "id": "answer", "text": "fixture reply", "phase": "final_answer"})
				result = fields{"turnId": turn, "turn": fields{"id": turn}, "queuedSubmission": fields{"id": "queue-" + turn, "clientUserMessageId": request}}
			default:
				failure = fields{"code": -32601, "message": "unsupported fixture method"}
			}
			reply := fields{"id": req.ID, "result": result}
			if len(failure) != 0 {
				delete(reply, "result")
				reply["error"] = failure
			}
			err = ws.WriteJSON(reply)
			f.mu.Unlock()
			if err != nil {
				return
			}
		}
	}))
	return listener
}

type testRequest struct {
	status int
	result map[string]any
	err    error
}

func ask(client *http.Client, origin, token, path string, p fields, drop bool) testRequest {
	method := http.MethodGet
	var body io.Reader
	if p != nil {
		method = http.MethodPost
		data, _ := json.Marshal(p)
		body = strings.NewReader(string(data))
	}
	r, _ := http.NewRequest(method, origin+path, body)
	r.Header.Set("Authorization", "Bearer "+token)
	if drop {
		r.Header.Set("X-Fixture-Drop", "1")
	}
	res, err := client.Do(r)
	if err != nil {
		return testRequest{err: err}
	}
	defer res.Body.Close()
	var decoded map[string]any
	err = json.NewDecoder(res.Body).Decode(&decoded)
	return testRequest{status: res.StatusCode, result: decoded, err: err}
}

func (r testRequest) code() string {
	if o, ok := r.result["error"].(map[string]any); ok {
		return fmt.Sprint(o["code"])
	}
	return ""
}
func (r testRequest) data() map[string]any {
	x, _ := r.result["result"].(map[string]any)
	return x
}

func TestRelayBridgeProtectsPairedTLSRequest(t *testing.T) {
	disk, err := localstate.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer disk.Close()
	identity, cert, err := loadLANIdentity(disk, netip.MustParseAddr("127.0.0.1"))
	if err != nil {
		t.Fatal(err)
	}
	token, err := lanToken()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := wireEncoding.DecodeString(token)
	if err != nil {
		t.Fatal(err)
	}
	const device = "1234567890abcdef"
	if err := disk.Save("lan-devices.json", map[string]lanDevice{device: {Digest: lanDigest(raw), UseProxyProjects: true}}); err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	engine, err := session.Open(disk, session.Config{Projects: []session.Project{{ID: "workspace", Label: "Test", Path: project}}}, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	svc, err := newLANService(disk, engine, identity.Cert, "fixture", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	svc.bridge = func(_ context.Context, proxy, peer string, access session.RelayAccess, body []byte) session.Result {
		calls++
		if peer != device || proxy != lanDigest(identity.Cert) || !access.Project("workspace", project, true, true) || access.Project("workspace", t.TempDir(), true, true) {
			t.Error("pairing scope lost")
		}
		return session.Result{OK: true, Value: map[string]string{"proxy_id": proxy}}
	}
	server := httptest.NewUnstartedServer(svc)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}
	server.StartTLS()
	defer server.Close()
	root, err := x509.ParseCertificate(identity.Cert)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(root)
	client := &http.Client{Timeout: time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
	defer client.CloseIdleConnections()
	probe := fields{"method": "route.probe", "params": fields{}}
	if r := ask(client, server.URL, token, lanV2, probe, false); r.err != nil || r.data()["proxy_id"] != lanDigest(identity.Cert) {
		t.Fatalf("probe failed: %v", r.err)
	}
	if r := ask(client, server.URL, token, lanAPI+"/request", probe, false); r.result["ok"] == true {
		t.Fatal("legacy endpoint accepted bridge")
	}
	if err := svc.revoke(device); err != nil {
		t.Fatal(err)
	}
	if r := ask(client, server.URL, token, lanV2, probe, false); r.status != http.StatusUnauthorized || calls != 1 {
		t.Fatal("revoked device accessed route")
	}
	untrusted := &http.Client{Timeout: time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: x509.NewCertPool()}}}
	defer untrusted.CloseIdleConnections()
	if r := ask(untrusted, server.URL, token, lanV2, probe, false); r.err == nil {
		t.Fatal("unexpected TLS trust")
	}
}

func TestMovingLANKeepsInterfaceScope(t *testing.T) {
	prior := netip.MustParseAddr("192.168.1.5")
	next := netip.MustParseAddr("192.168.1.8")
	other := netip.MustParseAddr("10.0.0.2")
	if nextAddress(prior, []netip.Addr{prior, next}) != prior || nextAddress(prior, []netip.Addr{next}) != next ||
		nextAddress(prior, nil).IsValid() || nextAddress(prior, []netip.Addr{other, next}).IsValid() {
		t.Fatal("address change selected an ambiguous bind")
	}
}

func TestLANAddressChangeKeepsDeviceAuthorization(t *testing.T) {
	disk, err := localstate.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer disk.Close()
	oldAddress := netip.MustParseAddr("192.168.10.31")
	old, _, err := loadLANIdentity(disk, oldAddress)
	if err != nil {
		t.Fatal(err)
	}
	const deviceID = "1234567890abcdef"
	token, err := lanToken()
	if err != nil {
		t.Fatal(err)
	}
	secret, err := wireEncoding.DecodeString(token)
	if err != nil {
		t.Fatal(err)
	}
	if err := disk.Save("lan-devices.json", map[string]lanDevice{
		deviceID: {Digest: lanDigest(secret), Label: "fixture"},
	}); err != nil {
		t.Fatal(err)
	}
	address := netip.MustParseAddr("192.168.10.32")
	identity, certificate, err := loadLANIdentity(disk, address)
	if err != nil {
		t.Fatal(err)
	}
	if lanDigest(identity.Cert) != lanDigest(old.Cert) || identity.Address != address.String() {
		t.Fatal("address change did not retain the pairing root")
	}
	leaf, err := x509.ParseCertificate(certificate.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if leaf.VerifyHostname(oldAddress.String()) == nil {
		t.Fatal("the new server certificate still validates the old IP")
	}
	root, err := x509.ParseCertificate(old.Cert)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(root)
	svc, err := newLANService(disk, nil, identity.Cert, "Fixture Mac", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(svc)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS13}
	server.StartTLS()
	defer server.Close()
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: address.String()},
	}}
	defer client.CloseIdleConnections()
	request, err := http.NewRequest(http.MethodGet, server.URL+lanAPI+"/device", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var status fields
	if err := json.NewDecoder(response.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 200 || status["device_id"] != deviceID || status["proxy_id"] != lanDigest(old.Cert) {
		t.Fatalf("existing authorization did not survive the new endpoint: %d %v", response.StatusCode, status)
	}
}

const nativePreviewPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGP4z8AAAAMBAQDJ/pLvAAAAAElFTkSuQmCC"

func TestWriterOwnerListPages(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{"00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002", "00000000-0000-0000-0000-000000000003"}
	f := &fakeHost{threads: map[string]codex.Thread{}}
	config := session.Config{Projects: []session.Project{{ID: "a", Path: dir, Label: "A"}}}
	for i, id := range ids {
		f.threads[id] = codex.Thread{ID: id, CWD: dir, Status: codex.ThreadStatus{Type: "notLoaded"}}
		config.Threads = append(config.Threads, session.ThreadGrant{ID: id, Project: "a", Read: i < 2})
	}
	server := f.server()
	defer server.Close()
	token := filepath.Join(dir, "token")
	if err := os.WriteFile(token, []byte("fixture-host"), 0600); err != nil {
		t.Fatal(err)
	}
	config.Host = codex.HostConfig{URL: "ws" + strings.TrimPrefix(server.URL, "http"), TokenFile: token}
	state, err := localstate.Open(filepath.Join(dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	e, err := session.Open(state, config, "fixture-cursors")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	cursor := ""
	for i := 0; i < 2; i++ {
		data, _ := json.Marshal(fields{"method": "threads.list", "params": fields{"project_id": "a", "limit": 1, "cursor": cursor}})
		result := e.Dispatch(context.Background(), "fixture", nil, false, data)
		if !result.OK {
			t.Fatal(result.Error)
		}
		listing := result.Value.(map[string]any)
		rows := listing["threads"].([]map[string]any)
		if len(rows) != 1 || rows[0]["id"] != ids[i] || rows[0]["run_status"] != "not_loaded" || (runtime.GOOS == "darwin" && rows[0]["writer_owner"] != "unknown") {
			t.Fatalf("incorrect page: %v", rows)
		}
		cursor, _ = listing["next_cursor"].(string)
		if (cursor != "") != (i == 0) {
			t.Fatal("incorrect cursor")
		}
	}
	if !f.count(0, 0) {
		t.Fatal("list mutated a thread")
	}
}

func TestDirectHTTPSAuthorizationAndRecovery(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DSH_HOME", filepath.Join(dir, "empty-dsh"))
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for _, d := range []string{a, b} {
		if err := os.Mkdir(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	f := &fakeHost{threads: map[string]codex.Thread{
		"desktop-synced": {ID: "desktop-synced", CWD: a, CreatedAt: time.Now().Unix(), Originator: "Codex Desktop", Status: codex.ThreadStatus{Type: "idle"}},
		"existing-a":     {ID: "existing-a", CWD: a, Status: codex.ThreadStatus{Type: "idle"}},
		"existing-b":     {ID: "existing-b", CWD: b, Status: codex.ThreadStatus{Type: "idle"}},
		"read-only-a":    {ID: "read-only-a", CWD: a, Status: codex.ThreadStatus{Type: "idle"}},
		"wrong-context":  {ID: "wrong-context", CWD: b, Status: codex.ThreadStatus{Type: "idle"}},
		"active-a":       {ID: "active-a", CWD: a, Status: codex.ThreadStatus{Type: "active"}},
	}, history: map[string][]fields{}, queued: map[string][]fields{}}
	fixture := f.server()
	defer fixture.Close()
	tokenPath := filepath.Join(dir, "token")
	if err := os.WriteFile(tokenPath, []byte("fixture-host"), 0600); err != nil {
		t.Fatal(err)
	}
	syncSince := time.Now().Add(-time.Hour)
	config := session.Config{Host: codex.HostConfig{URL: "ws" + strings.TrimPrefix(fixture.URL, "http"), TokenFile: tokenPath},
		Projects: []session.Project{{ID: "a", Label: "Synthetic A", Path: a, DesktopSyncSince: &syncSince}, {ID: "b", Label: "Synthetic B", Path: b, NoCreate: true}},
		Threads: []session.ThreadGrant{{ID: "existing-a", Project: "a", Read: true, Send: true},
			{ID: "existing-b", Project: "b", Read: true, Send: true}, {ID: "read-only-a", Project: "a", Read: true},
			{ID: "wrong-context", Project: "a", Read: true, Send: true}, {ID: "active-a", Project: "a", Read: true, Send: true}}}
	disk, err := localstate.Open(filepath.Join(dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer disk.Close()
	identity, cert, err := loadLANIdentity(disk, netip.MustParseAddr("127.0.0.1"))
	if err != nil {
		t.Fatal(err)
	}
	engine, err := session.Open(disk, config, "fixture-cursors")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { engine.Close() }()
	svc, err := newLANService(disk, engine, identity.Cert, "Fixture Mac", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	var handlerMu sync.Mutex
	listener := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerMu.Lock()
		defer handlerMu.Unlock()
		if r.Header.Get("X-Fixture-Drop") == "1" {
			svc.ServeHTTP(httptest.NewRecorder(), r)
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = conn.Close()
			}
			return
		}
		svc.ServeHTTP(w, r)
	}))
	listener.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}
	listener.StartTLS()
	defer listener.Close()
	root, err := x509.ParseCertificate(identity.Cert)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(root)
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}}
	defer client.CloseIdleConnections()
	invite := func() {
		t.Helper()
		if err := svc.generateInvitation(listener.URL, identity.Cert, nil); err != nil {
			t.Fatal(err)
		}
	}
	pair := func(access lanDevice) (token, id string) {
		t.Helper()
		invite()
		token, _ = lanToken()
		p := ask(client, listener.URL, token, lanAPI+"/pair", fields{"ticket": svc.claim.ticket, "label": "Fixture phone"}, false)
		if p.err != nil || p.status != 200 || p.result["status"] != "pending" {
			t.Fatalf("pair: %+v", p)
		}
		if err := svc.approve("invalid", access); err == nil {
			t.Fatal("wrong code accepted")
		}
		code := p.result["verification"].(string)
		if access.UseProxyProjects {
			const host = "127.0.0.1:63660"
			admin := &lanAdmin{service: svc, host: host, csrf: "fixture-csrf"}
			request := httptest.NewRequest(http.MethodPost, "http://"+host+"/direct",
				strings.NewReader("action=approve&csrf=fixture-csrf&code="+code))
			request.RemoteAddr = "127.0.0.1:12345"
			request.Header.Set("Origin", "http://"+host)
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			response := httptest.NewRecorder()
			admin.ServeHTTP(response, request)
			if response.Code != http.StatusSeeOther {
				t.Fatalf("approval without device-specific grants returned %d", response.Code)
			}
		} else if err := svc.approve(code, access); err != nil {
			t.Fatal(err)
		}
		d := ask(client, listener.URL, token, lanAPI+"/device", nil, false)
		if d.status != 200 || d.result["request_version"] != float64(2) {
			t.Fatalf("device: %+v", d)
		}
		return token, d.result["device_id"].(string)
	}
	grantsA := map[string]session.Grant{"a": {Read: true, Send: true}}
	grantsB := map[string]session.Grant{"b": {Read: true, Send: true, Create: true}}
	da, aid := pair(lanDevice{Grants: &grantsA})
	db, _ := pair(lanDevice{Grants: &grantsB})
	old, oldID := pair(lanDevice{})
	invoke := func(token, method, id string, p fields) testRequest {
		return ask(client, listener.URL, token, lanV2, fields{"method": method, "request_id": id, "params": p}, false)
	}
	require := func(result testRequest, want string) {
		t.Helper()
		if result.err != nil || result.code() != want {
			t.Fatalf("want %s: %+v", want, result)
		}
	}
	state := func(result testRequest, want string) string {
		t.Helper()
		require(result, "")
		row := result.data()
		if row["state"] != want {
			t.Fatalf("want state %s: %+v", want, row)
		}
		return fmt.Sprint(row["thread_id"])
	}
	t.Run("original native photos preserve the read-only message scope", func(t *testing.T) {
		png, err := base64.StdEncoding.DecodeString(nativePreviewPNG)
		if err != nil {
			t.Fatal(err)
		}
		imageDirectory := filepath.Join(a, "outputs")
		if err := os.Mkdir(imageDirectory, 0700); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(imageDirectory) })
		localImage, outsideImage := filepath.Join(imageDirectory, "native.png"), filepath.Join(t.TempDir(), "other.png")
		for _, path := range []string{localImage, outsideImage} {
			if err := os.WriteFile(path, png, 0600); err != nil {
				t.Fatal(err)
			}
		}
		imageLink := filepath.Join(imageDirectory, "link.png")
		if err := os.Symlink(outsideImage, imageLink); err != nil {
			t.Fatal(err)
		}
		f.mu.Lock()
		f.history["read-only-a"] = []fields{{"turnId": "photos", "item": fields{
			"id": "original", "type": "userMessage", "content": []fields{
				{"type": "localImage", "path": localImage},
				{"type": "image", "url": "data:image/png;base64," + nativePreviewPNG},
				{"type": "localImage", "path": outsideImage},
				{"type": "localImage", "path": imageLink},
			},
		}}}
		f.mu.Unlock()
		thread := fields{"project_id": "a", "thread_id": "read-only-a"}
		history := invoke(da, "threads.read", "", thread)
		require(history, "")
		rows := history.data()["items"].([]any)
		if len(rows) != 1 || rows[0].(map[string]any)["image_count"] != float64(4) {
			t.Fatalf("original image-only message was not returned: %+v", rows)
		}
		read := func(token, message string, index int) testRequest {
			return invoke(token, "images.preview", "", fields{
				"project_id": "a", "thread_id": "read-only-a", "message_id": message, "image_index": index,
			})
		}
		for _, index := range []int{0, 1} {
			preview := read(da, "photos/original", index)
			require(preview, "")
			if preview.data()["data"] != nativePreviewPNG {
				t.Fatal("preview differed from the original native photo")
			}
		}
		for _, index := range []int{2, 3} {
			require(read(da, "photos/original", index), "IMAGE_UNAVAILABLE")
		}
		require(read(db, "photos/original", 0), "FORBIDDEN")
		require(read(da, "wrong/original", 0), "IMAGE_UNAVAILABLE")
		require(read(da, "photos/original", 4), "BAD_REQUEST")
		legacy := ask(client, listener.URL, old, lanAPI+"/request", fields{
			"method": "threads.read", "params": fields{"thread_id": "read-only-a"},
		}, false)
		require(legacy, "")
		if len(legacy.data()["items"].([]any)) != 0 {
			t.Fatal("legacy read-only client received a photo it cannot open")
		}

	})
	newID := func(n int) string { return fmt.Sprintf("%032x", n) }
	send := func(project, thread, text string) fields {
		return fields{"project_id": project, "thread_id": thread, "text": text}
	}
	status := func(token, id string) testRequest {
		return invoke(token, "requests.status", "", fields{"request_id": id})
	}
	if rows := invoke(da, "projects.list", "", fields{}).data()["projects"].([]any); len(rows) != 1 {
		t.Fatal("device project scope")
	}
	require(invoke(db, "threads.list", "", fields{"project_id": "a"}), "FORBIDDEN")
	require(invoke(db, "threads.read", "", fields{"thread_id": "existing-a"}), "FORBIDDEN")
	require(invoke(db, "messages.send", newID(1), send("a", "existing-a", "denied")), "FORBIDDEN")
	require(invoke(db, "threads.create", newID(2), fields{"project_id": "a", "text": "denied"}), "FORBIDDEN")
	require(invoke(da, "threads.create", newID(2), fields{"project_id": "a", "text": "denied"}), "FORBIDDEN")
	require(invoke(da, "messages.send", newID(2), send("a", "read-only-a", "denied")), "FORBIDDEN")
	require(invoke(da, "messages.send", newID(2), send("a", "wrong-context", "denied")), "FORBIDDEN")
	settings := send("a", "existing-a", "denied")
	settings["approvalPolicy"] = "never"
	require(invoke(da, "messages.send", newID(2), settings), "BAD_REQUEST")
	require(invoke(da, "projects.bot_overview", "", fields{}), "METHOD_NOT_SUPPORTED")
	if items := invoke(da, "connections.list", "", fields{}).data()["connections"].([]any); len(items) != 0 {
		t.Fatal("scoped device discovered an unassigned connection")
	}
	if !f.count(0, 0) {
		t.Fatal("denied requests reached a host mutation")
	}

	settingsScope := fields{"project_id": "a", "thread_id": "existing-a"}
	require(invoke(db, "models.list", "", settingsScope), "FORBIDDEN")
	require(invoke(da, "reasoning.list", "", fields{"project_id": "a", "thread_id": "wrong-context"}), "FORBIDDEN")
	require(invoke(da, "models.list", "", fields{"project_id": "a", "thread_id": "read-only-a"}), "FORBIDDEN")
	models := invoke(da, "models.list", "", settingsScope)
	require(models, "")
	if len(models.data()["models"].([]any)) != 2 {
		t.Fatal("hidden models returned or visible models omitted")
	}
	perms := invoke(da, "permissions.list", "", settingsScope)
	require(perms, "")
	if perms.data()["scope"] != "session" || perms.data()["current"] != "只读 · 无需批准" {
		t.Fatalf("permissions readback: %v", perms.data())
	}
	reasoning := invoke(da, "reasoning.list", "", fields{"project_id": "a", "thread_id": "existing-a", "model": "fixture-option"})
	require(reasoning, "")
	if opts := reasoning.data()["options"].([]any); len(opts) != 1 || opts[0].(map[string]any)["id"] != "high" {
		t.Fatalf("reasoning options: %v", reasoning.data())
	}
	selected := send("a", "existing-a", "retry-once")
	selected["model"] = "fixture-option"
	selected["reasoning_effort"] = "high"
	invalid := send("a", "existing-a", "reject unknown effort")
	invalid["model"], invalid["reasoning_effort"] = "fixture-option", "max"
	rejected := invoke(da, "messages.send", newID(14), invalid)
	state(rejected, "failed")
	if rejected.data()["error"].(map[string]any)["code"] != "REASONING_UNAVAILABLE" || !f.count(0, 0) {
		t.Fatal("unsupported effort reached a host mutation")
	}
	state(status(da, newID(14)), "failed")

	req := fields{"method": "messages.send", "request_id": newID(3), "params": selected}
	if r := ask(client, listener.URL, da, lanV2, req, true); r.err == nil {
		t.Fatal("transport did not disconnect")
	}
	previous := engine
	engine, err = session.Open(disk, config, "fixture-cursors")
	if err != nil {
		t.Fatal(err)
	}
	handlerMu.Lock()
	svc.engine = engine
	handlerMu.Unlock()
	previous.Close()
	var group sync.WaitGroup
	outcomes := make(chan testRequest, 4)
	for range cap(outcomes) {
		group.Add(1)
		go func() { defer group.Done(); outcomes <- ask(client, listener.URL, da, lanV2, req, false) }()
	}
	group.Wait()
	close(outcomes)
	for r := range outcomes {
		if got := state(r, "has_reply"); got != "existing-a" {
			t.Fatal(got)
		}
	}
	if !f.count(-1, 1) {
		t.Fatal("duplicate native write")
	}
	existing := invoke(da, "threads.read", "", settingsScope).data()["thread"].(map[string]any)
	if existing["model"] != "fixture-option" || existing["reasoning_effort"] != "high" {
		t.Fatalf("existing session did not read back native settings: %v", existing)
	}
	changed := send("a", "existing-a", "retry-once")
	changed["model"] = "fixture-default"
	require(invoke(da, "messages.send", newID(3), changed), "REQUEST_CONFLICT")
	require(status(db, newID(3)), "REQUEST_NOT_FOUND")
	require(invoke(da, "messages.send", newID(3), send("a", "existing-a", "changed")), "REQUEST_CONFLICT")

	if err := svc.revoke(aid); err != nil {
		t.Fatal(err)
	}
	require(status(da, newID(3)), "UNAUTHORIZED")
	da, aid = pair(lanDevice{UseProxyProjects: true})
	reloaded, err := newLANService(disk, engine, identity.Cert, "Fixture Mac", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	handlerMu.Lock()
	svc = reloaded
	handlerMu.Unlock()
	listed := invoke(da, "projects.list", "", fields{})
	require(listed, "")
	if projects := listed.data()["projects"].([]any); len(projects) != 2 {
		t.Fatalf("expected the configured projects, got %v", projects)
	}
	require(invoke(da, "threads.create", newID(2), fields{"project_id": "b", "text": "denied"}), "FORBIDDEN")
	require(invoke(da, "threads.create", newID(2), fields{"project_id": "unconfigured", "text": "denied"}), "FORBIDDEN")
	defaults := invoke(da, "permissions.list", "", fields{"project_id": "a"})
	require(defaults, "")
	if defaults.data()["scope"] != "project" || defaults.data()["current"] != "工作区写入 · 请求批准" {
		t.Fatalf("project permission defaults: %v", defaults.data())
	}
	create := fields{"method": "threads.create", "request_id": newID(4), "params": fields{"project_id": "a", "text": "create-once", "model": "fixture-option", "reasoning_effort": "high"}}
	if r := ask(client, listener.URL, da, lanV2, create, true); r.err == nil {
		t.Fatal("create response did not disconnect")
	}
	made := state(ask(client, listener.URL, da, lanV2, create, false), "has_reply")
	if made != "native-1" || !f.count(1, -1) {
		t.Fatal("duplicate native thread")
	}
	created := invoke(da, "threads.read", "", fields{"project_id": "a", "thread_id": made}).data()["thread"].(map[string]any)
	if created["model"] != "fixture-option" || created["reasoning_effort"] != "high" {
		t.Fatalf("created session did not read back native settings: %v", created)
	}
	f.mode(true, false)
	partial := state(invoke(da, "threads.create", newID(5), fields{"project_id": "a", "text": "draft"}), "created")
	state(invoke(da, "messages.send", newID(6), send("a", partial, "draft")), "queued")
	if !f.count(2, -1) || partial != "native-2" {
		t.Fatal("partial create was duplicated")
	}
	f.mode(false, true)
	state(invoke(da, "messages.send", newID(7), send("a", "existing-a", "observable")), "uncertain")
	state(status(da, newID(7)), "submitted")
	f.mode(false, true)
	state(invoke(da, "messages.send", newID(8), send("a", "existing-a", "unobservable")), "uncertain")
	state(status(da, newID(8)), "uncertain")
	state(invoke(da, "messages.send", newID(8), send("a", "existing-a", "unobservable")), "uncertain")

	if result := ask(client, listener.URL, old, lanAPI+"/request", fields{
		"method": "threads.read_timeline", "params": fields{"thread_id": "existing-a"},
	}, false); result.data() == nil {
		t.Fatalf("legacy reader: %+v", result)
	}
	if legacy := ask(client, listener.URL, old, lanAPI+"/request", fields{
		"method": "threads.read", "params": fields{"thread_id": "desktop-synced"},
	}, false); legacy.data() == nil {
		t.Fatalf("legacy synced read: %+v", legacy)
	}
	require(invoke(da, "messages.send", newID(9), send("a", "desktop-synced", "read-only")), "FORBIDDEN")

	require(invoke(old, "messages.send", newID(9), send("a", "existing-a", "denied")), "FORBIDDEN")
	if err := svc.revoke(oldID); err != nil {
		t.Fatal(err)
	}
	old, _ = pair(lanDevice{UseProxyProjects: true})
	state(invoke(old, "messages.send", newID(9), send("a", "existing-a", "granted")), "queued")
	phoneFile := filepath.Join(a, "fixture.md")
	contents := strings.Repeat("paired project file\n", 9500)
	if err := os.WriteFile(phoneFile, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(b, "secret"), filepath.Join(a, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(b, "secret"), []byte("other project"), 0600); err != nil {
		t.Fatal(err)
	}
	listing := invoke(da, "project.files.list", "", fields{"project_id": "a", "thread_id": "existing-a", "project_path": ""})
	require(listing, "")
	if len(listing.data()["entries"].([]any)) != 1 {
		t.Fatalf("bad directory listing: %+v", listing.data())
	}
	page1 := invoke(da, "project.files.read", "", fields{"project_id": "a", "thread_id": "existing-a", "project_path": "fixture.md"})
	require(page1, "")
	part1, _ := base64.StdEncoding.DecodeString(page1.data()["data"].(string))
	cursor := page1.data()["next_cursor"]
	fileScope := fields{"project_id": "a", "thread_id": "existing-a", "project_path": "fixture.md", "cursor": cursor, "offset": len(part1)}
	require(invoke(old, "project.files.read", "", fileScope), "CURSOR_INVALID")
	page2 := invoke(da, "project.files.read", "", fileScope)
	require(page2, "")
	part2, _ := base64.StdEncoding.DecodeString(page2.data()["data"].(string))
	if !strings.HasPrefix(contents, string(part1)+string(part2)) {
		t.Fatal("file readback mismatch")
	}
	require(invoke(db, "project.files.read", "", fileScope), "FORBIDDEN")
	require(invoke(da, "project.files.read", "", fields{"project_id": "a", "thread_id": "existing-a", "project_path": "escape"}), "FILE_UNAVAILABLE")
	require(invoke(da, "project.files.read", "", fields{"project_id": "a", "thread_id": "existing-a", "project_path": "../b/secret"}), "FILE_UNAVAILABLE")
	f.mu.Lock()
	f.history["existing-a"] = append([]fields{{"turnId": "file-turn", "item": fields{"type": "agentMessage", "id": "linked", "text": "[项目文件](fixture.md)"}}}, f.history["existing-a"]...)
	f.mu.Unlock()
	link := fields{"project_id": "a", "thread_id": "existing-a", "message_id": "file-turn/linked", "file_ref": "fixture.md"}
	require(invoke(da, "files.read", "", link), "")
	link["file_ref"] = "secret"
	require(invoke(da, "files.read", "", link), "FILE_UNAVAILABLE")

	queueScope := fields{"project_id": "a", "thread_id": "active-a"}
	state(invoke(da, "messages.send", newID(21), send("a", "active-a", "queue original")), "queued")
	queued := invoke(da, "messages.queue", "", queueScope)
	require(queued, "")
	if len(queued.data()["items"].([]any)) != 1 || queued.data()["active_turn"] != "active-turn-id" {
		t.Fatalf("queue list: %+v", queued.data())
	}
	edit := fields{"project_id": "a", "thread_id": "active-a", "request_id": newID(21), "decision": "edit", "text": "queue edited"}
	require(invoke(old, "messages.queue", "", edit), "REQUEST_NOT_FOUND")
	edited := invoke(da, "messages.queue", "", edit)
	require(edited, "")
	if edited.data()["text"] != "queue edited" {
		t.Fatalf("queue edit: %+v", edited.data())
	}
	delete(edit, "text")
	edit["decision"], edit["turn_id"] = "withdraw", "obsolete-turn"
	require(invoke(da, "messages.queue", "", edit), "TURN_CHANGED")
	edit["turn_id"] = "active-turn-id"
	state(invoke(da, "messages.queue", "", edit), "withdrawn")
	state(invoke(da, "messages.queue", "", edit), "withdrawn")
	steer := send("a", "active-a", "queue edited")
	steer["turn_id"] = "active-turn-id"
	state(invoke(da, "messages.steer", newID(22), steer), "steered")
	state(invoke(da, "messages.steer", newID(22), steer), "has_reply")

	t.Run("message length and queue edits preserve exact UTF-8 text", func(t *testing.T) {
		scope := fields{"project_id": "a", "thread_id": "active-a"}
		escapeHeavy := strings.Repeat("\x00", session.MaxMessageTextBytes)
		for method, params := range map[string]fields{
			"threads.create": {"project_id": "a"},
			"messages.send":  {"project_id": "a", "thread_id": "active-a"},
			"messages.steer": {"project_id": "a", "thread_id": "active-a", "turn_id": "active-turn-id"},
			"messages.queue": {"project_id": "a", "thread_id": "active-a", "decision": "edit"},
		} {
			params["text"] = escapeHeavy + "x"
			got := invoke(da, method, newID(70), params)
			if got.err != nil || got.code() != "MESSAGE_TOO_LONG" {
				t.Fatalf("%s failed to reject the oversize message: %+v", method, got)
			}
		}
		scope["text"] = strings.Repeat("中", session.MaxMessageTextBytes/3)
		sent := invoke(da, "messages.send", newID(70), scope)
		if sent.err != nil || sent.data()["state"] != "queued" {
			t.Fatalf("could not queue an exact-limit message: %+v", sent)
		}
		scope["request_id"] = newID(70)
		scope["decision"] = "edit"
		scope["text"] = escapeHeavy
		edited := invoke(da, "messages.queue", "", scope)
		if edited.err != nil || edited.code() != "" || edited.data()["text"] != escapeHeavy {
			t.Fatalf("queue edit did not return the original text (status=%d, code=%s, error=%v)", edited.status, edited.code(), edited.err)
		}
		delete(scope, "decision")
		delete(scope, "text")
		readBack := invoke(da, "messages.queue", "", scope)
		if readBack.err != nil || readBack.code() != "" || readBack.data()["text"] != escapeHeavy {
			t.Fatalf("native queue did not return the original text (status=%d, code=%s, error=%v)", readBack.status, readBack.code(), readBack.err)
		}
		scope["decision"] = "withdraw"
		withdrawn := invoke(da, "messages.queue", "", scope)
		if withdrawn.err != nil || withdrawn.data()["state"] != "withdrawn" {
			t.Fatalf("could not withdraw the long-message fixture: %+v", withdrawn)
		}
	})

	stop := fields{"project_id": "a", "thread_id": "active-a", "turn_id": "active-turn-id"}
	require(invoke(db, "turns.stop", "", stop), "FORBIDDEN")
	stop["turn_id"] = "obsolete-turn"
	require(invoke(da, "turns.stop", "", stop), "TURN_CHANGED")
	stop["turn_id"] = "active-turn-id"
	stopped := invoke(da, "turns.stop", "", stop)
	require(stopped, "")
	if stopped.data()["turn_id"] != "active-turn-id" || stopped.data()["status"] != "stopRequested" {
		t.Fatalf("unexpected stop result: %+v", stopped.data())
	}

	changePermission := send("a", "existing-a", "named permissions")
	changePermission["permission_mode"] = "full"
	blocked := invoke(da, "messages.send", newID(28), changePermission)
	state(blocked, "failed")
	if blocked.data()["error"].(map[string]any)["code"] != "PERMISSION_CONFIRM" {
		t.Fatal(blocked.data())
	}
	changePermission["permission_mode"] = "request"
	state(invoke(da, "messages.send", newID(29), changePermission), "queued")
	f.mu.Lock()
	profile := f.lastPermission
	f.mu.Unlock()
	if profile != ":workspace" {
		t.Fatalf("permission did not reach native host: %q", profile)
	}

	longMessage := strings.Repeat("测试全文·", 3000)
	f.mu.Lock()
	f.history["existing-a"] = append(f.history["existing-a"], fields{
		"turnId": "long-turn", "item": fields{"id": "long-text", "type": "agentMessage", "text": longMessage},
	}, fields{
		"turnId": "plan-turn", "item": fields{"id": "plan", "type": "plan", "text": "Inspect project files and verify the result."},
	})
	f.mu.Unlock()
	read := fields{"project_id": "a", "thread_id": "existing-a", "message_id": "long-turn/long-text"}
	require(invoke(db, "messages.read", "", read), "FORBIDDEN")
	firstPage := invoke(da, "messages.read", "", read)
	require(firstPage, "")
	read["offset"] = firstPage.data()["next_offset"]
	require(invoke(da, "messages.read", "", read), "CURSOR_INVALID")
	read["cursor"] = firstPage.data()["next_cursor"]
	secondPage := invoke(da, "messages.read", "", read)
	require(secondPage, "")
	if firstPage.data()["text"].(string)+secondPage.data()["text"].(string) != longMessage {
		t.Fatal("long message pagination changed the original text")
	}

	planScope := fields{"project_id": "a", "thread_id": "existing-a", "message_id": "plan-turn/plan"}
	plan := invoke(da, "messages.read", "", planScope)
	require(plan, "")
	if plan.data()["text"] != "Inspect project files and verify the result." {
		t.Fatal("plan body was not read back from the native item")
	}
	require(invoke(db, "messages.read", "", planScope), "FORBIDDEN")
	planScope["message_id"] = "long-turn/plan"
	require(invoke(da, "messages.read", "", planScope), "MESSAGE_NOT_FOUND")

	expectedOutput := strings.Repeat("目录\n", 4900)
	f.mu.Lock()
	f.history["existing-a"] = append([]fields{
		{"turnId": "trace-turn", "item": fields{"id": "pending-tool", "type": "commandExecution", "status": "inProgress", "command": "pending"}},
		{"turnId": "trace-turn", "item": fields{
			"id": "command", "type": "commandExecution", "status": "completed",
			"command": "/bin/sh -c 'set -e\npwd'", "aggregatedOutput": "\x1b[32m" + expectedOutput + "\x1b[0m", "exitCode": 0,
		}},
		{"turnId": "trace-turn", "item": fields{
			"id": "files", "type": "fileChange", "status": "completed",
			"changes": []fields{{"path": "fixture.md", "diff": "line one\n", "kind": fields{"type": "add"}}},
		}},
	}, f.history["existing-a"]...)
	f.mu.Unlock()
	trace := fields{"project_id": "a", "thread_id": "existing-a"}
	progress := invoke(da, "threads.read_progress", "", trace)
	require(progress, "")
	data, _ := json.Marshal(progress.data()["items"])
	if !strings.Contains(string(data), "trace-turn/command") || !strings.Contains(string(data), "trace-turn/files") ||
		!strings.Contains(string(data), "plan-turn/plan") ||
		strings.Contains(string(data), "pending-tool") || strings.Contains(string(data), expectedOutput[:6]) ||
		strings.Contains(string(data), "command_preview") {
		t.Fatalf("unexpected progress summary")
	}
	legacy := invoke(da, "threads.read", "", trace)
	require(legacy, "")
	data, _ = json.Marshal(legacy.data()["items"])
	if strings.Contains(string(data), "trace-turn/command") {
		t.Fatal("legacy reader received an activity")
	}
	trace["message_ids"] = []string{"trace-turn/files", "trace-turn/command"}
	require(invoke(db, "activity.list", "", trace), "FORBIDDEN")
	details := invoke(da, "activity.list", "", trace)
	require(details, "")
	data, _ = json.Marshal(details.data()["items"])
	if !strings.HasPrefix(string(data), `[{"file_change":`) ||
		!strings.Contains(string(data), `"path":"fixture.md"`) || !strings.Contains(string(data), `"command_preview":"pwd"`) {
		t.Fatalf("unexpected activity details: %s", data)
	}
	delete(trace, "message_ids")
	trace["message_id"], trace["section"] = "trace-turn/command", "output"
	require(invoke(db, "activity.read", "", trace), "FORBIDDEN")
	output := invoke(da, "activity.read", "", trace)
	require(output, "")
	trace["cursor"], trace["offset"] = output.data()["next_cursor"], output.data()["next_offset"]
	trace["section"] = "command"
	require(invoke(da, "activity.read", "", trace), "BAD_REQUEST")
	trace["section"] = "output"
	outputEnd := invoke(da, "activity.read", "", trace)
	require(outputEnd, "")
	if output.data()["exit_code"] != float64(0) ||
		output.data()["text"].(string)+outputEnd.data()["text"].(string) != expectedOutput {
		t.Fatal("command output lost data during pagination or included terminal control sequences")
	}
	delete(trace, "cursor")
	delete(trace, "offset")
	trace["thread_id"] = "active-a"
	require(invoke(da, "activity.read", "", trace), "MESSAGE_NOT_FOUND")
	trace["thread_id"], trace["message_id"] = "existing-a", "trace-turn/pending-tool"
	require(invoke(da, "activity.read", "", trace), "MESSAGE_NOT_FOUND")

	f.mu.Lock()
	f.hostResponses = map[int]fields{}
	f.hostRequests = map[string][]fields{"existing-a": {
		{"id": 810, "method": "item/commandExecution/requestApproval", "params": fields{
			"threadId": "existing-a", "turnId": "approval-turn", "command": "pwd", "availableDecisions": []string{"accept", "decline"},
		}},
		{"id": 811, "method": "item/tool/requestUserInput", "params": fields{
			"threadId": "existing-a", "turnId": "approval-turn",
			"questions": []fields{{"id": "choice", "question": "Which fixture?", "options": []fields{{"label": "Fixture A"}}}},
		}},
	}}
	f.mu.Unlock()
	approvalScope := fields{"project_id": "a", "thread_id": "existing-a"}
	approvalPage := invoke(da, "threads.read_progress", "", approvalScope)
	require(approvalPage, "")
	if approvalPage.data()["interaction_count"] != float64(2) {
		t.Fatal("active conversation did not report both pending native requests")
	}
	require(invoke(db, "interactions.list", "", approvalScope), "FORBIDDEN")
	require(invoke(da, "interactions.list", "", fields{"project_id": "a", "thread_id": "read-only-a"}), "FORBIDDEN")
	pending := invoke(da, "interactions.list", "", approvalScope)
	require(pending, "")
	requests := pending.data()["interactions"].([]any)
	command := requests[0].(map[string]any)
	question := requests[1].(map[string]any)
	if command["detail"] != "pwd" || command["kind"] != "command" || question["kind"] != "questions" {
		t.Fatalf("wrong approval details: %v", requests)
	}
	action := fields{"project_id": "a", "thread_id": "existing-a", "interaction_id": command["id"], "decision": "acceptForSession"}
	require(invoke(da, "interactions.respond", "", action), "BAD_REQUEST")
	action["decision"] = "accept"
	require(invoke(db, "interactions.respond", "", action), "FORBIDDEN")
	action["thread_id"] = "active-a"
	require(invoke(da, "interactions.respond", "", action), "INTERACTION_GONE")
	action["thread_id"] = "existing-a"
	require(invoke(da, "interactions.respond", "", action), "")
	require(invoke(da, "interactions.respond", "", action), "INTERACTION_GONE")
	delete(action, "decision")
	action["interaction_id"] = question["id"]
	action["answers"] = fields{"choice": "Invented choice"}
	require(invoke(da, "interactions.respond", "", action), "BAD_REQUEST")
	action["answers"] = fields{"choice": "Fixture A"}
	require(invoke(da, "interactions.respond", "", action), "")
	finished := invoke(da, "interactions.list", "", approvalScope)
	require(finished, "")
	if len(finished.data()["interactions"].([]any)) != 0 {
		t.Fatal("completed requests are still visible")
	}
	f.mu.Lock()
	commandReply := f.hostResponses[810]
	questionReply, _ := json.Marshal(f.hostResponses[811])
	f.mu.Unlock()
	if commandReply["decision"] != "accept" || !strings.Contains(string(questionReply), `"answers":["Fixture A"]`) {
		t.Fatalf("native responses did not match the chosen interaction: %v %s", commandReply, questionReply)
	}

	photo, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jPykAAAAASUVORK5CYII=")
	if err != nil {
		t.Fatal(err)
	}
	upload := func(thread, name, id string, data []byte) {
		t.Helper()
		for offset := 0; offset < len(data); {
			end := min(offset+48*1024, len(data))
			part := fields{"project_id": "a", "upload_id": id, "file_name": name, "file_size": len(data), "offset": offset,
				"chunk": base64.StdEncoding.EncodeToString(data[offset:end])}
			if thread != "" {
				part["thread_id"] = thread
			}
			require(invoke(db, "attachments.put", "", part), "FORBIDDEN")
			for range 2 {
				uploaded := invoke(da, "attachments.put", "", part)
				require(uploaded, "")
				if uploaded.data()["next_offset"] != float64(end) {
					t.Fatalf("offset mismatch: %+v", uploaded.data())
				}
			}
			part["chunk"] = base64.StdEncoding.EncodeToString([]byte{0})
			if data[offset] != 0 {
				require(invoke(da, "attachments.put", "", part), "BAD_ATTACHMENT")
			}
			offset = end
		}
	}
	fileBytes := []byte(strings.Repeat("example fixture attachment\n", 2500))
	upload("existing-a", "手机附件.txt", newID(31), fileBytes)
	upload("existing-a", "photo.png", newID(32), photo)
	attachmentSend := fields{"project_id": "a", "thread_id": "existing-a", "text": "", "attachments": []string{newID(31), newID(32)}}
	if wrong := invoke(old, "messages.send", newID(33), attachmentSend); state(wrong, "failed") != "existing-a" ||
		wrong.data()["error"].(map[string]any)["code"] != "BAD_ATTACHMENT" {
		t.Fatal("another phone consumed the upload")
	}
	state(invoke(da, "messages.send", newID(34), attachmentSend), "queued")
	state(invoke(da, "messages.send", newID(34), attachmentSend), "has_reply")
	rowsWithAttachments := invoke(da, "threads.read", "", fields{"project_id": "a", "thread_id": "existing-a"}).data()["items"].([]any)
	delivered := 0
	for _, value := range rowsWithAttachments {
		message := value.(map[string]any)
		files, _ := message["attachments"].([]any)
		if len(files) == 0 {
			continue
		}
		delivered++
		if len(files) != 2 || message["text"] != "" || message["image_count"] != nil {
			t.Fatalf("unexpected attachment display: %v", message)
		}
		for i, value := range files {
			attachment := value.(map[string]any)
			got := invoke(da, "files.read", "", fields{"project_id": "a", "thread_id": "existing-a", "message_id": message["id"], "file_ref": attachment["reference"]})
			require(got, "")
			data, err := base64.StdEncoding.DecodeString(got.data()["data"].(string))
			expected := [][]byte{fileBytes, photo}[i]
			if err != nil || string(data) != string(expected) {
				t.Fatal("attachment did not read back its original bytes")
			}
		}
	}
	if delivered != 1 {
		t.Fatalf("attachment-only message deliveries: %d", delivered)
	}
	upload("", "first.txt", newID(35), []byte("first attachment fixture"))
	createdAttachment := invoke(da, "threads.create", newID(36), fields{"project_id": "a", "text": "", "attachments": []string{newID(35)}})
	state(createdAttachment, "submitted")
	same := invoke(da, "threads.create", newID(36), fields{"project_id": "a", "text": "", "attachments": []string{newID(35)}})
	if state(same, "has_reply") != createdAttachment.data()["thread_id"] {
		t.Fatal("retry created another conversation")
	}

	if err := svc.revoke(aid); err != nil {
		t.Fatal(err)
	}
	require(invoke(da, "threads.read", "", fields{"thread_id": "existing-a"}), "UNAUTHORIZED")
	require(invoke(da, "messages.send", newID(10), send("a", "existing-a", "revoked")), "UNAUTHORIZED")
	require(status(da, newID(3)), "UNAUTHORIZED")
	require(invoke(db, "threads.read", "", fields{"thread_id": "existing-b"}), "")
	invite()
	svc.claim.expires = time.Now().Add(-time.Second)
	expired, _ := lanToken()
	require(ask(client, listener.URL, expired, lanAPI+"/pair", fields{"ticket": svc.claim.ticket, "label": "expired"}, false), "PAIRING_INVALID")
	if r := ask(&http.Client{Timeout: 3 * time.Second}, listener.URL, db, lanAPI+"/device", nil, false); r.err == nil {
		t.Fatal("certificate without pin was trusted")
	}
	t.Log("pinned HTTPS paired two scoped phones and a legacy reader, recovered both lost responses, rejected cross-device receipts and invalid credentials")
	secondRoot := filepath.Join(dir, "catalog-root")
	child := filepath.Join(secondRoot, "child")
	if err := os.MkdirAll(child, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(secondRoot, "root-only.txt"), []byte("second catalog root"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(child, "relative.txt"), []byte("conversation working folder"), 0600); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.projects = []fields{
		{"id": "native-project", "name": "Native empty project", "roots": []fields{{"path": a}}},
		{"id": "different-project", "name": "Another native project", "roots": []fields{{"path": b}}},
		{"id": "multi-root", "name": "Multiple roots", "roots": []fields{{"path": a}, {"path": secondRoot}}},
	}
	f.threads["native-existing"] = codex.Thread{ID: "native-existing", CWD: b, ProjectID: "different-project", Status: codex.ThreadStatus{Type: "idle"}}
	f.threads["old-project-chat"] = codex.Thread{ID: "old-project-chat", CWD: b, Status: codex.ThreadStatus{Type: "idle"}}
	f.threads["nested-project-chat"] = codex.Thread{ID: "nested-project-chat", CWD: child, ProjectID: "multi-root", Status: codex.ThreadStatus{Type: "idle"}}
	f.history["nested-project-chat"] = []fields{{"turnId": "catalog-turn", "item": fields{
		"id": "catalog-file", "type": "agentMessage", "text": "[relative file](relative.txt)",
	}}}
	f.mu.Unlock()

	deadline := time.Now().Add(5 * time.Second)
	for {
		listed := invoke(old, "projects.list", "", fields{})
		require(listed, "")
		encoded, _ := json.Marshal(listed.data())
		if strings.Contains(string(encoded), "Native empty project") {
			if strings.Contains(string(encoded), dir) {
				t.Fatal("mobile project list exposed a local path")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("native Codex projects never appeared")
		}
		time.Sleep(50 * time.Millisecond)
	}
	const native = "codex-native-project"
	const different = "codex-different-project"
	require(invoke(db, "threads.list", "", fields{"project_id": native}), "FORBIDDEN")
	require(invoke(old, "threads.read", "", fields{"project_id": native, "thread_id": "native-existing"}), "FORBIDDEN")
	oldProject := invoke(old, "threads.list", "", fields{"project_id": different})
	require(oldProject, "")
	oldRows, _ := json.Marshal(oldProject.data()["threads"])
	if !strings.Contains(string(oldRows), "old-project-chat") {
		t.Fatal("an older conversation with the exact project folder was missing")
	}
	require(invoke(old, "threads.read", "", fields{"project_id": different, "thread_id": "old-project-chat"}), "")
	require(invoke(old, "threads.read", "", fields{"project_id": native, "thread_id": "old-project-chat"}), "FORBIDDEN")
	t.Run("native project files use the matching root rather than the working folder", func(t *testing.T) {
		scope := fields{"project_id": "codex-multi-root", "thread_id": "nested-project-chat"}
		first := invoke(old, "project.files.list", "", scope)
		require(first, "")
		rows := first.data()["entries"].([]any)
		if len(rows) != 2 || rows[0].(map[string]any)["name"] != "child" || rows[1].(map[string]any)["name"] != "root-only.txt" {
			t.Fatalf("project file listing started at the wrong root: %v", rows)
		}
		scope["project_path"] = "root-only.txt"
		file := invoke(old, "project.files.read", "", scope)
		require(file, "")
		if file.data()["data"] != base64.StdEncoding.EncodeToString([]byte("second catalog root")) {
			t.Fatal("project file was not read from the matching declared root")
		}
		linked := invoke(old, "files.read", "", fields{
			"project_id": "codex-multi-root", "thread_id": "nested-project-chat",
			"message_id": "catalog-turn/catalog-file", "file_ref": "relative.txt",
		})
		require(linked, "")
		if linked.data()["data"] != base64.StdEncoding.EncodeToString([]byte("conversation working folder")) {
			t.Fatal("message link did not resolve from the conversation working directory")
		}
		scope["project_path"] = "../a/fixture.md"
		require(invoke(old, "project.files.read", "", scope), "FILE_UNAVAILABLE")
		scope["project_id"] = native
		require(invoke(old, "project.files.list", "", scope), "FORBIDDEN")
	})
	state(invoke(old, "messages.send", newID(30), send(different, "native-existing", "resume native")), "queued")
	const adminHost = "127.0.0.1:63660"
	admin := &lanAdmin{service: svc, host: adminHost, csrf: "fixture-csrf", configPath: "uses-native-catalog"}
	projectRequest := func(method, origin string, values url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+adminHost+"/connections?projects=codex", strings.NewReader(values.Encode()))
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		admin.ServeHTTP(w, r)
		return w
	}
	projectPage := projectRequest(http.MethodGet, "", nil).Body.String()
	card := strings.SplitN(strings.SplitN(projectPage, `id="project-`+native+`"`, 2)[1], "</article>", 2)[0]
	key := regexp.MustCompile(`name="key" value="([a-f0-9]+)"`).FindStringSubmatch(card)[1]
	if !strings.Contains(card, "编辑资料") || !strings.Contains(card, "允许新建会话") {
		t.Fatal("native Codex project is missing the shared permission and edit controls")
	}
	form := url.Values{"action": {"project-create"}, "id": {native}, "key": {key}, "csrf": {"fixture-csrf"}, "allowed": {"0"}}
	if w := projectRequest(http.MethodPost, "http://elsewhere.test", form); w.Code != 403 {
		t.Fatalf("unexpected cross-origin project POST status: %d", w.Code)
	}
	if w := projectRequest(http.MethodPost, "http://"+adminHost, form); w.Code != 303 {
		t.Fatalf("project permission POST: %d %s", w.Code, w.Body.String())
	}
	require(invoke(old, "threads.create", newID(31), fields{"project_id": native, "text": "must not be written"}), "FORBIDDEN")
	savedInfo := url.Values{"action": {"project-info"}, "id": {native}, "key": {key}, "csrf": {"fixture-csrf"}, "alias": {"Short alias"}, "description": {"Local note"}}
	if w := projectRequest(http.MethodPost, "http://"+adminHost, savedInfo); w.Code != 303 {
		t.Fatalf("project edit POST: %d %s", w.Code, w.Body.String())
	}
	renamed, _ := json.Marshal(invoke(old, "projects.list", "", fields{}).data())
	if !strings.Contains(string(renamed), "Short alias") || strings.Contains(string(renamed), "Local note") {
		t.Fatal("project alias or note has the wrong App visibility")
	}
	if !strings.Contains(projectRequest(http.MethodGet, "", nil).Body.String(), "Local note") {
		t.Fatal("project notes were not read back from local state")
	}
	form.Set("allowed", "1")
	if w := projectRequest(http.MethodPost, "http://"+adminHost, form); w.Code != 303 {
		t.Fatalf("enabling native project creation returned %d", w.Code)
	}

	nativeCreate := fields{"project_id": native, "text": "create in native project"}
	newThread := state(invoke(old, "threads.create", newID(31), nativeCreate), "submitted")
	f.mu.Lock()
	bound := f.threads[newThread].ProjectID == "native-project"
	f.mu.Unlock()
	replayed := invoke(old, "threads.create", newID(31), nativeCreate)
	require(replayed, "")
	if !bound || replayed.data()["thread_id"] != newThread {
		t.Fatal("native project binding or request replay failed")
	}

}

func (f *fakeHost) mode(partial, unknown bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.partial, f.unknown = partial, unknown
}
func (f *fakeHost) count(creates, writes int) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return (creates < 0 || creates == f.creates) && (writes < 0 || writes == f.writes)
}
