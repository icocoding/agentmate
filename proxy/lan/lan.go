package lan

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/icocoding/agentmate/proxy/localstate"
	"github.com/icocoding/agentmate/proxy/session"
	"github.com/skip2/go-qrcode"
)

const lanAPI = "/agma/lan/v1"
const lanV2 = "/agma/lan/v2/request"

type lanIdentity struct {
	Address string `json:"address"`
	Cert    []byte `json:"cert"`
	Key     []byte `json:"key"`
}

func loadLANIdentity(state *localstate.Dir, address netip.Addr) (lanIdentity, tls.Certificate, error) {
	var identity lanIdentity
	keyPath := filepath.Join(state.Path, "lan-identity.json")
	data, err := localstate.Read(keyPath, 16384)
	switch {
	case err == nil:
		if !decodeJSON(data, &identity) {
			return identity, tls.Certificate{}, errors.New("LAN identity is invalid")
		}
	case errors.Is(err, os.ErrNotExist):
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return identity, tls.Certificate{}, err
		}
		serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
		if err != nil {
			return identity, tls.Certificate{}, err
		}
		now := time.Now()
		template := x509.Certificate{
			SerialNumber: serial, NotBefore: now.Add(-time.Minute), NotAfter: now.AddDate(2, 0, 0),
			Subject:               pkix.Name{CommonName: "Agma LAN Proxy pairing root"},
			BasicConstraintsValid: true, IsCA: true, MaxPathLenZero: true,
			KeyUsage: x509.KeyUsageCertSign,
		}
		identity.Cert, err = x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
		if err != nil {
			return identity, tls.Certificate{}, err
		}
		identity.Key, err = x509.MarshalECPrivateKey(key)
		if err != nil {
			return identity, tls.Certificate{}, err
		}
		identity.Address = address.String()
		if err := state.Save("lan-identity.json", identity); err != nil {
			return identity, tls.Certificate{}, err
		}
	default:
		return identity, tls.Certificate{}, err
	}
	key, err := x509.ParseECPrivateKey(identity.Key)
	if err != nil {
		return identity, tls.Certificate{}, err
	}
	root, err := x509.ParseCertificate(identity.Cert)
	if err != nil {
		return identity, tls.Certificate{}, err
	}
	if !root.IsCA || !key.PublicKey.Equal(root.PublicKey) {
		return identity, tls.Certificate{}, errors.New("LAN certificate and key do not match")
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return identity, tls.Certificate{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return identity, tls.Certificate{}, err
	}
	now := time.Now()
	template := x509.Certificate{
		SerialNumber: serial, NotBefore: now.Add(-time.Minute), NotAfter: minTime(now.AddDate(0, 0, 90), root.NotAfter),
		Subject:               pkix.Name{CommonName: "Agma LAN Proxy"},
		IPAddresses:           []net.IP{net.IP(address.AsSlice())},
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leaf, err := x509.CreateCertificate(rand.Reader, &template, root, &leafKey.PublicKey, key)
	if err != nil {
		return identity, tls.Certificate{}, err
	}
	// The root identifies this Proxy. Only the server certificate binds its address.
	if identity.Address != address.String() {
		identity.Address = address.String()
		if err := state.Save("lan-identity.json", identity); err != nil {
			return identity, tls.Certificate{}, err
		}
	}
	return identity, tls.Certificate{Certificate: [][]byte{leaf, identity.Cert}, PrivateKey: leafKey}, nil
}

func minTime(first, second time.Time) time.Time {
	if first.Before(second) {
		return first
	}
	return second
}

type lanClaim struct {
	ticket, verification, device, digest, label, invitation string
	expires                                                 time.Time
	qr                                                      []byte
}

type lanDevice struct {
	Grants           *map[string]session.Grant `json:"grants,omitempty"`
	UseProxyProjects bool                      `json:"use_proxy_projects,omitempty"`
	Digest           string                    `json:"digest"`
	Label            string                    `json:"label"`
}

type lanService struct {
	bridge         RelayBridge
	routeAccess    func(string) bool
	routeEndpoint  func(string, string, []byte)
	routeRoot      []byte
	currentOrigin  string
	mu             sync.Mutex
	state          *localstate.Dir
	engine         *session.Engine
	devices        map[string]lanDevice
	claim          lanClaim
	proxyID, label string
	profile        hostProfile
	admin          io.Writer
	catalog        func(context.Context) (session.CatalogSettings, error)
}

func newLANService(state *localstate.Dir, engine *session.Engine, certificate []byte, label string, admin io.Writer) (*lanService, error) {
	service := &lanService{
		state: state, engine: engine, proxyID: lanDigest(certificate), label: label,
		admin: admin, devices: map[string]lanDevice{},
	}
	var err error
	service.profile, err = loadHostProfile(state)
	if err != nil {
		return nil, fmt.Errorf("load host profile: %w", err)
	}
	data, err := localstate.Read(filepath.Join(state.Path, "lan-devices.json"), 65536)
	if errors.Is(err, os.ErrNotExist) {
		return service, nil
	}
	if err != nil {
		return nil, err
	}
	if !decodeJSON(data, &service.devices) || service.devices == nil {
		return nil, errors.New("invalid LAN device list")
	}
	return service, nil
}

func lanDigest(bytes []byte) string {
	sum := sha256.Sum256(bytes)
	return hex.EncodeToString(sum[:])
}

func lanToken() (string, error) {
	bytes, err := randomBytes(32)
	return wireEncoding.EncodeToString(bytes), err
}

func (s *lanService) generateInvitation(origin string, cert []byte, save func([]byte) error) error {
	ticket, err := lanToken()
	if err != nil {
		return err
	}
	query := url.Values{"origin": {origin}, "cert": {wireEncoding.EncodeToString(cert)}, "ticket": {ticket}}
	invite := url.URL{Scheme: "agma-lan", Host: "v1", RawQuery: query.Encode()}
	png, err := qrcode.Encode(invite.String(), qrcode.Medium, 640)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if save != nil {
		if err := save(png); err != nil {
			return err
		}
	}
	s.claim = lanClaim{ticket: ticket, expires: time.Now().Add(90 * time.Second), qr: png, invitation: invite.String()}
	return nil
}

func (s *lanService) invitation(origin string, cert []byte, path string) error {
	if err := s.generateInvitation(origin, cert, func(png []byte) error {
		return writeLANInvitation(path, png)
	}); err != nil {
		return err
	}
	fmt.Fprintln(s.admin, "LAN pairing QR:", path, "(90 seconds)")
	return nil
}

func writeLANInvitation(path string, png []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = file.Write(png); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return err
	}
	if err = file.Close(); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

func lanWrite(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func lanBody(w http.ResponseWriter, r *http.Request) []byte {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPayload))
	if err != nil {
		return nil
	}
	return body
}

