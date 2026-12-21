package lan

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/icocoding/agentmate/proxy/codex"
	"github.com/icocoding/agentmate/proxy/dsh"
	"github.com/icocoding/agentmate/proxy/localstate"
	"github.com/icocoding/agentmate/proxy/session"
)

func TestLocalConnectionsEditsTheActiveConfigFile(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, "proxy-config.json")
	tokenPath := filepath.Join(dir, "host-token")
	const tokenContents = "private-test-host-credential"
	if err := os.WriteFile(tokenPath, []byte(tokenContents), 0600); err != nil {
		t.Fatal(err)
	}
	original := map[string]any{
		"app_server": map[string]string{"url": "ws://127.0.0.1:4500", "token_file": tokenPath},
		"workspaces": []map[string]string{{"id": "kept", "path": dir, "label": "Existing project"}},
		"threads":    []session.ThreadGrant{{ID: "session-fixture", Project: "kept", Read: true}},
		"extension":  "retained-but-private",
	}
	if err := localstate.SaveFile(configPath, original); err != nil {
		t.Fatal(err)
	}
	raw, err := localstate.Read(configPath, session.ConfigMaxBytes)
	if err != nil {
		t.Fatal(err)
	}
	const host = "127.0.0.1:63660"
	a := &lanAdmin{service: &lanService{}, configPath: configPath, revision: lanDigest(raw), host: host, csrf: "fixture-csrf"}
	request := func(method, origin, query string, form url.Values) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "http://"+host+"/connections"+query, strings.NewReader(form.Encode()))
		r.RemoteAddr = "127.0.0.1:12345"
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w
	}
	overview := request(http.MethodGet, "", "", nil)
	for _, expected := range []string{`id="desktop-services"`, `class="connection-section remote-services"`, `href="/connections?projects=codex"`, `href="/connections?projects=dsh"`} {
		if !strings.Contains(overview.Body.String(), expected) {
			t.Fatalf("shared connection overview lacks %s", expected)
		}
	}
	form := url.Values{"csrf": {"fixture-csrf"}, "revision": {a.revision}, "action": {"set-dsh-acp"}, "enabled": {"0"}}
	if w := request(http.MethodPost, "http://elsewhere.test", "", form); w.Code != http.StatusForbidden {
		t.Fatalf("cross-origin save returned %d", w.Code)
	}
	if w := request(http.MethodPost, "http://"+host, "", form); w.Code != http.StatusSeeOther {
		t.Fatalf("config save returned %d: %s", w.Code, w.Body.String())
	}
	if w := request(http.MethodPost, "http://"+host, "", form); w.Code != http.StatusConflict {
		t.Fatalf("stale form returned %d", w.Code)
	}
	saved, err := session.LoadConfig(configPath)
	if err != nil || saved.Host.URL != "ws://127.0.0.1:4500" || len(saved.Threads) != 1 || !saved.DSH.Disabled {
		t.Fatal("disabling DSH ACP must preserve the Codex host and session grants")
	}
	contents, err := localstate.Read(configPath, session.ConfigMaxBytes)
	if err != nil || !strings.Contains(string(contents), "retained-but-private") {
		t.Fatal("saving connections must preserve extension fields")
	}
}

