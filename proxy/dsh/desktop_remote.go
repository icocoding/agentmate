package dsh

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/icocoding/agentmate/proxy/localstate"
)

const DesktopRemoteFile = "dsh-desktop-remote.json"

var (
	desktopRequestID   = regexp.MustCompile(`^[a-f0-9]{32}$`)
	desktopPairingCode = regexp.MustCompile(`^[23456789ABCDEFGHJKLMNPQRSTUVWXYZ]{8}$`)
	desktopCookieValue = regexp.MustCompile(`^v[123]\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]{43}$`)
	desktopRemoteHTTP  = &http.Client{
		Transport: &http.Transport{
			DialContext:       (&net.Dialer{Timeout: 2 * time.Second}).DialContext,
			DisableKeepAlives: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       5 * time.Second,
	}
)

type RemoteGrant struct {
	Origin        string    `json:"origin"`
	Value         string    `json:"value"`
	Expires       time.Time `json:"expires"`
	DeviceProfile string    `json:"device_profile,omitempty"`
}

// The owner grants this credential to a single loopback origin through
// Desktop's pairing UI. The Proxy never uses the Electron window's cookie.
func RemoteOrigin(value string) (*url.URL, error) {
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") ||
		(u.Hostname() != "127.0.0.1" && u.Hostname() != "::1") || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawPath != "" || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("DSH Desktop address must be an explicit loopback origin")
	}
	number, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil || number == 0 || strconv.FormatUint(number, 10) != u.Port() ||
		(u.Scheme == "http" && number == 80) || (u.Scheme == "https" && number == 443) {
		return nil, errors.New("DSH Desktop address must include its listener port")
	}
	u.Path = ""
	return u, nil
}

func RemoteCookieName(origin string) string {
	hash := sha256.Sum256([]byte(origin))
	return "dsh-remote-" + base64.RawURLEncoding.EncodeToString(hash[:])
}

func desktopRejectedGrantPath(statePath string, grant RemoteGrant) string {
	id := sha256.Sum256([]byte(grant.Origin + "\n" + grant.Value))
	return filepath.Join(statePath, "dsh-desktop-rejected-"+hex.EncodeToString(id[:])+".json")
}

func readDesktopRemoteGrant(statePath string) (RemoteGrant, error) {
	var grant RemoteGrant
	data, err := localstate.Read(filepath.Join(statePath, DesktopRemoteFile), 8192)
	if err != nil {
		return grant, err
	}
	if json.Unmarshal(data, &grant) != nil || !desktopCookieValue.MatchString(grant.Value) {
		return grant, errors.New("DSH Desktop pairing is invalid or expired")
	}
	return grant, nil
}

func LoadDesktopRemote(statePath string) (RemoteGrant, *url.URL, error) {
	grant, err := readDesktopRemoteGrant(statePath)
	if err != nil {
		return grant, nil, err
	}
	if !time.Now().Before(grant.Expires) {
		return grant, nil, errors.New("DSH Desktop pairing is invalid or expired")
	}
	origin, err := RemoteOrigin(grant.Origin)
	if err != nil {
		return grant, nil, err
	}
	grant.Origin = origin.String()
	if _, err := localstate.Read(desktopRejectedGrantPath(statePath, grant), 16); !errors.Is(err, os.ErrNotExist) {
		return grant, nil, errors.New("DSH Desktop pairing was rejected")
	}
	return grant, origin, nil
}

func desktopRemotePost(ctx context.Context, origin *url.URL, path string, payload any, cookie *http.Cookie) (*http.Response, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	endpoint := *origin
	endpoint.Path = path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", origin.String())
	req.Header.Set("User-Agent", desktopUserAgent)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	return desktopRemoteHTTP.Do(req)
}

func desktopRemoteDecode(resp *http.Response, dst any) error {
	defer resp.Body.Close()
	const maxReply = 32 << 10
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReply+1))
	if err != nil || len(body) > maxReply || json.Unmarshal(body, dst) != nil {
		return errors.New("invalid DSH Desktop response")
	}
	return nil
}

