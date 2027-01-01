package session

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/icocoding/agentmate/proxy/dsh"
	"github.com/icocoding/agentmate/proxy/localstate"
)

func dshTestWorkspace(t *testing.T, home, path string, ids []string) {
	t.Helper()
	roster := map[string]any{
		"unit":   map[string]any{"name": "workspace", "version": 2},
		"global": map[string]any{"workspaceIds": []string{"fixture"}},
		"tables": map[string]any{"workspaces": map[string]any{
			"fixture": map[string]any{"path": path, "title": "Agma DSH integration fixture", "sessionIds": ids},
		}},
	}
	if err := os.MkdirAll(filepath.Join(home, "storages"), 0700); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(roster)
	if err := os.WriteFile(filepath.Join(home, "storages", "workspace.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestDSHDesktopTraceUsesSettledJournalRecords(t *testing.T) {
	home := t.TempDir()
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dshTestWorkspace(t, home, project, []string{"trace-fixture"})
	journal := filepath.Join(home, "sessions", "--fixture--", "trace-fixture")
	if err := os.MkdirAll(journal, 0700); err != nil {
		t.Fatal(err)
	}
	header, _ := json.Marshal(map[string]string{"type": "session", "id": "trace-fixture", "cwd": project})
	body := string(header) + `
{"type":"turn/start","seq":1,"time":10,"data":{"turn":1}}
{"type":"user/message","seq":2,"time":12,"data":{"content":[{"type":"text","text":"fixture"}]}}
{"type":"tool/call","seq":3,"time":18,"data":{"callId":"settled","name":"read_file","args":{"private":"never copied"}}}
{"type":"tool/result","seq":4,"time":40,"data":{"message":{"toolCallId":"settled","content":[{"type":"text","text":"never copied"}]}}}
{"type":"tool/call","seq":5,"time":41,"data":{"callId":"pending","name":"pending"}}
{"type":"turn/start","seq":6,"time":50,"data":{"turn":2}}
{"type":"tool/result","seq":7,"time":55,"data":{"message":{"toolCallId":"pending"}}}
{"type":"request/context","seq":8,"data":{"contextWindow":100}}
{"type":"assistant/attempt","seq":9,"data":{"turn":2,"step":1,"stream":[{"type":"chunk","chunk":{"type":"usage","usage":{"inputTokens":9,"outputTokens":5}}}]}}
{"type":"assistant/message","seq":10,"data":{"turn":2,"step":1,"usage":{"inputTokens":14,"outputTokens":25,"cacheReadTokens":30,"cacheWriteTokens":40}}}
`
	if err := os.WriteFile(filepath.Join(journal, "session.v4.jsonl"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	state, err := localstate.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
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
	grants := map[string]Grant{projectID: {Read: true}}
	invoke := func(method string) Result {
		data, _ := json.Marshal(map[string]any{
			"method": method, "params": map[string]string{
				"project_id": projectID, "thread_id": dshThread(projectID, "trace-fixture"),
			},
		})
		return engine.Dispatch(ctx, "fixture", &grants, true, data)
	}
	for _, method := range []string{"threads.read", "threads.read_progress"} {
		reply := invoke(method)
		if !reply.OK {
			t.Fatalf("%s: %+v", method, reply.Error)
		}
		result := reply.Value.(map[string]any)
		usage, _ := result["harness_usage"].(*dsh.SessionUsage)
		if usage == nil || usage.Tokens == nil ||
			*usage.Tokens != (dsh.TokenCounts{Input: 14, Output: 25, CacheRead: 30, CacheWrite: 40}) ||
			usage.LastRequestInput == nil || *usage.LastRequestInput != 84 || usage.ContextWindow != 100 {
			t.Fatalf("%s: unexpected Desktop usage: %s", method, mustMarshal(t, usage))
		}
		records := result["items"].([]map[string]any)
		if method == "threads.read" {
			if len(records) != 1 || records[0]["role"] != "user" {
				t.Fatalf("legacy reader received activity: %v", records)
			}
			continue
		}
		raw, _ := json.Marshal(records)
		if len(records) != 2 || records[1]["role"] != "activity" ||
			!strings.Contains(string(raw), `"command_preview":"read_file"`) ||
			!strings.Contains(string(raw), `"duration_ms":22`) ||
			strings.Contains(string(raw), "never copied") || strings.Contains(string(raw), "pending") {
			t.Fatalf("unexpected Desktop trace: %s", raw)
		}
	}
	delete(grants, projectID)
	if reply := invoke("threads.read_progress"); reply.OK || reply.Error.Code != "FORBIDDEN" {
		t.Fatalf("revoked device could read native usage: %+v", reply)
	}
}

func TestDSHApprovalAndStopAreScopedToTheRunningSession(t *testing.T) {
	home := t.TempDir()
	path, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dshTestWorkspace(t, home, path, []string{"native-fixture"})
	state, err := localstate.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	config, err := DecodeConfig([]byte(mustMarshal(t, Config{DSH: dsh.Config{Home: home}})))
	if err != nil {
		t.Fatalf("DSH discovery required a Codex endpoint: %v", err)
	}
	engine, err := Open(state, config, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	ctx := context.Background()
	if err := engine.RefreshDesktopProjects(ctx); err != nil {
		t.Fatal(err)
	}
	id := dsh.WorkspaceProjectID(home, path)
	project, ok := engine.project(id)
	if !ok {
		t.Fatal("DSH project was not discovered")
	}
	thread := dshThread(id, "native-fixture")
	run := engine.trackDSHRun(project, thread, "current-turn")
	engine.dshPromptControls(run).UpdateContext(&dsh.ContextUsage{Used: 240, Size: 1000})
	if !engine.dshPromptControls(run).Publish("review", "read the fixture") {
		t.Fatal("approval was not published")
	}
	writable := map[string]Grant{id: {Read: true, Send: true}}
	readonly := map[string]Grant{id: {Read: true}}
	invoke := func(grants map[string]Grant, method string, params map[string]string) Result {
		t.Helper()
		data, _ := json.Marshal(map[string]any{"method": method, "params": params})
		return engine.Dispatch(ctx, "test-device", &grants, true, data)
	}
	require := func(result Result, code string) {
		t.Helper()
		if code == "" && !result.OK || code != "" && (result.OK || result.Error.Code != code) {
			t.Fatalf("expected %q: %+v", code, result)
		}
	}
	scope := map[string]string{"project_id": id, "thread_id": thread}
	// A writable phone can review and stop while the native history file is
	// still being flushed. A read-only phone can read only the conversation.
	page := invoke(writable, "threads.read_progress", scope)
	require(page, "")
	value := page.Value.(map[string]any)
	if value["interaction_count"] != 1 || value["execution"] != (dshExecution{Turn: "current-turn", Status: "inProgress", CanStop: true}) {
		t.Fatalf("wrong capabilities: %v", value)
	}
	page = invoke(readonly, "threads.read_progress", scope)
	require(page, "")
	if page.Value.(map[string]any)["execution"] != nil {
		t.Fatal("read-only device saw stopping capability")
	}
	if usage, _ := page.Value.(map[string]any)["harness_usage"].(*dsh.SessionUsage); usage == nil ||
		usage.Context == nil || *usage.Context != (dsh.ContextUsage{Used: 240, Size: 1000}) {
		t.Fatalf("missing read-only conversation context: %s", mustMarshal(t, usage))
	}
	require(invoke(readonly, "interactions.list", scope), "FORBIDDEN")
	history := invoke(writable, "interactions.list", scope)
	require(history, "")
	if !strings.Contains(mustMarshal(t, history.Value), "read the fixture") {
		t.Fatal("approval did not match the original session")
	}
	answer := map[string]string{"project_id": id, "thread_id": thread, "interaction_id": "review", "decision": "accept"}
	require(invoke(readonly, "interactions.respond", answer), "FORBIDDEN")
	answer["thread_id"] = dshThread(id, "other-native-session")
	require(invoke(writable, "interactions.respond", answer), "FORBIDDEN")
	answer["thread_id"] = thread
	require(invoke(writable, "interactions.respond", answer), "")
	require(invoke(writable, "interactions.respond", answer), "INTERACTION_GONE")
	select {
	case decision := <-run.decisions:
		if decision.ID != "review" || !decision.Allow {
			t.Fatalf("wrong approval decision: %v", decision)
		}
	default:
		t.Fatal("decision did not reach the native prompt")
	}
	scope["turn_id"] = "old-turn"
	require(invoke(writable, "turns.stop", scope), "TURN_CHANGED")
	scope["turn_id"] = "current-turn"
	require(invoke(readonly, "turns.stop", scope), "FORBIDDEN")
	for range 2 {
		result := invoke(writable, "turns.stop", scope)
		require(result, "")
		if result.Value != (dshExecution{Turn: "current-turn", Status: "stopRequested"}) {
			t.Fatalf("unexpected stop receipt: %+v", result)
		}
	}
	select {
	case <-run.stop:
	default:
		t.Fatal("stop was not delivered to the exact run")
	}
	engine.finishDSHRun(thread, run)
	engine.trackDSHRun(project, thread, "next-turn")
	require(invoke(writable, "turns.stop", scope), "TURN_CHANGED")
}

func TestDesktopDirectNative(t *testing.T) {
	if os.Getenv("AGMA_TEST_DSH_DESKTOP") != "1" {
		t.Skip("requires signed DSH Desktop")
	}
	root := t.TempDir()
	project := filepath.Join(root, "project")
	home := filepath.Join(root, "dsh")
	// Exercise the relative --state-dir form used by the LAN command.
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	statePath, err := filepath.Rel(cwd, filepath.Join(root, "proxy"))
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{project, home, filepath.Join(home, "profiles", "desktop")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	project, _ = filepath.EvalSymlinks(project)
	dshTestWorkspace(t, home, project, nil)
	var modelCalls atomic.Int32
	const fixturePNG = "iVBORw0KGgoAAAANSUhEUgAAADAAAAAwCAIAAADYYG7QAAAAP0lEQVRYw+3OMQEAIBAAodf+nbWF5wAJWDNnfrLrgJCQkFAdEBISEqoDQkJCQnVASEhIqA4ICQkJ1QEhIaHXLkfjAV/JCw0GAAAAAElFTkSuQmCC"
	var imageCalls atomic.Int32
	var held atomic.Bool
	holdStarted := make(chan struct{}, 1)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		modelCalls.Add(1)
		var input struct {
			Model    string
			Messages json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, "bad request", 400)
			return
		}
		reply := "fixture-first-reply"
		if strings.Contains(string(input.Messages), fixturePNG) {
			imageCalls.Add(1)
		}
		if strings.Contains(string(input.Messages), "fixture-second-message") {
			reply = "fixture-second-reply"
			if !strings.Contains(string(input.Messages), "fixture-first-reply") {
				reply = "fixture-history-missing"
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if strings.Contains(string(input.Messages), "fixture-stop-message") && held.CompareAndSwap(false, true) {
			_, _ = w.Write([]byte(": isolated stream waiting for stop\n\n"))
			w.(http.Flusher).Flush()
			select {
			case holdStarted <- struct{}{}:
			default:
			}
			select {
			case <-r.Context().Done():
			case <-time.After(20 * time.Second):
			}
			return
		}
		for _, delta := range []map[string]any{{"role": "assistant"}, {"content": reply}, {}} {
			var finish any
			if len(delta) == 0 {
				finish = "stop"
			}
			chunk, _ := json.Marshal(map[string]any{"id": "chatcmpl-fixture", "object": "chat.completion.chunk", "model": input.Model, "created": 1, "choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}})
			_, _ = w.Write([]byte("data: " + string(chunk) + "\n\n"))
		}
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer model.Close()
	config := `- id: agent-default-model
  config: {provider: agma-fixture, model: fixture-model}
- id: llm-pi-ai
  config:
    providers:
      agma-fixture:
        api: openai-completions
        apiKeyEnv: AGMA_FIXTURE_KEY
        baseURL: ` + model.URL + `/v1
        models:
          - id: fixture-model
            name: Agma fixture
          - id: fixture-vision
            name: Agma vision fixture
            input: [text, image]
`
	if err := os.WriteFile(filepath.Join(home, "profiles", "desktop", "cordis.patch.yml"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".credentials.yaml"), []byte("version: 1\nrefs:\n  AGMA_FIXTURE_KEY: loopback-only-placeholder\nrecords: {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := dsh.InstallRegistration(home); err != nil {
		t.Fatal(err)
	}
	state, err := localstate.Open(statePath)
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	engine, err := Open(state, Config{DSH: dsh.Config{Home: home, App: os.Getenv("AGMA_TEST_DSH_DESKTOP_APP")}, Projects: []Project{
		{ID: "desktop", Label: "DSH fixture", Path: project, Host: "dsh"},
		{ID: "codex", Label: "Codex fixture", Path: project},
	}}, "dsh-cursor-test")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	leases := map[string]Grant{"desktop": {Read: true, Send: true, Create: true}, "codex": {Read: true, Send: true, Create: true}}
	call := func(device, id, method string, data map[string]any) Result {
		t.Helper()
		raw, _ := json.Marshal(map[string]any{"request_id": id, "method": method, "params": data})
		return engine.Dispatch(ctx, device, &leases, true, raw)
	}
	require := func(rs Result) any {
		t.Helper()
		if !rs.OK {
			t.Fatalf("operation denied: %#v", rs.Error)
		}
		return rs.Value
	}
	awaitReply := func(id string) {
		t.Helper()
		deadline := time.Now().Add(25 * time.Second)
		for time.Now().Before(deadline) {
			status := call("phone", "", "requests.status", map[string]any{"request_id": id})
			if status.OK {
				receipt := status.Value.(Receipt)
				if receipt.State == "has_reply" {
					return
				}
				if receipt.State == "failed" {
					t.Fatalf("native response failed: %+v, model calls %d", receipt.Error, modelCalls.Load())
				}
			}
			time.Sleep(250 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for native receipt, model calls %d", modelCalls.Load())
	}

	const first = "10000000000000000000000000000001"
	const second = "10000000000000000000000000000002"
	const busy = "10000000000000000000000000000003"
	options, err := engine.dsh.Probe(ctx, statePath, project)
	if err != nil {
		t.Fatalf("real DSH ACP catalog probe failed: %v", err)
	}
	t.Log("native ACP handshake; selected model exposed:", options.Model().Current != "")
	if !strings.Contains(options.Model().Current, "fixture-model") {
		t.Fatal("isolated Desktop ACP did not select the loopback fixture")
	}

	create := map[string]any{"project_id": "desktop", "text": "fixture-first-message", "model": options.Model().Current}
	receipt := require(call("phone", first, "threads.create", create)).(Receipt)
	if receipt.State != "submitted" || dshNative("desktop", receipt.ThreadID) == "" {
		t.Fatalf("new native session not submitted: %+v", receipt.Error)
	}
	retry := require(call("phone", first, "threads.create", create)).(Receipt)
	if retry.ThreadID != receipt.ThreadID {
		t.Fatal("retry created a different native session")
	}
	awaitReply(first)

	nativeID := dshNative("desktop", receipt.ThreadID)
	dshTestWorkspace(t, home, project, []string{nativeID})
	scope := map[string]any{"project_id": "desktop", "thread_id": receipt.ThreadID}
	history := require(call("phone", "", "threads.read", scope)).(map[string]any)
	if history["thread"].(map[string]any)["native_id"] != nativeID {
		t.Fatal("missing native thread ID")
	}
	if !strings.Contains(mustMarshal(t, history), "fixture-first-reply") {
		t.Fatal("native journal did not contain the first reply")
	}
	owner, err := engine.dsh.Open(ctx, ctx, statePath, project, nativeID)
	if err != nil {
		t.Fatal(err)
	}
	_, conflict := engine.dsh.Open(ctx, ctx, statePath, project, nativeID)
	if !errors.Is(conflict, dsh.ErrBusy) {
		owner.Close()
		t.Fatalf("second lease: %v", conflict)
	}
	send := map[string]any{"project_id": "desktop", "thread_id": receipt.ThreadID, "text": "fixture-second-message", "model": options.Model().Current}
	denied := call("phone", busy, "messages.send", send)
	if denied.OK || denied.Error.Code != "HARNESS_DESKTOP_BUSY" {
		owner.Close()
		t.Fatal("busy original conversation accepted a second writer")
	}
	owner.Close()
	if got := require(call("phone", second, "messages.send", send)).(Receipt); got.ThreadID != receipt.ThreadID || got.State != "submitted" {
		t.Fatalf("resume was not submitted: %+v", got.Error)
	}
	awaitReply(second)
	_ = require(call("phone", second, "messages.send", send))
	history = require(call("phone", "", "threads.read", scope)).(map[string]any)
	if body := mustMarshal(t, history); !strings.Contains(body, "fixture-second-reply") || strings.Contains(body, "fixture-history-missing") {
		t.Fatal("native resume did not retain the first exchange")
	}
	if got := modelCalls.Load(); got != 2 {
		t.Fatalf("expected two native model prompts; got %d", got)
	}
	const interrupt = "10000000000000000000000000000004"
	send["text"] = "fixture-stop-message"
	if result := require(call("phone", interrupt, "messages.send", send)).(Receipt); result.State != "submitted" {
		t.Fatalf("native stop fixture did not start: %+v", result)
	}
	select {
	case <-holdStarted:
	case <-time.After(12 * time.Second):
		t.Fatal("native DSH did not enter its local model request")
	}
	progress := require(call("phone", "", "threads.read_progress", scope)).(map[string]any)
	execution := progress["execution"].(dshExecution)
	if !execution.CanStop || execution.Turn == "" {
		t.Fatal("active native session did not expose its exact stop capability")
	}
	require(call("phone", "", "turns.stop", map[string]any{
		"project_id": "desktop", "thread_id": receipt.ThreadID, "turn_id": execution.Turn,
	}))
	stopped := false
	for deadline := time.Now().Add(12 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		check := require(call("phone", "", "requests.status", map[string]any{"request_id": interrupt})).(Receipt)
		if check.State == "interrupted" {
			stopped = true
			break
		}
		if check.State == "failed" {
			t.Fatalf("native DSH stop failed: %+v", check.Error)
		}
	}
	if !stopped {
		t.Fatal("native DSH did not confirm stopping the original request")
	}
	t.Log("native DSH stopped the exact running conversation while the local fixture model was still responding")
	catalog := require(call("phone", "", "models.list", scope)).(map[string]any)
	images := catalog["image_models"].([]string)
	if len(images) != 1 || !strings.Contains(images[0], "fixture-vision") {
		t.Fatalf("expected only the configured image route: %v", images)
	}
	const upload = "10000000000000000000000000000005"
	const imageTurn = "10000000000000000000000000000006"
	png, err := base64.StdEncoding.DecodeString(fixturePNG)
	if err != nil {
		t.Fatal(err)
	}
	chunk := map[string]any{"project_id": "desktop", "thread_id": receipt.ThreadID,
		"upload_id": upload, "file_name": "test.png", "file_size": len(png), "offset": 0, "chunk": fixturePNG}
	require(call("phone", "", "attachments.put", chunk))
	prompt := map[string]any{"project_id": "desktop", "thread_id": receipt.ThreadID,
		"model": images[0], "attachments": []string{upload}}
	if call("different-phone", imageTurn, "messages.send", prompt).OK {
		t.Fatal("another phone re-used the original upload")
	}
	if got := require(call("phone", imageTurn, "messages.send", prompt)).(Receipt); got.State != "submitted" {
		t.Fatalf("image prompt failed: %+v", got.Error)
	}
	awaitReply(imageTurn)
	if imageCalls.Load() != 1 {
		t.Fatalf("expected one image request, got %d", imageCalls.Load())
	}
	history = require(call("phone", "", "threads.read", scope)).(map[string]any)
	var messageID string
	for _, item := range history["items"].([]map[string]any) {
		if item["image_count"] == 1 {
			messageID = item["id"].(string)
		}
	}
	preview := map[string]any{"project_id": "desktop", "thread_id": receipt.ThreadID,
		"message_id": messageID, "image_index": 0}
	if messageID == "" || require(call("phone", "", "images.preview", preview)).(map[string]string)["data"] != fixturePNG {
		t.Fatal("the image-only message was not restored from the native journal")
	}
	prompt["model"] = options.Model().Current
	unsupported := require(call("phone", "10000000000000000000000000000007", "messages.send", prompt)).(Receipt)
	if unsupported.Error == nil || unsupported.Error.Code != "DSH_IMAGE_UNSUPPORTED" {
		t.Fatalf("the text route should reject the image: %+v", unsupported)
	}
	t.Log("image-only prompt, native image history, device isolation and text-only rejection verified")
	if bad := call("different-phone", "", "requests.status", map[string]any{"request_id": first}); bad.OK {
		t.Fatal("other device read the receipt")
	}
	if bad := call("phone", "", "threads.read", map[string]any{"project_id": "codex", "thread_id": receipt.ThreadID}); bad.OK {
		t.Fatal("Codex project read a DSH conversation")
	}
	delete(leases, "desktop")
	if call("phone", "", "images.preview", preview).OK {
		t.Fatal("revoked grant still allowed image preview")
	}
	if call("phone", "", "threads.read", scope).OK || call("phone", "", "requests.status", map[string]any{"request_id": second}).OK || call("phone", busy, "messages.send", send).OK {
		t.Fatal("revoked grant still allowed reading, writing, or checking a receipt")
	}
	t.Log("signed Desktop ACP, native ID, established conversation resumed with history, a busy owner rejected, duplicate requests did not prompt again, and host/device grants were enforced")
}

func mustMarshal(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestDSHRosterReadScope(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	home := filepath.Join(root, "dsh")
	if err := os.MkdirAll(project, 0700); err != nil {
		t.Fatal(err)
	}
	project, _ = filepath.EvalSymlinks(project)
	const id = "fixture-native-id"
	dshTestWorkspace(t, home, project, []string{id})
	nativeDir := filepath.Join(home, "sessions", "--fixture", "native-log-directory")
	if err := os.MkdirAll(nativeDir, 0700); err != nil {
		t.Fatal(err)
	}
	log, err := os.Create(filepath.Join(nativeDir, "session.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []any{
		map[string]any{"type": "session", "id": id, "cwd": project},
		map[string]any{"type": "turn/start", "seq": 1},
		map[string]any{"type": "user/message", "seq": 2, "data": map[string]any{
			"id": "original", "content": []map[string]string{{"type": "text", "text": "Fixture native history"}},
		}},
	} {
		if err := json.NewEncoder(log).Encode(row); err != nil {
			t.Fatal(err)
		}
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	state, err := localstate.Open(filepath.Join(root, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	engine, err := Open(state, Config{DSH: dsh.Config{Home: home}, Projects: []Project{
		{Host: "dsh", ID: "dsh", Path: project}, {Host: "codex", ID: "codex", Path: project},
	}}, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	grants := map[string]Grant{"dsh": {Read: true}, "codex": {Read: true, Send: true}}
	call := func(projectID, method string) Result {
		payload, _ := json.Marshal(map[string]any{"request_id": "10000000000000000000000000000001", "method": method, "params": map[string]any{
			"project_id": projectID, "thread_id": dshThread("dsh", id),
		}})
		return engine.Dispatch(context.Background(), "fixture-device", &grants, true, payload)
	}
	row := call("dsh", "threads.read")
	if !row.OK || !strings.Contains(mustMarshal(t, row.Value), "Fixture native history") {
		t.Fatalf("could not read an authorized native journal: %+v", row.Error)
	}
	if row.Value.(map[string]any)["thread"].(map[string]any)["can_send"] != false {
		t.Fatal("a read-only pairing was offered write access")
	}
	if call("codex", "threads.read").OK || call("dsh", "messages.send").OK {
		t.Fatal("a different host or the read-only device accessed a write")
	}
	dshTestWorkspace(t, home, project, nil)
	if call("dsh", "threads.read").OK {
		t.Fatal("removing the native session from its Desktop project did not revoke access")
	}
}

func TestDSHSummaryDistinguishesDesktopUseFromRunningTurn(t *testing.T) {
	project := Project{ID: "p"}
	cases := []struct {
		name      string
		row       dsh.Session
		execution dshExecution
		approvals int
		want      string
	}{
		{"idle", dsh.Session{ID: "s"}, dshExecution{}, 0, "idle"},
		{"open in desktop", dsh.Session{ID: "s", Busy: true}, dshExecution{}, 0, "desktop"},
		{"desktop turn", dsh.Session{ID: "s", Busy: true, OpenTurn: "3"}, dshExecution{}, 0, "running"},
		{"proxy turn", dsh.Session{ID: "s"}, dshExecution{Turn: "1"}, 0, "running"},
		{"failed turn", dsh.Session{ID: "s", LastTurnFailed: true}, dshExecution{}, 0, "failed"},
		{"new execution", dsh.Session{ID: "s", LastTurnFailed: true}, dshExecution{Turn: "2"}, 0, "running"},
		{"approval", dsh.Session{ID: "s", Busy: true}, dshExecution{Turn: "1"}, 1, "approval"},
		{"desktop approval", dsh.Session{ID: "s", Busy: true, OpenTurn: "3", PendingApprovals: 1}, dshExecution{}, dshApprovals(dsh.Session{PendingApprovals: 1}, 0), "approval"},
	}
	for _, c := range cases {
		got := dshSummary(project, c.row, true, c.execution, c.approvals)["run_status"]
		if got != c.want {
			t.Errorf("%s: run_status = %v, want %s", c.name, got, c.want)
		}
	}
}