func TestConfiguredCodexProjectCanBeManagedWhenDiscoveryIsUnavailable(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "fixture Codex unavailable", http.StatusServiceUnavailable)
	}))
	defer host.Close()
	token := filepath.Join(root, "fixture-token")
	if err := os.WriteFile(token, []byte("fixture-host"), 0600); err != nil {
		t.Fatal(err)
	}
	state, err := localstate.Open(filepath.Join(root, "proxy"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	project := session.Project{ID: "configured-project", Label: "Configured workspace", Path: root, Section: "Local"}
	cfg := session.Config{
		Host:     codex.HostConfig{URL: strings.Replace(host.URL, "http:", "ws:", 1), TokenFile: token},
		Projects: []session.Project{project},
	}
	engine, err := session.Open(state, cfg, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if engine != nil {
			engine.Close()
		}
	}()
	const addr = "127.0.0.1:63660"
	admin := &lanAdmin{service: &lanService{engine: engine}, configPath: "configured-test", host: addr, csrf: "fixture"}
	request := func(method string, form url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+addr+"/connections?projects=codex", strings.NewReader(form.Encode()))
		r.RemoteAddr = "127.0.0.1:12345"
		r.Header.Set("Origin", "http://"+addr)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		admin.ServeHTTP(w, r)
		return w
	}
	page := request(http.MethodGet, nil)
	for _, want := range []string{"Configured workspace", "编辑资料", "允许新建会话", "暂时无法读取 Codex Desktop 自动发现的项目"} {
		if page.Code != 200 || !strings.Contains(page.Body.String(), want) {
			t.Fatalf("configured Codex project page or discovery status missing %q", want)
		}
	}
	key := engine.ProjectKey(project)
	permissions := url.Values{"action": {"project-create"}, "id": {project.ID}, "key": {key}, "csrf": {"fixture"}, "allowed": {"0"}}
	if w := request(http.MethodPost, permissions); w.Code != http.StatusSeeOther {
		t.Fatalf("configured project permission POST returned %d: %s", w.Code, w.Body.String())
	}
	info := url.Values{"action": {"project-info"}, "id": {project.ID}, "key": {key}, "csrf": {"fixture"},
		"alias": {"Configured alias"}, "description": {"Private description"}}
	if w := request(http.MethodPost, info); w.Code != http.StatusSeeOther {
		t.Fatalf("configured project edit POST returned %d: %s", w.Code, w.Body.String())
	}
	info.Set("key", "stale")
	if w := request(http.MethodPost, info); w.Code != http.StatusConflict {
		t.Fatalf("stale project key returned %d", w.Code)
	}
	engine.Close()
	engine, err = session.Open(state, cfg, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	admin.service.engine = engine
	page = request(http.MethodGet, nil)
	for _, want := range []string{`aria-checked="false"`, "Configured alias", "Private description"} {
		if !strings.Contains(page.Body.String(), want) {
			t.Fatalf("configured project settings were not restored: missing %q", want)
		}
	}
	grants := map[string]session.Grant{project.ID: {Read: true, Send: true, Create: true}}
	result := engine.Dispatch(context.Background(), "paired", &grants, true,
		[]byte(`{"method":"threads.create","request_id":"aabbccddeeff00112233445566778899","params":{"project_id":"configured-project","text":"blocked"}}`))
	if result.OK || result.Error.Code != "FORBIDDEN" {
		t.Fatal("saved configured project permission did not block App creation")
	}
	t.Log("Configured Codex project stayed editable with discovery unavailable. After restart, its alias and notes were present and new conversations were blocked.")
}

func TestDSHNativeProjectsUseSharedManagement(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "dsh")
	if err := os.MkdirAll(filepath.Join(home, "storages"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := localstate.SaveFile(filepath.Join(home, "storages", "workspace.json"), fields{
		"unit":   fields{"name": "workspace", "version": 2},
		"global": fields{"workspaceIds": []string{"native"}},
		"tables": fields{"workspaces": fields{"native": fields{"title": "DSH native roster project", "path": root}}},
	}); err != nil {
		t.Fatal(err)
	}
	local, err := localstate.Open(filepath.Join(root, "proxy"))
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()
	cfg := session.Config{DSH: dsh.Config{Home: home}}
	engine, err := session.Open(local, cfg, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	const host = "127.0.0.1:63660"
	admin := &lanAdmin{service: &lanService{engine: engine}, configPath: "native-test", host: host, csrf: "fixture"}
	request := func(method string, form url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+"/connections?projects=dsh", strings.NewReader(form.Encode()))
		r.RemoteAddr = "127.0.0.1:12345"
		r.Header.Set("Origin", "http://"+host)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		admin.ServeHTTP(w, r)
		return w
	}
	page := request(http.MethodGet, nil).Body.String()
	id := dsh.WorkspaceProjectID(home, root)
	for _, text := range []string{id, "DSH native roster project", "编辑资料", `value="harness-create"`, "允许新建会话"} {
		if !strings.Contains(page, text) {
			t.Fatalf("native DSH project missing %s", text)
		}
	}
	if strings.Contains(page, "添加项目") || strings.Contains(page, `name="alias"`) {
		t.Fatal("unexpected manual controls on the DSH project page")
	}
	key := regexp.MustCompile(`name="key" value="([a-f0-9]+)"`).FindStringSubmatch(page)[1]
	prefs := url.Values{"csrf": {"fixture"}, "id": {id}, "key": {key}, "action": {"harness-create"}, "allowed": {"0"}}
	if w := request(http.MethodPost, prefs); w.Code != 303 {
		t.Fatalf("DSH permissions returned %d", w.Code)
	}
	edit := url.Values{"csrf": {"fixture"}, "id": {id}, "key": {key}, "action": {"project-info"}, "description": {"Notes after restart"}}
	if w := request(http.MethodPost, edit); w.Code != 303 {
		t.Fatalf("DSH metadata returned %d", w.Code)
	}
	engine.Close()
	engine, err = session.Open(local, cfg, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	admin.service.engine = engine
	page = request(http.MethodGet, nil).Body.String()
	if !strings.Contains(page, `aria-checked="false"`) || !strings.Contains(page, "Notes after restart") {
		t.Fatal("saved DSH project preferences were not restored")
	}
	grants := map[string]session.Grant{id: {Read: true, Send: true, Create: true}}
	result := engine.Dispatch(context.Background(), "paired", &grants, true, []byte(`{"method":"threads.create","params":{"project_id":"`+id+`","text":"blocked"}}`))
	if result.OK || result.Error.Code != "FORBIDDEN" {
		t.Fatal("DSH creation permission was not enforced by the LAN backend")
	}
	engine.SetDSHEnabled(false)
	if len(engine.Projects()) != 0 {
		t.Fatal("disabling ACP did not withdraw the DSH projects immediately")
	}
	engine.SetDSHEnabled(true)
	if len(engine.Projects()) != 1 {
		t.Fatal("enabling ACP did not restore DSH Desktop discovery")
	}

}