func desktopRemoteUUID() (string, error) {
	var b [16]byte
	_, err := rand.Read(b[:])
	if err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return DesktopUUID(hex.EncodeToString(b[:])), nil
}

func DesktopUUID(id string) string {
	return id[:8] + "-" + id[8:12] + "-" + id[12:16] + "-" + id[16:20] + "-" + id[20:]
}

// DesktopRequestID normalizes a native journal's canonical RPC identifier.
func DesktopRequestID(value string) string {
	id := strings.ReplaceAll(value, "-", "")
	if desktopRequestID.MatchString(id) && DesktopUUID(id) == value {
		return id
	}
	return ""
}

type PairingTicket struct {
	ID             string `json:"id"`
	Secret         string `json:"secret"`
	Code           string `json:"code"`
	Authority      string `json:"authority"`
	Status         string `json:"status"`
	ExpiresInMS    int    `json:"expiresInMs"`
	PollIntervalMS int    `json:"pollIntervalMs"`
}

func PairDesktopRemote(ctx context.Context, origin *url.URL, statePath string, output io.Writer) error {
	if err := localstate.CheckPrivateDir(statePath); err != nil {
		return err
	}
	safeOrigin, err := RemoteOrigin(origin.String())
	if err != nil {
		return err
	}
	origin = safeOrigin
	id, err := desktopRemoteUUID()
	if err != nil {
		return err
	}
	var random [32]byte
	_, err = rand.Read(random[:])
	if err != nil {
		return err
	}
	secret := base64.RawURLEncoding.EncodeToString(random[:])
	credential := map[string]string{"id": id, "secret": secret}
	response, err := desktopRemotePost(ctx, origin, "/pairing/request", credential, nil)
	if err != nil {
		return errors.New("could not reach the DSH Desktop pairing endpoint")
	}
	var ticket PairingTicket
	if desktopRemoteDecode(response, &ticket) != nil || response.StatusCode != http.StatusOK ||
		ticket.ID != id || ticket.Secret != secret || ticket.Authority != origin.String() ||
		!desktopPairingCode.MatchString(ticket.Code) || ticket.ExpiresInMS <= 0 ||
		ticket.PollIntervalMS <= 0 || ticket.PollIntervalMS >= ticket.ExpiresInMS {
		return errors.New("DSH Desktop did not accept the pairing request")
	}
	fmt.Fprintf(output, "DSH Desktop → 远程连接 → 配对申请 → 批准 %s %s\n", ticket.Code[:4], ticket.Code[4:])
	ctx, cancel := context.WithTimeout(ctx, time.Duration(min(ticket.ExpiresInMS, 600000))*time.Millisecond)
	defer cancel()
	ticker := time.NewTicker(time.Duration(max(ticket.PollIntervalMS, 1000)) * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return errors.New("DSH Desktop pairing was interrupted or expired")
		case <-ticker.C:
		}
		poll, err := desktopRemotePost(ctx, origin, "/pairing/status", credential, nil)
		if err != nil {
			continue
		}
		var status PairingTicket
		if desktopRemoteDecode(poll, &status) != nil || poll.StatusCode != http.StatusOK {
			continue
		}
		switch status.Status {
		case "denied", "expired", "cancelled":
			return errors.New("DSH Desktop pairing was denied, expired, or cancelled")
		case "completed":
			for _, cookie := range poll.Cookies() {
				if cookie.Name == RemoteCookieName(origin.String()) && cookie.Path == "/" && cookie.Domain == "" &&
					cookie.HttpOnly && (!cookie.Secure || origin.Scheme == "https") &&
					desktopCookieValue.MatchString(cookie.Value) && time.Now().Before(cookie.Expires) {
					grant := RemoteGrant{Origin: origin.String(), Value: cookie.Value, Expires: cookie.Expires}
					if previous, err := readDesktopRemoteGrant(statePath); err == nil && previous.Origin == grant.Origin {
						grant.DeviceProfile = previous.deviceProfile()
					} else {
						grant.DeviceProfile = grant.deviceProfile()
					}
					if err := localstate.SaveFile(filepath.Join(statePath, DesktopRemoteFile), grant); err != nil {
						return errors.New("could not save the DSH Desktop pairing")
					}
					fmt.Fprintln(output, "DSH Desktop 配对完成")
					if err := registerDesktopDevice(ctx, origin, grant); err != nil {
						fmt.Fprintln(output, "设备管理登记未完成，可用 --register-device 重试")
					} else {
						fmt.Fprintln(output, "已在 DSH Desktop 设备管理登记 Agma Proxy")
					}
					return nil
				}
			}
			return errors.New("DSH Desktop did not issue a valid pairing credential")
		}
	}
}

