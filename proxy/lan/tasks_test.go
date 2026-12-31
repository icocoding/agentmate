package lan

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/icocoding/agentmate/proxy/dsh"
	"github.com/icocoding/agentmate/proxy/localstate"
	"github.com/icocoding/agentmate/proxy/session"
)

func TestTaskPanelIsLocalAndReadOnly(t *testing.T) {
	state, err := localstate.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	engine, err := session.Open(state, session.Config{DSH: dsh.Config{Disabled: true}}, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	service, err := newLANService(state, engine, []byte("fixture-cert"), "Fixture", nil)
	if err != nil {
		t.Fatal(err)
	}
	const host = "127.0.0.1:63670"
	admin := &lanAdmin{service: service, host: host, csrf: "fixture-csrf", configPath: "configured"}
	defer admin.taskPanel.close()
	request := func(method, path, remote string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+path, nil)
		r.RemoteAddr = remote
		w := httptest.NewRecorder()
		admin.ServeHTTP(w, r)
		return w
	}
	page := request(http.MethodGet, "/tasks", "127.0.0.1:1234")
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "任务观察") || !strings.Contains(page.Body.String(), "正在读取本机会话") {
		t.Fatalf("task page: %d %s", page.Code, page.Body.String())
	}
	status := request(http.MethodGet, "/tasks/status", "127.0.0.1:1234")
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"tasks"`) {
		t.Fatalf("task status: %d %s", status.Code, status.Body.String())
	}
	if denied := request(http.MethodGet, "/tasks", "192.168.1.20:1234"); denied.Code != http.StatusNotFound {
		t.Fatalf("non-loopback task page = %d", denied.Code)
	}
	if posted := request(http.MethodPost, "/tasks", "127.0.0.1:1234"); posted.Code != http.StatusMethodNotAllowed {
		t.Fatalf("task page POST = %d", posted.Code)
	}
}

func TestTaskRefreshReleasesServiceLockDuringDiscovery(t *testing.T) {
	state, err := localstate.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	engine, err := session.Open(state, session.Config{DSH: dsh.Config{Disabled: true}}, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	started := make(chan struct{})
	release := make(chan struct{})
	service := &lanService{engine: engine, catalog: func(ctx context.Context) (session.CatalogSettings, error) {
		close(started)
		select {
		case <-release:
			return session.CatalogSettings{}, nil
		case <-ctx.Done():
			return session.CatalogSettings{}, ctx.Err()
		}
	}}
	var panel taskPanel
	defer panel.close()
	view, refreshing := panel.snapshot(service, "", "")
	if !refreshing || view.GeneratedAt != "" {
		t.Fatal("cold request must return while discovery runs")
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("discovery did not start")
	}
	if !service.mu.TryLock() {
		t.Fatal("discovery held the service lock")
	}
	service.mu.Unlock()
	if _, refreshing = panel.snapshot(service, "", ""); !refreshing {
		t.Fatal("second request must share the running refresh")
	}
	panel.mu.Lock()
	done := panel.done
	panel.mu.Unlock()
	close(release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("refresh did not finish")
	}
	view, refreshing = panel.snapshot(service, "", "")
	if refreshing || view.GeneratedAt == "" || view.Incomplete {
		t.Fatal("expected the completed snapshot")
	}
}