func lanAuthDigest(r *http.Request) string {
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	bytes, err := wireEncoding.DecodeString(key)
	if !ok || err != nil || len(bytes) != 32 || wireEncoding.EncodeToString(bytes) != key {
		return ""
	}
	return lanDigest(bytes)
}

func (s *lanService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := lanAuthDigest(r)
	if key == "" {
		lanWrite(w, http.StatusUnauthorized, reject("UNAUTHORIZED", "设备未授权"))
		return
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == lanAPI+"/pair":
		s.beginPair(w, r, key)
		return
	case r.Method == http.MethodGet && r.URL.Path == lanAPI+"/device":
		s.device(w, key)
		return
	case r.Method == http.MethodPost && (r.URL.Path == lanAPI+"/request" || r.URL.Path == lanV2):
	default:
		http.NotFound(w, r)
		return
	}
	data := lanBody(w, r)
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.deviceID(key)
	temporary := id == "" && s.routeAccess != nil && r.URL.Path == lanV2 && isRouteInvoke(data) && s.routeAccess(key)
	if temporary {
		id = "relay:" + key
	}
	if id == "" {
		lanWrite(w, http.StatusUnauthorized, reject("UNAUTHORIZED", "设备未授权"))
		return
	}
	request, cancel := context.WithTimeout(r.Context(), 16*time.Second)
	defer cancel()
	if err := s.refreshProjects(request); err != nil {
		lanWrite(w, http.StatusOK, reject("HOST_ERROR", "本机连接配置暂不可用"))
		return
	}
	device := s.devices[id]
	if temporary {
		device.UseProxyProjects = true
	}
	grants := device.Grants
	if device.UseProxyProjects {
		configured := map[string]session.Grant{}
		for _, project := range s.engine.Projects() {
			configured[project.ID] = session.Grant{Read: true, Send: true, Create: true}
		}
		grants = &configured
	}
	var response session.Result
	if s.bridge != nil && r.URL.Path == lanV2 && isBridgeRequest(data) {
		response = s.bridge(request, s.proxyID, id, s.engine.RelayAccess(grants), data)
	} else {
		response = s.engine.DispatchPaired(request, id, grants, r.URL.Path == lanV2, device.UseProxyProjects, data)
	}
	if wait, ok := response.Value.(session.Deferred); ok {
		s.mu.Unlock()
		func() { defer s.mu.Lock(); response = wait(request) }()
		if s.deviceID(key) != id {
			lanWrite(w, http.StatusUnauthorized, reject("UNAUTHORIZED", "设备未授权"))
			return
		}
	}
	lanWrite(w, http.StatusOK, response)
}