type desktopRPCResult struct {
	Type   string `json:"type"`
	RPCID  string `json:"rpcId"`
	Result struct {
		OK    *bool `json:"ok"`
		Value struct {
			Accepted bool `json:"accepted"`
		} `json:"value"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	} `json:"result"`
}

func SubmitDesktopPrompt(ctx context.Context, statePath string, origin *url.URL, grant RemoteGrant, id, nativeID, message, delivery string) (state, errorCode string) {
	safeOrigin, err := RemoteOrigin(origin.String())
	if err != nil || safeOrigin.String() != grant.Origin || !desktopCookieValue.MatchString(grant.Value) || !time.Now().Before(grant.Expires) {
		return "failed", "HARNESS_DESKTOP_PAIRING_REQUIRED"
	}
	if !desktopRequestID.MatchString(id) || !IDValid(nativeID) || (delivery != "queue" && delivery != "steer") {
		return "failed", "HARNESS_DESKTOP_SEND_FAILED"
	}
	origin = safeOrigin
	const method = "session/prompt"
	request := map[string]any{
		"sessionId": nativeID,
		"requestId": DesktopUUID(id),
		"mode":      delivery,
		"content":   []map[string]string{{"type": "text", "text": message}},
	}
	wire := map[string]any{
		"type": "client-request", "rpcId": DesktopUUID(id), "method": method,
		"payload": map[string]any{"args": map[string]any{"request": request}},
	}
	resp, err := desktopRemotePost(ctx, origin, "/api/"+method, wire, &http.Cookie{Name: RemoteCookieName(grant.Origin), Value: grant.Value})
	if err != nil {
		var connectionError *net.OpError
		if errors.As(err, &connectionError) && connectionError.Op == "dial" {
			return "failed", "HARNESS_DESKTOP_REMOTE_OFFLINE"
		}
		return "uncertain", ""
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		resp.Body.Close()
		if resp.StatusCode == http.StatusUnauthorized {
			// Remember the rejected cookie across restarts without touching a newer pairing.
			_ = localstate.SaveFile(desktopRejectedGrantPath(statePath, grant), true)
		}
		return "failed", "HARNESS_DESKTOP_PAIRING_REQUIRED"
	}
	var reply desktopRPCResult
	if desktopRemoteDecode(resp, &reply) != nil || resp.StatusCode != http.StatusOK ||
		reply.Type != "server-response" || reply.RPCID != DesktopUUID(id) || reply.Result.OK == nil {
		return "uncertain", ""
	}
	if *reply.Result.OK && reply.Result.Value.Accepted {
		if delivery == "steer" {
			return "steered", ""
		}
		return "queued", ""
	}
	if !*reply.Result.OK && reply.Result.Error.Code != "" {
		return "failed", "HARNESS_DESKTOP_SEND_FAILED"
	}
	return "uncertain", ""
}

func VerifyDesktopRemoteGrant(ctx context.Context, grant RemoteGrant, origin *url.URL) error {
	safeOrigin, err := RemoteOrigin(origin.String())
	if err != nil || safeOrigin.String() != grant.Origin {
		return errors.New("invalid DSH Desktop origin")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodHead, safeOrigin.String()+"/", nil)
	if err != nil {
		return err
	}
	request.AddCookie(&http.Cookie{Name: RemoteCookieName(grant.Origin), Value: grant.Value})
	response, err := desktopRemoteHTTP.Do(request)
	if err != nil {
		return errors.New("could not reach the paired DSH Desktop address")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("paired DSH Desktop did not accept its credential (HTTP %d)", response.StatusCode)
	}
	return nil
}
