package lan

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/icocoding/agentmate/proxy/codex"
	"github.com/icocoding/agentmate/proxy/connection"
	"github.com/icocoding/agentmate/proxy/fileexport"
	"github.com/icocoding/agentmate/proxy/localstate"
	"github.com/icocoding/agentmate/proxy/session"
)

func TestCLIProfilesReachPairedProjectOperations(t *testing.T) {
	root := t.TempDir()
	t.Setenv("DSH_HOME", filepath.Join(root, "empty-desktop"))
	state, err := localstate.Open(filepath.Join(root, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	codexHost := (&fakeHost{
		projects: []fields{{"id": "remote-codex-project", "name": "CLI Codex project", "roots": []fields{{"path": "/not-mounted-codex-workspace"}}}},
		threads:  map[string]codex.Thread{}, history: map[string][]fields{}, queued: map[string][]fields{},
	}).server()
	defer codexHost.Close()
	const dshToken = "fixture-DSH-cli-token"
	dshHost := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != connection.HarnessPath || r.Header.Get("Authorization") != "Bearer "+dshToken {
			t.Error("DSH authentication did not reach the configured host")
			http.Error(w, "unauthorized", 401)
			return
		}
		var req struct {
			ID, Method string
			Params     fields
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		output := fields{}
		switch req.Method {
		case "remote.projects.list":
			output["projects"] = []fields{{"id": "dsh:service-project", "label": "CLI DSH project", "can_create": true}}
		case "remote.threads.list":
			if req.Params["project_id"] != "dsh:service-project" {
				t.Error("DSH project ID was not bound to the host")
			}
			output["threads"] = []fields{{"id": "dsh:service-thread", "title": "DSH CLI native thread", "can_send": true}}
		case "threads.read", "threads.read_progress":
			if req.Params["thread_id"] != "dsh:service-thread" {
				t.Error("DSH thread ID was not translated")
			}
			output["thread"] = fields{"id": "dsh:service-thread", "title": "DSH CLI native thread", "can_send": true}
			output["items"] = []fields{{"id": "message", "text": "remote conversation", "role": "assistant"}}
			output["interaction_count"] = 1
		case "messages.read":
			if req.Params["thread_id"] != "dsh:service-thread" || req.Params["message_id"] != "message" {
				t.Error("message expansion was not scoped to the original DSH conversation")
			}
			if req.Params["offset"] == float64(0) {
				output = fields{"text": "中文", "next_offset": 6, "next_cursor": "service-cursor"}
			} else {
				if req.Params["offset"] != float64(6) || req.Params["cursor"] != "service-cursor" {
					t.Error("DSH CLI did not receive the bound host cursor")
				}
				output["text"] = "尾部"
			}
		case "interactions.list":
			if req.Params["thread_id"] != "dsh:service-thread" {
				t.Error("DSH approval list did not reach the original native thread")
			}
			output["interactions"] = []fields{{"id": "cli-review", "kind": "permissions", "detail": "Read fixture"}}
		case "interactions.respond":
			if req.Params["thread_id"] != "dsh:service-thread" || req.Params["interaction_id"] != "cli-review" ||
				req.Params["decision"] != "decline" {
				t.Errorf("DSH approval did not reach the original request: %v", req.Params)
			}
			output["status"] = "submitted"
		case "turns.stop":
			if req.Params["thread_id"] != "dsh:service-thread" || req.Params["turn_id"] != "cli-running-turn" {
				t.Errorf("DSH CLI stop was not scoped to the original execution: %v", req.Params)
			}
			output["turn_id"], output["status"] = "cli-running-turn", "stopRequested"
		case "threads.create", "messages.send", "requests.status":
			if req.Method == "threads.create" && req.Params["project_id"] != "dsh:service-project" {
				t.Error("DSH native project missing from creation")
			}
			if req.Method == "requests.status" {
				req.ID, _ = req.Params["request_id"].(string)
			}
			if req.ID == "" {
				t.Error("remote request ID missing")
			}
			output = fields{"request_id": req.ID, "thread_id": "dsh:service-thread", "state": "submitted"}
		default:
			t.Errorf("unexpected remote method %s", req.Method)
			http.Error(w, "unsupported", 400)
			return
		}
		_ = json.NewEncoder(w).Encode(fields{"ok": true, "result": output})
	}))
	defer dshHost.Close()

	engine, err := session.Open(state, session.Config{}, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	const host = "127.0.0.1:63660"
	path := filepath.Join(root, "config.json")
	if err := os.WriteFile(path, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	admin := &lanAdmin{service: &lanService{engine: engine, state: state}, configPath: path, host: host, csrf: "fixture"}
	control := func(method, query string, form url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+"/connections"+query, strings.NewReader(form.Encode()))
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("Origin", "http://"+host)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		output := httptest.NewRecorder()
		admin.ServeHTTP(output, r)
		return output
	}
	save := func(kind, label, endpoint, token string) {
		t.Helper()
		page := control("GET", "?new="+kind, nil).Body.String()
		matches := regexp.MustCompile(`name="revision" value="([a-f0-9]+)"`).FindStringSubmatch(page)
		if len(matches) != 2 {
			t.Fatal("shared CLI editor missing")
		}
		form := url.Values{"action": {"save"}, "csrf": {"fixture"}, "revision": {matches[1]}, "id": {""},
			"kind": {kind}, "label": {label}, "endpoint": {endpoint}, "token": {token}}
		if out := control("POST", "", form); out.Code != 303 {
			t.Fatalf("saving CLI connection returned %d", out.Code)
		}
	}
	save(connection.Codex, "Codex CLI fixture", "ws"+strings.TrimPrefix(codexHost.URL, "http"), "fixture-host")
	save(connection.Harness, "DSH CLI fixture", dshHost.URL, dshToken)
	profiles, revision, err := admin.readCLIProfiles()
	if err != nil || len(profiles) != 2 {
		t.Fatal("profiles were not saved")
	}
	var did string
	for id, profile := range profiles {
		out := control("GET", "?edit="+id, nil)
		if out.Code != 200 || !strings.Contains(out.Body.String(), "删除连接") || strings.Contains(out.Body.String(), profile.Token) {
			t.Fatal("saved connection editor did not protect its token")
		}
		if profile.Kind == connection.Harness {
			did = id
		}
	}
	engine.RefreshCLI(context.Background())
	grants := map[string]session.Grant{}
	names := map[string]string{}
	for _, p := range engine.Projects() {
		grants[p.ID] = session.Grant{Read: true, Send: true, Create: true}
		names[p.Label] = p.ID
	}
	if len(names) != 2 {
		t.Fatalf("paired catalog did not discover both CLI hosts: %v", names)
	}
	const codexReq = "10101010101010101010101010101010"
	const dshReq = "20202020202020202020202020202020"
	invoke := func(method, id string, params fields) session.Result {
		t.Helper()
		raw, _ := json.Marshal(fields{"method": method, "request_id": id, "params": params})
		return engine.Dispatch(context.Background(), "paired", &grants, true, raw)
	}
	directory := invoke("connections.list", "", fields{})
	if !directory.OK {
		t.Fatalf("scoped connection directory: %+v", directory.Error)
	}
	browserRows := directory.Value.(map[string]any)["connections"].([]map[string]string)
	if len(browserRows) != 2 {
		t.Fatalf("paired directory found %d connections", len(browserRows))
	}
	for _, row := range browserRows {
		if row["id"] == "" || row["label"] == "" || len(row) != 3 {
			t.Fatal("directory did not return only opaque IDs, labels and kinds")
		}
	}

	cp, dp := names["CLI Codex project"], names["CLI DSH project"]
	created := invoke("threads.create", codexReq, fields{"project_id": cp, "text": "native CLI turn"})
	if !created.OK {
		t.Fatalf("Codex CLI create: %+v", created.Error)
	}
	cliThread := created.Value.(session.Receipt).ThreadID
	for _, method := range []string{"project.files.list", "project.files.read"} {
		if r := invoke(method, "", fields{"project_id": cp, "thread_id": cliThread}); r.OK || r.Error.Code != "PROJECT_FILES_UNAVAILABLE" {
			t.Fatalf("remote Codex has no browsable project directory: %+v", r)
		}
		if r := invoke(method, "", fields{"project_id": cp, "thread_id": "unrelated"}); r.OK || r.Error.Code != "FORBIDDEN" {
			t.Fatalf("remote Codex file request did not validate conversation membership: %+v", r)
		}
	}
	for _, method := range []string{"threads.list", "threads.create", "requests.status"} {
		params := fields{"project_id": dp, "text": "native DSH turn"}
		request := dshReq
		if method == "threads.list" {
			params = fields{"project_id": dp}
			request = ""
		}
		if method == "requests.status" {
			params = fields{"request_id": dshReq}
			request = ""
		}
		out := invoke(method, request, params)
		if !out.OK {
			t.Fatalf("DSH CLI %s: %+v", method, out.Error)
		}
		b, _ := json.Marshal(out.Value)
		if strings.Contains(string(b), `"dsh:service-thread"`) {
			t.Fatal("DSH CLI returned an unbound thread ID")
		}
	}
	list := invoke("threads.list", "", fields{"project_id": dp})
	thread := list.Value.(map[string]any)["threads"].([]any)[0].(map[string]any)["id"]
	scope := fields{"project_id": dp, "thread_id": thread}
	message := fields{"project_id": dp, "thread_id": thread, "message_id": "message", "offset": 0}
	firstPage := invoke("messages.read", "", message)
	if !firstPage.OK {
		t.Fatalf("DSH CLI first message page: %+v", firstPage.Error)
	}
	cursor, _ := firstPage.Value.(map[string]any)["next_cursor"].(string)
	if cursor == "" || cursor == "service-cursor" {
		t.Fatal("DSH CLI cursor was not bound to the direct device")
	}
	message["cursor"], message["offset"] = cursor, 7
	if rejected := invoke("messages.read", "", message); rejected.OK || rejected.Error.Code != "CURSOR_INVALID" {
		t.Fatalf("DSH CLI used a cursor at the wrong offset: %+v", rejected)
	}
	message["offset"] = 6
	lastPage := invoke("messages.read", "", message)
	if !lastPage.OK || lastPage.Value.(map[string]any)["text"] != "尾部" {
		t.Fatalf("DSH CLI last message page: %+v", lastPage)
	}
	if r := invoke("interactions.list", "", scope); !r.OK {
		t.Fatalf("DSH CLI interactions: %v", r.Error)
	}
	choice := fields{"project_id": dp, "thread_id": thread, "interaction_id": "cli-review", "decision": "decline"}
	if r := invoke("interactions.respond", "", choice); !r.OK {
		t.Fatalf("DSH CLI choice: %v", r.Error)
	}
	stop := fields{"project_id": dp, "thread_id": thread, "turn_id": "cli-running-turn"}
	if r := invoke("turns.stop", "", stop); !r.OK || r.Value.(map[string]any)["status"] != "stopRequested" {
		t.Fatalf("DSH CLI stop: %+v", r)
	}
	grants[dp] = session.Grant{Read: true}
	if r := invoke("interactions.respond", "", choice); r.OK || r.Error.Code != "FORBIDDEN" {
		t.Fatal("read-only DSH CLI device could submit an approval")
	}
	if r := invoke("interactions.list", "", scope); r.OK || r.Error.Code != "FORBIDDEN" {
		t.Fatal("read-only DSH CLI device could see the pending approvals")
	}
	if r := invoke("turns.stop", "", stop); r.OK || r.Error.Code != "FORBIDDEN" {
		t.Fatal("read-only DSH CLI device could stop the running turn")
	}
	readonly := invoke("threads.read_progress", "", scope).Value.(map[string]any)
	if readonly["interaction_count"] != nil || readonly["thread"].(map[string]any)["can_send"] != false {
		t.Fatal("DSH CLI thread announced approvals or a composer to a read-only device")
	}
	if out := control("POST", "", url.Values{"action": {"remove"}, "csrf": {"fixture"}, "revision": {revision}, "id": {did}}); out.Code != 303 {
		t.Fatalf("removing DSH CLI profile returned %d", out.Code)
	}
	engine.RefreshCLI(context.Background())
	if out := invoke("requests.status", "", fields{"request_id": dshReq}); out.OK || out.Error.Code != "FORBIDDEN" {
		t.Fatal("removed DSH profile retained access to native receipts")
	}
}

func TestCodexCLIReadsOnlyExportedFilesFromTheAuthorizedMessage(t *testing.T) {
	root := t.TempDir()
	t.Setenv("DSH_HOME", filepath.Join(root, "empty-desktop"))
	const (
		projectPath       = "C:\\Synthetic\\Codex"
		nativeProject     = "cli-file-project"
		threadID          = "cli-file-thread"
		connectionID      = "remote-codex"
		otherConnectionID = "other-codex"
		exportToken       = "only-local-synthetic-file-export-token"
	)
	host := (&fakeHost{
		projects: []fields{{"id": nativeProject, "name": "CLI files", "roots": []fields{{"path": projectPath}}}},
		threads:  map[string]codex.Thread{threadID: {ID: threadID, ProjectID: nativeProject, CWD: projectPath}},
		history: map[string][]fields{threadID: {
			{"turnId": "turn", "item": fields{"id": "item", "type": "agentMessage",
				"text": "[Report](output/report.txt) [Other directory](notes.txt) [Windows path](file:///C:/Synthetic/Codex/output/report.txt)"}},
			{"turnId": "turn", "item": fields{"id": "photo", "type": "userMessage", "content": []fields{
				{"type": "localImage", "path": projectPath + "\\output\\photo.png"},
			}}},
		}},
	}).server()
	defer host.Close()
	endpoint := "ws" + strings.TrimPrefix(host.URL, "http")
	exportDir := filepath.Join(root, "only-exported-files")
	if err := os.Mkdir(exportDir, 0700); err != nil {
		t.Fatal(err)
	}
	report := strings.Repeat("Synthetic remote file\n", 6000)
	for name, body := range map[string]string{"report.txt": report, "unlinked.txt": "Not a message reference"} {
		if err := os.WriteFile(filepath.Join(exportDir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	png, err := base64.StdEncoding.DecodeString(nativePreviewPNG)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(exportDir, "photo.png"), png, 0600); err != nil {
		t.Fatal(err)
	}
	fileServer := httptest.NewServer(fileexport.Handler(exportDir, exportToken, session.ReadFileExport))
	defer fileServer.Close()
	tokenFile := filepath.Join(root, "files.token")
	if err := os.WriteFile(tokenFile, []byte(exportToken), 0600); err != nil {
		t.Fatal(err)
	}
	configJSON, err := json.Marshal(fields{"remote_files": []fileexport.Grant{{
		Connection: connectionID, CodexURL: endpoint, Project: projectPath, Directory: projectPath + "\\output",
		Origin: fileServer.URL, TokenFile: tokenFile,
	}}})
	if err != nil {
		t.Fatal(err)
	}
	config, err := session.DecodeConfig(configJSON)
	if err != nil {
		t.Fatal(err)
	}
	disk, err := localstate.Open(filepath.Join(root, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer disk.Close()
	if err := disk.Save(connection.ProfilesFile, map[string]connection.Profile{
		connectionID:      {ID: connectionID, Kind: connection.Codex, Label: "CLI", Endpoint: endpoint, Token: "fixture-host"},
		otherConnectionID: {ID: otherConnectionID, Kind: connection.Codex, Label: "Other CLI", Endpoint: endpoint, Token: "fixture-host"},
	}); err != nil {
		t.Fatal(err)
	}
	engine, err := session.Open(disk, config, "remote-files-fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	engine.RefreshCLI(context.Background())
	var projectID, otherProjectID string
	for _, project := range engine.Projects() {
		switch project.SourceID {
		case connectionID:
			projectID = project.ID
		case otherConnectionID:
			otherProjectID = project.ID
		}
	}
	if projectID == "" || otherProjectID == "" {
		t.Fatal("both configured Codex CLI projects must be visible to the operator")
	}

	identity, cert, err := loadLANIdentity(disk, netip.MustParseAddr("127.0.0.1"))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := newLANService(disk, engine, identity.Cert, "Local fixture", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(svc)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}
	server.StartTLS()
	defer server.Close()
	rootCert, err := x509.ParseCertificate(identity.Cert)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(rootCert)
	client := &http.Client{Timeout: 6 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}}
	defer client.CloseIdleConnections()
	pair := func(grants map[string]session.Grant) string {
		t.Helper()
		if err := svc.generateInvitation(server.URL, identity.Cert, nil); err != nil {
			t.Fatal(err)
		}
		token, err := lanToken()
		if err != nil {
			t.Fatal(err)
		}
		request := ask(client, server.URL, token, lanAPI+"/pair", fields{"ticket": svc.claim.ticket, "label": "Fixture phone"}, false)
		code, ok := request.result["verification"].(string)
		if request.err != nil || request.status != 200 || !ok {
			t.Fatalf("pairing did not return a code: %+v", request)
		}
		if err := svc.approve(code, lanDevice{Grants: &grants}); err != nil {
			t.Fatal(err)
		}
		return token
	}
	token := pair(map[string]session.Grant{projectID: {Read: true}, otherProjectID: {Read: true}})
	second := pair(map[string]session.Grant{otherProjectID: {Read: true}})
	third := pair(map[string]session.Grant{projectID: {Read: true}})
	read := func(token, project, message, ref, cursor string, offset int) testRequest {
		t.Helper()
		p := fields{"project_id": project, "thread_id": threadID, "message_id": message, "file_ref": ref, "offset": offset}
		if cursor != "" {
			p["cursor"] = cursor
		}
		result := ask(client, server.URL, token, lanV2, fields{"method": "files.read", "params": p}, false)
		if result.err != nil || result.status != 200 {
			t.Fatalf("LAN file request failed: %+v", result)
		}
		return result
	}
	t.Run("native Windows photo uses its exact export and paired project", func(t *testing.T) {
		preview := func(token, project string) testRequest {
			return ask(client, server.URL, token, lanV2, fields{"method": "images.preview", "params": fields{
				"project_id": project, "thread_id": threadID, "message_id": "turn/photo", "image_index": 0,
			}}, false)
		}
		if got := preview(token, projectID); got.code() != "" || got.data()["data"] != nativePreviewPNG {
			t.Fatalf("exported image did not load: %s", got.code())
		}
		if got := preview(token, otherProjectID).code(); got != "IMAGE_UNAVAILABLE" {
			t.Fatalf("a different CLI profile shared the image export: %q", got)
		}
		if got := preview(second, projectID).code(); got != "FORBIDDEN" {
			t.Fatalf("a device without project access could read an image: %q", got)
		}
	})
	first := read(token, projectID, "turn/item", "output/report.txt", "", 0)
	chunk := first.data()
	cursor, ok := chunk["next_cursor"].(string)
	if !ok || chunk["name"] != "report.txt" || chunk["offset"] != float64(0) {
		t.Fatalf("first chunk is missing the file metadata or cursor: %q", first.code())
	}
	payload, err := base64.StdEncoding.DecodeString(chunk["data"].(string))
	if err != nil {
		t.Fatal(err)
	}
	last := read(token, projectID, "turn/item", "file:///C:/Synthetic/Codex/output/report.txt", cursor, len(payload))
	lastChunk := last.data()
	tail, ok := lastChunk["data"].(string)
	if !ok || lastChunk["next_cursor"] != nil {
		t.Fatalf("second chunk did not finish the Windows file: %q", last.code())
	}
	remaining, err := base64.StdEncoding.DecodeString(tail)
	if err != nil || string(append(payload, remaining...)) != report {
		t.Fatal("returned bytes differ from the exported file")
	}
	if actual := read(third, projectID, "turn/item", "output/report.txt", cursor, len(payload)).code(); actual != "CURSOR_INVALID" {
		t.Fatalf("a second authorized device could use the first device's cursor: %q", actual)
	}
	for _, attempt := range []struct{ token, project, message, ref, code string }{
		{second, projectID, "turn/item", "output/report.txt", "FORBIDDEN"},
		{token, otherProjectID, "turn/item", "output/report.txt", "FILE_UNAVAILABLE"},
		{token, projectID, "turn/item", "output/unlinked.txt", "FILE_UNAVAILABLE"},
		{token, projectID, "turn/missing", "output/report.txt", "FILE_UNAVAILABLE"},
		{token, projectID, "turn/item", "notes.txt", "FILE_UNAVAILABLE"},
	} {
		if actual := read(attempt.token, attempt.project, attempt.message, attempt.ref, "", 0).code(); actual != attempt.code {
			t.Fatalf("scope check: got %q, want %q", actual, attempt.code)
		}
	}
	if err := os.WriteFile(filepath.Join(exportDir, "report.txt"), []byte(strings.Repeat("!", len(report))), 0600); err != nil {
		t.Fatal(err)
	}
	if actual := read(token, projectID, "turn/item", "output/report.txt", cursor, len(payload)).code(); actual != "CURSOR_INVALID" {
		t.Fatalf("changed file accepted an old cursor: %q", actual)
	}
}