// Both the paired device and local chat need current grants before dispatch.
// The caller holds s.mu.
func (s *lanService) refreshProjects(ctx context.Context) error {
	if s.catalog != nil {
		settings, err := s.catalog(ctx)
		if err != nil {
			return err
		}
		s.engine.ApplyCatalog(settings)
	}
	_ = s.engine.RefreshDesktopProjects(ctx)
	s.engine.RefreshCLI(ctx)
	return nil
}

// The caller holds s.mu while consulting or changing pairing state.
func (s *lanService) deviceID(digest string) string {
	for id, device := range s.devices {
		if subtle.ConstantTimeCompare([]byte(device.Digest), []byte(digest)) == 1 {
			return id
		}
	}
	return ""
}

func (s *lanService) beginPair(w http.ResponseWriter, r *http.Request, digest string) {
	var request struct {
		Ticket string `json:"ticket"`
		Label  string `json:"label"`
	}
	if !decodeJSON(lanBody(w, r), &request) || len(request.Label) > 120 || strings.ContainsAny(request.Label, "\r\n\t\x1b") {
		lanWrite(w, http.StatusBadRequest, reject("PAIRING_INVALID", "配对请求无效"))
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	claim := &s.claim
	if time.Now().After(claim.expires) || subtle.ConstantTimeCompare([]byte(request.Ticket), []byte(claim.ticket)) != 1 ||
		(claim.digest != "" && claim.digest != digest) || s.deviceID(digest) != "" {
		lanWrite(w, http.StatusBadRequest, reject("PAIRING_INVALID", "配对码无效或已使用"))
		return
	}
	if claim.digest == "" {
		device, err := randomBytes(8)
		if err != nil {
			lanWrite(w, 500, reject("HOST_ERROR", "无法生成配对信息"))
			return
		}
		verification, err := rand.Int(rand.Reader, big.NewInt(1000000))
		if err != nil {
			lanWrite(w, 500, reject("HOST_ERROR", "无法生成配对信息"))
			return
		}
		claim.device, claim.digest, claim.label = hex.EncodeToString(device), digest, request.Label
		claim.verification = fmt.Sprintf("%06d", verification)
		fmt.Fprintf(s.admin, "Pairing request %s (%s). Compare the verification code shown on the phone and approve locally.\n", claim.device, claim.label)
	}
	lanWrite(w, http.StatusOK, map[string]string{"status": "pending", "verification": claim.verification})
}

func (s *lanService) device(w http.ResponseWriter, digest string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id := s.deviceID(digest); id != "" {
		lanWrite(w, http.StatusOK, map[string]any{"status": "approved", "proxy_id": s.proxyID, "label": s.hostName(), "remark": s.profile.Remark, "device_id": id, "request_version": 2})
	} else if s.routeAccess != nil && s.routeAccess(digest) {
		lanWrite(w, http.StatusOK, map[string]any{"status": "approved", "proxy_id": s.proxyID, "label": s.hostName(), "request_version": 2})
	} else if s.claim.digest == digest && time.Now().Before(s.claim.expires) {
		lanWrite(w, http.StatusOK, map[string]string{"status": "pending"})
	} else {
		lanWrite(w, http.StatusUnauthorized, reject("UNAUTHORIZED", "设备未授权"))
	}
}

func (s *lanService) approve(code string, device lanDevice) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	claim := s.claim
	if code == "" || code != claim.verification || claim.digest == "" || time.Now().After(claim.expires) {
		return errors.New("no pending pairing matches that code")
	}
	if len(s.devices) >= 64 {
		return errors.New("revoke an unused device first")
	}
	device.Digest = claim.digest
	device.Label = claim.label
	s.devices[claim.device] = device
	if err := s.state.Save("lan-devices.json", s.devices); err != nil {
		delete(s.devices, claim.device)
		return err
	}
	s.claim = lanClaim{}
	fmt.Fprintln(s.admin, "Device approved:", claim.device)
	return nil
}

