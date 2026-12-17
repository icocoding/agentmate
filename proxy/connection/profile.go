// Package connection contains the local connection profile shared by both Proxy editions.
package connection

import (
	"errors"
	"net"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

const Codex = "codex-server"
const Harness = "deepseek-harness"

func Title(kind string) string {
	switch kind {
	case Codex:
		return "Codex CLI · App Server"
	case Harness:
		return "DeepSeek Harness CLI"
	default:
		return ""
	}
}

// Kinds returns the connection types in the order used by the local console.
func Kinds() []string { return []string{Codex, Harness} }

var ValidID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,120}$`).MatchString
var harnessToken = regexp.MustCompile(`^[a-zA-Z0-9_-]{16,200}$`)

type Profile struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Label    string `json:"label"`
	Endpoint string `json:"endpoint"`
	Token    string `json:"token,omitempty"` // Only in owner-readable state, never rendered or sent to the App.
}

func (p Profile) ValidEndpoint() bool {
	u, err := url.Parse(p.Endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	switch p.Kind {
	case Codex:
		return u.Scheme == "wss" || u.Scheme == "ws"
	case Harness:
		return u.RawQuery == "" && !u.ForceQuery && (u.Scheme == "https" || u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback())
	default:
		return false
	}
}

func ValidLabel(label string) bool {
	return strings.TrimSpace(label) != "" && len(label) <= 160 && !strings.ContainsFunc(label, unicode.IsControl)
}

func (p Profile) ValidateAddress() error {
	if p.Kind == Harness && !p.ValidEndpoint() {
		return errors.New("请输入 DSH CLI 服务的 HTTPS 地址。本机回环地址可使用 HTTP。")
	}
	if !ValidLabel(p.Label) ||
		len(p.Endpoint) > 2048 || !p.ValidEndpoint() {
		return errors.New("请输入显示名称和有效的服务地址。")
	}
	return nil
}

func ValidateToken(token, kind string, clear, hasPrevious bool) error {
	if len(token) > 4096 || strings.ContainsFunc(token, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) || (token != "" && clear) {
		return errors.New("访问令牌格式无效。")
	}
	if kind == Harness && (token == "" && !hasPrevious || token != "" && !harnessToken.MatchString(token)) {
		return errors.New("请填写 DSH CLI 服务的访问令牌。")
	}
	return nil
}
