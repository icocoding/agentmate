package lan

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"sync"
	"time"

	"github.com/icocoding/agentmate/proxy/session"
	"github.com/icocoding/agentmate/proxy/webui"
)

type lanAdmin struct {
	service              *lanService
	host, endpoint, csrf string
	console              ConsoleOptions
	cert                 []byte
	configPath, revision string
	configMu             sync.Mutex
	desktop              desktopCache
	taskPanel            taskPanel
	chatSettingsMu       sync.Mutex
	chatSettingsCache    map[string]chatSettingsEntry
	active               session.Config
}

type chatSettingsEntry struct {
	value     webui.ChatSettings
	expiresAt time.Time
}

func serveLANAdmin(service *lanService, address, endpoint string, cert []byte, configPath, revision string, active session.Config, console ConsoleOptions) (func(), error) {
	bind, err := netip.ParseAddrPort(address)
	if err != nil || bind.Addr().String() != "127.0.0.1" || bind.Port() == 0 {
		return nil, errors.New("LAN management must bind an explicit 127.0.0.1 port")
	}
	csrf, err := lanToken()
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp4", bind.String())
	if err != nil {
		return nil, err
	}
	handler := &lanAdmin{
		service: service, host: bind.String(), endpoint: endpoint, csrf: csrf, cert: cert,
		configPath: configPath, revision: revision, active: active,
		console:           console,
		chatSettingsCache: map[string]chatSettingsEntry{},
	}
	server := &http.Server{
		Handler: handler, ReadHeaderTimeout: 4 * time.Second,
		ReadTimeout: 5 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 20 * time.Second,
	}
	go server.Serve(listener)
	return func() {
		_ = server.Close()
		handler.taskPanel.close()
	}, nil
}

func (a *lanAdmin) consoleBrand() string {
	if a.console.Brand != "" {
		return a.console.Brand
	}
	return "Agma 社区版"
}