func (s *lanService) revoke(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	device, exists := s.devices[id]
	if !exists {
		return errors.New("LAN device is unknown")
	}
	delete(s.devices, id)
	if err := s.state.Save("lan-devices.json", s.devices); err != nil {
		s.devices[id] = device
		return err
	}
	fmt.Fprintln(s.admin, "Device revoked:", id)
	return nil
}

func (s *lanService) console(input io.Reader, origin string, cert []byte) {
	reader := bufio.NewScanner(input)
	for reader.Scan() {
		action, value, _ := strings.Cut(strings.TrimSpace(reader.Text()), " ")
		var err error
		switch action {
		case "approve":
			err = s.approve(value, lanDevice{UseProxyProjects: true})
		case "revoke":
			err = s.revoke(value)
		case "qr":
			err = s.invitation(origin, cert, value)
		case "devices":
			s.mu.Lock()
			for id, device := range s.devices {
				fmt.Fprintln(s.admin, id, device.Label)
			}
			s.mu.Unlock()
		default:
			err = errors.New("use qr <new png path>, approve <code>, devices, or revoke <device id>")
		}
		if err != nil {
			fmt.Fprintln(s.admin, err)
		}
	}
}

func Run(ctx context.Context, args []string, input io.Reader, output io.Writer) error {
	flags := flag.NewFlagSet("lan", flag.ContinueOnError)
	var options Options
	options.AddFlags(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected LAN positional arguments")
	}
	return Serve(ctx, options, input, output, ConsoleOptions{})
}

type Options struct {
	ConfigPath, StatePath, Address, Advertise, Label, QRPath, AdminAddress string
}

func (o *Options) AddFlags(flags *flag.FlagSet) {
	flags.StringVar(&o.ConfigPath, "config", "", "local host and project grants")
	flags.StringVar(&o.StatePath, "state-dir", "", "separate private LAN state directory")
	flags.StringVar(&o.Address, "listen", "", "private IPv4 address and port")
	flags.StringVar(&o.Advertise, "advertise", "", "optional phone-reachable IPv4 address and port to include in the QR")
	flags.StringVar(&o.Label, "label", "", "machine display name")
	flags.StringVar(&o.QRPath, "qr-out", "", "new private pairing QR PNG")
	flags.StringVar(&o.AdminAddress, "admin-listen", "", "optional loopback management address, e.g. 127.0.0.1:63660")
}

type ConsoleOptions struct {
	Bridge           RelayBridge
	RouteAccess      func(string) bool
	RouteEndpoint    func(string, string, []byte)
	ProjectExtension session.ProjectExtension
	Brand, Edition   string
	SettingsURL      string
	SettingsDevice   string
	SettingsOrigin   string
	SettingsActive   func(context.Context) bool
	LoadCatalog      func(context.Context) (session.CatalogSettings, error)
	BindCatalog      func(*localstate.Dir) error
}

