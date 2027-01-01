// Package webui renders the local console shared by the public and Pro proxies.
package webui

import (
	_ "embed"
	"html/template"
	"io"
	"net/http"

	"github.com/icocoding/agentmate/brand"
)

//go:embed console.css
var ConsoleCSS string

//go:embed lan.css
var lanCSS string

//go:embed lan.html
var lanHTML string

//go:embed pair.js
var PairScript string

//go:embed desktop.js
var DesktopScript string

const DesktopScriptPath = "/assets/desktop.js"

//go:embed connections.html
var connectionsHTML string

//go:embed connection_settings.html
var settingsHTML string

const LogoPath = "/assets/agma-open-source.svg"
const PairScriptPath = "/assets/pair.js"
const PairStatusPath = "/pair-status"
const DirectPath = "/"
const ConnectionsPath = "/connections"
const LegacyDirectPath = "/direct"
const DirectStatusPath = "/direct/status"
const DirectProtocolHeader = "X-Agma-Direct-Protocol"
const DirectEditionHeader = "X-Agma-Direct-Edition"
const DirectSettingsDeviceHeader = "X-Agma-Direct-Settings-Device"
const DirectSettingsOriginHeader = "X-Agma-Direct-Settings-Origin"
const DirectSettingsModeHeader = "X-Agma-Direct-Settings-Mode"
const CommunityEdition = "community"
const ProEdition = "pro"

type ProxyOverview struct {
	Running            bool
	Detail, ConfigHref string
}

type DirectConnection struct {
	Href string
}

var connections = template.Must(template.New("connections").Parse(connectionsHTML))

func WriteConnectionOverview(w io.Writer, proxy ProxyOverview) {
	_ = connections.ExecuteTemplate(w, "proxy-overview", proxy)
}

func WriteDirectConnection(w io.Writer, direct DirectConnection) {
	_ = connections.ExecuteTemplate(w, "direct-connection", direct)
}

type Device struct {
	ID, Label string
}

type DirectPage struct {
	Brand, CSRF, Label, Endpoint, Error      string
	HostName, HostRemark                     string
	Pending, Invitation                      string
	QR, Expired, OnSettings, OnTasks, OnChat bool
	ExpiresUnix                              int64
	Devices                                  []Device
	ShowConnections                          bool
}

var direct = template.Must(template.New("direct").Funcs(template.FuncMap{
	"styles": func() template.CSS { return template.CSS(ConsoleCSS + lanCSS) },
	"logo":   func() string { return LogoPath },
}).Parse(lanHTML))

type Workspace struct {
	ID, Label, Path, Section string
}

type ConnectionSettings struct {
	Brand, CSRF, Revision, Error                                       string
	ProjectPage                                                        *ProjectPage
	LANEditor                                                          *ConnectionEditor
	RemoveLANConnection                                                bool
	Status                                                             ConnectionStatus
	Desktop                                                            DesktopServices
	Network                                                            LANConnections
	Pending, Unavailable, ShowConnections, OnSettings, OnTasks, OnChat bool
	ACPEnabled                                                         bool
}

var settings = template.Must(template.Must(template.Must(direct.Clone()).Funcs(template.FuncMap{
	"styles": func() template.CSS { return template.CSS(ConsoleCSS + ConnectionCSS + ProjectCSS + lanCSS) },
}).Parse(connectionComponents + projectTemplates)).New("connection-settings").Parse(settingsHTML))

func WriteDirect(w http.ResponseWriter, status int, page DirectPage) {
	writeConsole(w, status)
	_ = direct.Execute(w, page)
}

func WriteConnectionSettings(w http.ResponseWriter, status int, page ConnectionSettings) {
	page.OnSettings = true
	page.ShowConnections = true
	writeConsole(w, status)
	_ = settings.Execute(w, page)
}

func writeConsole(w http.ResponseWriter, status int) {
	// Keep Origin available on local form submissions for the admin's CSRF check.
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
}

func WriteLogo(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(brand.CommunityLogo)
}