func (a *lanAdmin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || host != "127.0.0.1" || r.Host != a.host {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self' 'unsafe-inline'; img-src 'self'; script-src 'self'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	switch {
	case r.URL.Path == webui.ConnectionsPath && a.console.SettingsURL != "":
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		http.Redirect(w, r, a.console.SettingsURL, http.StatusSeeOther)
	case r.URL.Path == webui.ConnectionsPath && a.configPath != "":
		a.connections(w, r)
	case r.Method == http.MethodGet && r.URL.Path == webui.DirectStatusPath:
		edition := a.console.Edition
		if edition == "" {
			edition = webui.CommunityEdition
		}
		w.Header().Set(webui.DirectProtocolHeader, "2")
		w.Header().Set(webui.DirectEditionHeader, edition)
		if a.console.SettingsActive != nil && a.console.SettingsActive(r.Context()) {
			w.Header().Set(webui.DirectSettingsDeviceHeader, a.console.SettingsDevice)
			w.Header().Set(webui.DirectSettingsOriginHeader, a.console.SettingsOrigin)
		} else if a.console.SettingsURL == "" && a.configPath != "" {
			w.Header().Set(webui.DirectSettingsModeHeader, "standalone")
		}
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodGet && r.URL.Path == webui.ProjectScriptPath:
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		_, _ = w.Write([]byte(webui.ProjectScript))
	case r.Method == http.MethodGet && r.URL.Path == webui.DesktopScriptPath:
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		_, _ = w.Write([]byte(webui.DesktopScript))
	case r.Method == http.MethodGet && r.URL.Path == webui.TaskScriptPath:
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		_, _ = w.Write([]byte(webui.TaskScript))
	case r.URL.Path == webui.TasksPath:
		a.tasks(w, r, false)
	case r.URL.Path == webui.TaskStatusPath:
		a.tasks(w, r, true)
	case r.Method == http.MethodGet && r.URL.Path == webui.PairScriptPath:
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		_, _ = w.Write([]byte(webui.PairScript))
	case r.Method == http.MethodGet && r.URL.Path == webui.PairStatusPath:
		a.pairStatus(w)
	case (r.Method == http.MethodGet || r.Method == http.MethodHead) && (r.URL.Path == webui.LogoPath || r.URL.Path == "/favicon.ico"):
		webui.WriteLogo(w)
	case r.Method == http.MethodGet && r.URL.Path == "/qr.png":
		a.service.mu.Lock()
		defer a.service.mu.Unlock()
		if time.Now().Before(a.service.claim.expires) && len(a.service.claim.qr) != 0 {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(a.service.claim.qr)
			return
		}
		http.NotFound(w, r)
	case r.Method == http.MethodGet && r.URL.Path == webui.ChatPath:
		a.chat(w, r)
	case r.Method == http.MethodGet && r.URL.Path == webui.ChatStatusPath:
		a.chatStatus(w, r)
	case r.Method == http.MethodGet && r.URL.Path == webui.ChatMessagesPath:
		a.chatMessages(w, r)
	case r.Method == http.MethodPost && r.URL.Path == webui.ChatStreamPath:
		a.chatStream(w, r)
	case r.Method == http.MethodPost && r.URL.Path == webui.ChatSendPath:
		a.chatSend(w, r)
	case r.Method == http.MethodGet && r.URL.Path == webui.ChatScriptPath:
		a.chatAssets(w, r, false)
	case r.Method == http.MethodGet && r.URL.Path == webui.ChatMarkedScriptPath:
		a.chatAssets(w, r, true)
	case r.Method == http.MethodGet && r.URL.Path == webui.DirectPath:
		a.page(w, http.StatusOK, "")
	case r.Method == http.MethodGet && r.URL.Path == webui.LegacyDirectPath:
		http.Redirect(w, r, webui.DirectPath, http.StatusSeeOther)
	case r.Method == http.MethodPost && (r.URL.Path == webui.DirectPath || r.URL.Path == webui.LegacyDirectPath):
		if r.Header.Get("Origin") != "http://"+a.host {
			a.page(w, http.StatusForbidden, "需要从本机配对页面提交。")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 32768)
		if err := r.ParseForm(); err != nil ||
			subtle.ConstantTimeCompare([]byte(r.PostForm.Get("csrf")), []byte(a.csrf)) != 1 {
			a.page(w, http.StatusForbidden, "请刷新本机配对页面。")
			return
		}
		switch r.PostForm.Get("action") {
		case "invite":
			err = a.service.generateInvitation(a.service.endpoint(a.endpoint), a.cert, nil)
		case "approve":
			err = a.service.approve(r.PostForm.Get("code"), lanDevice{UseProxyProjects: true})
		case "revoke":
			err = a.service.revoke(r.PostForm.Get("device"))
		case "host-profile":
			if !projectFormFields(r.PostForm, "csrf", "action", "host_name", "host_remark") {
				a.page(w, http.StatusBadRequest, invalidHostProfile.Error())
				return
			}
			if err := a.service.saveHostProfile(r.PostForm.Get("host_name"), r.PostForm.Get("host_remark")); err != nil {
				a.page(w, http.StatusBadRequest, "未能保存主机名称和备注。")
				return
			}
		default:
			http.NotFound(w, r)
			return
		}
		if err != nil {
			message := "操作未完成。请核对配对码、二维码是否有效或设备是否仍已授权。"
			switch r.PostForm.Get("action") {
			case "approve":
				message = "未能确认配对。请核对六位配对码是否与手机一致，以及二维码是否仍在 90 秒有效期内。"
			case "invite":
				message = "未能生成二维码。请重试。"
			case "revoke":
				message = "未能撤销这台设备。请刷新页面后重试。"
			}
			a.page(w, http.StatusBadRequest, message)
			return
		}
		http.Redirect(w, r, webui.DirectPath, http.StatusSeeOther)
	default:
		http.NotFound(w, r)
	}
}

func (a *lanAdmin) page(w http.ResponseWriter, status int, message string) {
	page := webui.DirectPage{
		Brand: a.consoleBrand(), CSRF: a.csrf, Endpoint: a.service.endpoint(a.endpoint),
		Error: message, ShowConnections: a.configPath != "",
	}
	a.service.mu.Lock()
	page.Label, page.HostName, page.HostRemark = a.service.hostName(), a.service.profile.Name, a.service.profile.Remark
	claim := a.service.claim
	if !claim.expires.IsZero() && len(claim.qr) != 0 {
		if time.Now().Before(claim.expires) {
			page.QR = true
			page.Pending = claim.label
			page.Invitation = claim.invitation
			page.ExpiresUnix = claim.expires.Unix()
		} else {
			page.Expired = true
		}
	}
	for id, device := range a.service.devices {
		label := device.Label
		if label == "" {
			label = "已配对设备"
		}
		page.Devices = append(page.Devices, webui.Device{ID: id, Label: label})
	}
	a.service.mu.Unlock()
	sort.Slice(page.Devices, func(i, j int) bool { return page.Devices[i].ID < page.Devices[j].ID })
	webui.WriteDirect(w, status, page)
}

func (a *lanAdmin) pairStatus(w http.ResponseWriter) {
	a.service.mu.Lock()
	claim := a.service.claim
	a.service.mu.Unlock()
	expired := !claim.expires.IsZero() && len(claim.qr) != 0 && !time.Now().Before(claim.expires)
	pending := ""
	if time.Now().Before(claim.expires) {
		pending = claim.label
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write([]byte(`{"pending":` + jsonString(pending) + `,"expired":` + boolJSON(expired) + `}`))
}

func jsonString(value string) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func boolJSON(value bool) string {
	if value {
		return "true"
	}
	return "false"
}
