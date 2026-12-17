package fileexport

import (
	"context"
	"crypto/subtle"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/icocoding/agentmate/proxy/connection"
	"github.com/icocoding/agentmate/proxy/localstate"
)

type Grant struct {
	Connection string `json:"connection_id"`
	CodexURL   string `json:"codex_url"`
	Project    string `json:"project"`
	Directory  string `json:"directory"`
	Origin     string `json:"origin"`
	TokenFile  string `json:"token_file"`
	LANHTTP    bool   `json:"lan_http_test,omitempty"`
}

var exportClient = &http.Client{
	Transport: &http.Transport{ForceAttemptHTTP2: true},
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func (f Grant) Validate() error {
	origin, err := gatewayURL(f.Origin, f.LANHTTP)
	codex, codexErr := url.Parse(f.CodexURL)
	if err != nil || origin.Host == "" || codexErr != nil || codex.Host == "" ||
		(codex.Scheme != "ws" && codex.Scheme != "wss") || codex.User != nil || codex.Fragment != "" ||
		!connection.ValidID(f.Connection) || !filepath.IsAbs(f.TokenFile) ||
		!IsAbsolute(CleanRemotePath(f.Project)) || !IsAbsolute(CleanRemotePath(f.Directory)) {
		return errors.New("invalid remote file export")
	}
	return nil
}

// Codex paths belong to the remote OS, which may differ from the Proxy OS.
func CleanRemotePath(value string) string {
	value = strings.ReplaceAll(value, "\\", "/")
	if value == "" || strings.ContainsFunc(value, unicode.IsControl) || strings.HasPrefix(value, "//") {
		return ""
	}
	for _, part := range strings.Split(value, "/") {
		if part == ".." {
			return ""
		}
	}
	return path.Clean(value)
}

func IsAbsolute(value string) bool {
	return strings.HasPrefix(value, "/") ||
		(len(value) >= 3 && ((value[0] >= 'A' && value[0] <= 'Z') ||
			(value[0] >= 'a' && value[0] <= 'z')) && value[1:3] == ":/")
}

func safeExportPath(value string) bool {
	return value != "" && value != "." && CleanRemotePath(value) == value &&
		!strings.ContainsAny(value, "\\:") && filepath.IsLocal(filepath.FromSlash(value))
}

// ResolveReference interprets a message path on the remote host.
func ResolveReference(cwd, reference string) string {
	relative := CleanRemotePath(reference)
	cwd = CleanRemotePath(cwd)
	if relative == "" || !IsAbsolute(cwd) {
		return ""
	}
	if IsAbsolute(relative) {
		return relative
	}
	return path.Join(cwd, relative)
}

// Read opens a message reference from the configured export for the exact
// connection, Codex endpoint and native working directory.
func Read(ctx context.Context, grants []Grant, connectionID, codexURL, cwdRaw, reference string, limit int) []byte {
	resolved := ResolveReference(cwdRaw, reference)
	if resolved == "" {
		return nil
	}
	for _, export := range grants {
		if export.Connection != connectionID || export.CodexURL != codexURL ||
			export.Project != cwdRaw {
			continue
		}
		prefix := strings.TrimSuffix(CleanRemotePath(export.Directory), "/") + "/"
		if suffix, ok := strings.CutPrefix(resolved, prefix); ok && safeExportPath(suffix) {
			return downloadExport(ctx, export, suffix, limit)
		}
	}
	return nil
}

var tokenPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{32,200}$`)

func exportToken(file string) (string, error) {
	data, err := localstate.Read(file, 256)
	token := strings.TrimSpace(string(data))
	if err != nil || !tokenPattern.MatchString(token) {
		return "", errors.New("invalid file export token")
	}
	return token, nil
}

func downloadExport(ctx context.Context, export Grant, relative string, limit int) []byte {
	origin, err := gatewayURL(export.Origin, export.LANHTTP)
	if err != nil {
		return nil
	}
	token, err := exportToken(export.TokenFile)
	if err != nil {
		return nil
	}
	origin.Path = "/agma/v1/exported-file"
	origin.RawQuery = url.Values{"path": {relative}}.Encode()
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin.String(), nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Authorization", "Bearer "+token)
	response, err := exportClient.Do(req)
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.ContentLength > int64(limit) {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, int64(limit)+1))
	if err != nil || len(data) > limit {
		return nil
	}
	return data
}

const MaxExportBytes = 16 << 20
const MaxMessageFileBytes = 8 << 20

// ReadScoped must open a relative path without following symlinks or hardlinks.
type ReadScoped func(root, relative string, limit int) []byte

func Handler(root, token string, read ReadScoped) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /agma/v1/exported-file", func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		relative := r.URL.Query().Get("path")
		if !safeExportPath(relative) {
			http.NotFound(w, r)
			return
		}
		data := read(root, relative, MaxExportBytes)
		if len(data) == 0 {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	})
	return mux
}

func Serve(ctx context.Context, args []string, read ReadScoped, output io.Writer) error {
	flags := flag.NewFlagSet("serve-files", flag.ContinueOnError)
	flags.SetOutput(output)
	listen := flags.String("listen", "127.0.0.1:18454", "file export listen IP and port")
	directory := flags.String("directory", "", "absolute directory explicitly shared for attachments")
	tokenFile := flags.String("token-file", "", "private shared token file")
	cert := flags.String("tls-cert", "", "TLS certificate")
	key := flags.String("tls-key", "", "TLS private key")
	lanHTTP := flags.Bool("lan-http-test", false, "allow plaintext on a private IPv4 test address")
	if err := flags.Parse(args); err != nil {
		return err
	}
	ip, _, err := net.SplitHostPort(*listen)
	tls := *cert != "" && *key != ""
	if flags.NArg() != 0 || err != nil || net.ParseIP(ip) == nil ||
		(*cert == "") != (*key == "") || (!tls && !allowsHTTP(ip, *lanHTTP)) {
		return errors.New("file export requires an explicit listen IP and TLS outside loopback or private HTTP testing")
	}
	root, err := canonicalWorkspace(*directory)
	if err != nil {
		return err
	}
	if filepath.Dir(root) == root {
		return errors.New("the file export must use a dedicated directory")
	}
	token, err := exportToken(*tokenFile)
	if err != nil {
		return err
	}
	for _, secret := range []string{*tokenFile, *key} {
		if secret == "" {
			continue
		}
		absolute, err := filepath.Abs(secret)
		if err != nil {
			return err
		}
		resolved, err := filepath.EvalSymlinks(absolute)
		if err != nil {
			return err
		}
		if rel, err := filepath.Rel(root, resolved); err != nil || filepath.IsLocal(rel) {
			return errors.New("credentials must be outside the file export")
		}
	}
	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	defer listener.Close()
	scheme := "http"
	if tls {
		scheme = "https"
	}
	_, _ = fmt.Fprintf(output, "Agma File Export %s://%s\n", scheme, listener.Addr())
	server := &http.Server{Handler: Handler(root, token, read),
		ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, MaxHeaderBytes: 8 * 1024}
	stop := context.AfterFunc(ctx, func() { _ = server.Close() })
	defer stop()
	if tls {
		err = server.ServeTLS(listener, *cert, *key)
	} else {
		err = server.Serve(listener)
	}
	if errors.Is(err, http.ErrServerClosed) {
		return ctx.Err()
	}
	return err
}

func canonicalWorkspace(dir string) (string, error) {
	if !filepath.IsAbs(dir) {
		return "", errors.New("file export directory must be absolute")
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return "", errors.New("file export directory is unavailable")
	}
	return root, nil
}

func allowsHTTP(host string, lanHTTP bool) bool {
	ip, _ := netip.ParseAddr(host)
	return ip.IsLoopback() || lanHTTP && ip.Is4() && ip.IsPrivate()
}

func gatewayURL(address string, lanHTTP bool) (*url.URL, error) {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		(u.Path != "" && u.Path != "/") ||
		(u.Scheme != "https" && !(u.Scheme == "http" && allowsHTTP(u.Hostname(), lanHTTP))) {
		return nil, errors.New("file export requires HTTPS, loopback HTTP, or explicitly authorized LAN test HTTP")
	}
	u.Path = ""
	return u, nil
}
