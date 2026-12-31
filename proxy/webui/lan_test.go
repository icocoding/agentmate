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
	for _, text := range []string{"连接手机", "已授权设备", "撤销设备", `src="/qr.png"`, LogoPath, "&lt;host&gt;", "pair-remaining", `src="/assets/pair.js"`} {
		if !strings.Contains(body, text) {
			t.Errorf("missing shared element %q", text)
		}
	}
	if strings.Contains(body, "确认配对") {
		t.Error("confirm pairing appeared before a phone was waiting")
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
	for _, text := range []string{"Proxy 运行中", "Fixture computer", "已授权设备", `value="invite"`, `href="/connections"`, `href="/tasks"`} {
		if !strings.Contains(body, text) {
			t.Errorf("console home is missing %q", text)
		}
	}
	if strings.Contains(body, `href="/direct"`) {
		t.Error("console home offers an extra link to pairing")
	}
}

func TestPairingPageShowsExpiryAndPendingConfirm(t *testing.T) {
	expired := httptest.NewRecorder()
	WriteDirect(expired, http.StatusOK, DirectPage{Expired: true})
	if !strings.Contains(expired.Body.String(), "配对已过期") {
		t.Fatal("expired pairing page is missing the expiry notice")
	}
	pending := httptest.NewRecorder()
	WriteDirect(pending, http.StatusOK, DirectPage{
		QR: true, Pending: "Pixel", Invitation: "agma-lan://v1", ExpiresUnix: 1,
	})
	body := pending.Body.String()
	for _, text := range []string{"确认配对", "Pixel", "复制链接", "agma-lan://v1"} {
		if !strings.Contains(body, text) {
			t.Errorf("pending pairing page is missing %q", text)
		}
	}
}
