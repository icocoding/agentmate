package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDirectPageOnlyManagesPairingAndDevices(t *testing.T) {
	page := DirectPage{
		Brand: "Agma", Label: "<host>", Endpoint: "https://127.0.0.1:63661",
		QR: true, Devices: []Device{{ID: "fixture", Label: "Test phone"}},
	}
	w := httptest.NewRecorder()
	WriteDirect(w, http.StatusOK, page)
	if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("unexpected response: %d %s", w.Code, w.Header())
	}
	if got := w.Result().Header.Get("Referrer-Policy"); got != "same-origin" {
		t.Errorf("Referrer-Policy = %q, want same-origin for local form submissions", got)
	}
	body := w.Body.String()
	for _, text := range []string{"App 直连", "已授权设备", "撤销设备", "确认配对", `src="/qr.png"`, LogoPath, "&lt;host&gt;"} {
		if !strings.Contains(body, text) {
			t.Errorf("missing shared element %q", text)
		}
	}
	for _, text := range []string{"项目权限", `value="grant"`, `role="switch"`} {
		if strings.Contains(body, text) {
			t.Errorf("unexpected device-specific project control %q", text)
		}
	}
}

func TestConsoleHomeShowsPairingAndDevices(t *testing.T) {
	w := httptest.NewRecorder()
	WriteDirect(w, http.StatusOK, DirectPage{Label: "Fixture computer", ShowConnections: true})
	body := w.Body.String()
	for _, text := range []string{"Proxy 运行中", "Fixture computer", "已授权设备", `value="invite"`, `href="/connections">连接配置</a>`} {
		if !strings.Contains(body, text) {
			t.Errorf("console home is missing %q", text)
		}
	}
	if strings.Contains(body, `href="/direct"`) {
		t.Error("console home offers an extra link to pairing")
	}
}
