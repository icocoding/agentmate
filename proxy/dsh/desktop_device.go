package dsh

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/gorilla/websocket"
)

const (
	desktopProfileSource = "browser-profile"
	desktopUserAgent     = "AgmaProxy/1.0"
)

var desktopProfileKey = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func (g RemoteGrant) deviceProfile() string {
	if desktopProfileKey.MatchString(g.DeviceProfile) {
		return g.DeviceProfile
	}
	// Give older grants an independent, origin-bound identity without replacing their cookie.
	key := sha256.Sum256([]byte("agma-dsh-device-profile\x00" + g.Origin + "\x00" + g.Value))
	key[6] = key[6]&0x0f | 0x40
	key[8] = key[8]&0x3f | 0x80
	return DesktopUUID(hex.EncodeToString(key[:16]))
}

func registerDesktopDevice(ctx context.Context, origin *url.URL, grant RemoteGrant) error {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	cookie := &http.Cookie{Name: RemoteCookieName(grant.Origin), Value: grant.Value}
	headers := http.Header{
		"Origin":     {origin.String()},
		"Cookie":     {cookie.String()},
		"User-Agent": {desktopUserAgent},
	}
	mux := *origin
	mux.Scheme = "ws"
	if origin.Scheme == "https" {
		mux.Scheme = "wss"
	}
	mux.Path = "/api/remote.mux"
	dialer := websocket.Dialer{HandshakeTimeout: 4 * time.Second}
	conn, response, err := dialer.DialContext(ctx, mux.String(), headers)
	if err != nil {
		if response != nil {
			response.Body.Close()
		}
		return errors.New("could not open DSH Desktop device presence")
	}
	defer conn.Close()

	deadline, _ := ctx.Deadline()
	conn.SetReadLimit(8192)
	if err := conn.SetReadDeadline(deadline); err != nil {
		return err
	}
	if err := conn.SetWriteDeadline(deadline); err != nil {
		return err
	}
	const stream = "agma-proxy-device"
	presence := map[string]any{
		"type": "open", "streamId": stream, "endpoint": "deviceHub/presence",
		"payload": map[string]any{"args": map[string]any{}},
	}
	if err := conn.WriteJSON(presence); err != nil {
		return errors.New("could not request DSH Desktop device presence")
	}
	var frame struct {
		Type     string
		StreamID string
		Value    struct{ Recognition string }
	}
	if err := conn.ReadJSON(&frame); err != nil || frame.Type != "item" || frame.StreamID != stream ||
		frame.Value.Recognition != desktopProfileSource {
		return errors.New("DSH Desktop did not offer browser-profile device recognition")
	}

	// Keep presence open until Desktop has associated this cookie with the profile and display name.
	if err := desktopDeviceRPC(ctx, origin, cookie, "deviceHub/reportRecognition", map[string]any{
		"source": desktopProfileSource, "evidence": grant.deviceProfile(),
	}); err != nil {
		return errors.New("DSH Desktop did not register the Proxy device")
	}
	if err := desktopDeviceRPC(ctx, origin, cookie, "deviceHub/reportBrowserDetails", map[string]any{
		"details": map[string]any{"browser": map[string]string{"name": "Agma Proxy"}},
	}); err != nil {
		return errors.New("DSH Desktop registered the device but did not accept its display name")
	}
	return nil
}

func desktopDeviceRPC(ctx context.Context, origin *url.URL, cookie *http.Cookie, method string, args map[string]any) error {
	id, err := desktopRemoteUUID()
	if err != nil {
		return err
	}
	wire := map[string]any{
		"type": "client-request", "rpcId": id, "method": method,
		"payload": map[string]any{"args": args},
	}
	resp, err := desktopRemotePost(ctx, origin, "/api/"+method, wire, cookie)
	if err != nil {
		return err
	}
	var reply desktopRPCResult
	if desktopRemoteDecode(resp, &reply) != nil || resp.StatusCode != http.StatusOK ||
		reply.Type != "server-response" || reply.RPCID != id || reply.Result.OK == nil || !*reply.Result.OK {
		return errors.New("DSH Desktop device request failed")
	}
	return nil
}