// Serve runs the shared pairing service with the selected local catalog.
func Serve(ctx context.Context, o Options, input io.Reader, output io.Writer, console ConsoleOptions) error {
	endpoint, err := netip.ParseAddrPort(o.Address)
	if err != nil || !endpoint.Addr().Is4() || !(endpoint.Addr().IsPrivate() || endpoint.Addr().IsLoopback()) || endpoint.Port() == 0 ||
		o.StatePath == "" || o.ConfigPath == "" {
		return errors.New("LAN requires --listen with a private IPv4 address and port, --state-dir and --config")
	}
	published := endpoint
	if o.Advertise != "" {
		published, err = netip.ParseAddrPort(o.Advertise)
		if err != nil || !published.Addr().Is4() || !published.Addr().IsGlobalUnicast() || published.Port() == 0 {
			return errors.New("--advertise requires a reachable IPv4 address and port")
		}
	}
	path, err := filepath.Abs(o.ConfigPath)
	if err != nil {
		return err
	}
	rawConfig, err := localstate.Read(path, session.ConfigMaxBytes)
	if err != nil {
		return err
	}
	config, err := session.DecodeConfig(rawConfig)
	if err != nil {
		return err
	}
	state, err := localstate.Open(o.StatePath)
	if err != nil {
		return err
	}
	defer state.Close()
	if _, err := os.Lstat(filepath.Join(state.Path, "device.json")); !errors.Is(err, os.ErrNotExist) {
		return errors.New("use a separate state directory for the LAN service")
	}
	if console.BindCatalog != nil {
		if err := console.BindCatalog(state); err != nil {
			return err
		}
	}
	identity, certificate, err := loadLANIdentity(state, published.Addr())
	if err != nil {
		return err
	}
	engine, err := session.Open(state, config, lanDigest(identity.Key))
	if err != nil {
		return err
	}
	defer engine.Close()
	engine.Extension = console.ProjectExtension
	machine := strings.TrimSpace(o.Label)
	if machine == "" {
		machine, _ = os.Hostname()
	}
	if machine == "" {
		machine = "Codex"
	}
	machine = string([]rune(machine)[:min(len([]rune(machine)), 100)])
	service, err := newLANService(state, engine, identity.Cert, machine, output)
	if err != nil {
		return err
	}
	service.catalog = console.LoadCatalog
	service.bridge = console.Bridge
	service.routeAccess = console.RouteAccess
	service.routeEndpoint = console.RouteEndpoint
	service.routeRoot = identity.Cert
	listener, err := net.Listen("tcp4", endpoint.String())
	if err != nil {
		return err
	}
	defer listener.Close()
	server := &http.Server{
		Handler: service, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{certificate}},
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 12 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 30 * time.Second,
	}
	origin := "https://" + published.String()
	service.currentOrigin = origin
	if service.routeEndpoint != nil && !published.Addr().IsLoopback() {
		service.routeEndpoint(origin, service.proxyID, identity.Cert)
		defer service.routeEndpoint("", "", nil)
	}
	if o.AdminAddress != "" {
		stop, err := serveLANAdmin(service, o.AdminAddress, origin, identity.Cert, path, lanDigest(rawConfig), config, console)
		if err != nil {
			return err
		}
		defer stop()
		fmt.Fprintln(output, "Agma LAN pairing management: http://"+o.AdminAddress+"/")
	}
	fmt.Fprintln(output, "Agma LAN HTTPS", origin)
	if o.QRPath != "" {
		if err := service.invitation(origin, identity.Cert, o.QRPath); err != nil {
			return err
		}
	}
	go service.console(input, origin, identity.Cert)
	running, stopRunning := context.WithCancel(ctx)
	defer stopRunning()
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-running.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 22*time.Second)
		defer cancel()
		if server.Shutdown(shutdown) != nil {
			_ = server.Close()
		}
	}()
	if console.Bridge != nil && runtime.GOOS == "darwin" && !published.Addr().IsLoopback() {
		// Advertise only an opaque service name and port. Resolve its address
		// again on the phone and require the original pairing certificate.
		command := exec.CommandContext(running, "/usr/bin/dns-sd", "-R", "Agma-"+service.proxyID[:12], "_agma._tcp", "local.", fmt.Sprint(published.Port()))
		if command.Start() == nil {
			go func() { _ = command.Wait() }()
		}
	}
	if console.Bridge != nil && o.Advertise == "" && !endpoint.Addr().IsLoopback() {
		err = serveMovingLAN(running, service, server, listener, endpoint)
	} else {
		err = server.ServeTLS(listener, "", "")
	}
	stopRunning()
	<-stopped
	// A detached mutation may be saving its receipt after its phone disconnects.
	service.mu.Lock()
	service.mu.Unlock()
	if !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
