package codex

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/icocoding/agentmate/proxy/connection"
	"github.com/icocoding/agentmate/proxy/localstate"
)

type HostConfig struct {
	URL       string `json:"url"`
	TokenFile string `json:"token_file"`
	// Launch lets the Proxy own the App Server process, so it can restart it
	// when Codex signs in to another account.
	Launch *LaunchConfig `json:"launch,omitempty"`
}

func (h HostConfig) Validate() error {
	address, err := url.Parse(h.URL)
	if err != nil {
		return ErrOffline
	}
	ip := net.ParseIP(address.Hostname())
	loopback := address.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
	if (address.Scheme != "ws" && address.Scheme != "wss") || !loopback ||
		address.User != nil || address.RawQuery != "" || address.Fragment != "" ||
		!filepath.IsAbs(h.TokenFile) {
		return errors.New("Codex requires a loopback WebSocket and absolute token file")
	}
	return nil
}

// A proxy serializes calls on the client. The reader resolves RPC replies
// and records host requests while the caller verifies access to the thread.
type Client struct {
	Config HostConfig
	conn   *rpcConn
	remote *connection.Profile
}

// NewRemoteClient connects only to a configured CLI profile. Outside private
// IP addresses, the remote host must use a trusted TLS certificate.
func NewRemoteClient(profile connection.Profile) (*Client, error) {
	if profile.Kind != connection.Codex || !profile.ValidEndpoint() {
		return nil, ErrOffline
	}
	address, _ := url.Parse(profile.Endpoint)
	if address.Scheme == "ws" {
		ip, err := netip.ParseAddr(address.Hostname())
		if err != nil || !(ip.IsPrivate() || ip.IsLoopback()) {
			return nil, ErrOffline
		}
	}
	return &Client{remote: &profile}, nil
}

func (c *Client) DisconnectedCopy() *Client {
	return &Client{Config: c.Config, remote: c.remote}
}

// Connected reports the initialized live App Server connection.
func (c *Client) Connected() bool {
	if c.conn == nil {
		return false
	}
	select {
	case <-c.conn.done:
		return false
	default:
		return true
	}
}

func (c *Client) Close() {
	if c.conn != nil {
		_ = c.conn.ws.Close()
		c.conn = nil
	}
}

func (c *Client) PendingInteractions(ctx context.Context, thread Thread) []Interaction {
	if !c.Connected() {
		return []Interaction{}
	}
	rpc := c.conn
	requests := rpc.interactions.Pending(thread.ID)
	switch RunStatus(thread.Status) {
	case "approval", "input":
		if len(requests) > 0 {
			return requests
		}
	default:
		delete(rpc.watched, thread.ID)
		return requests
	}
	if _, alreadyWatched := rpc.watched[thread.ID]; alreadyWatched || len(rpc.watched) >= 256 {
		return requests
	}
	// Subscribe to an already loaded native conversation without opening a turn
	// or changing its settings. Only a writable, verified thread reaches here.
	rpc.watched[thread.ID] = struct{}{}
	short, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	var ignored json.RawMessage
	_ = rpc.call(short, "thread/resume", map[string]any{"threadId": thread.ID, "excludeTurns": true}, &ignored)
	return rpc.interactions.Pending(thread.ID)
}

func (c *Client) RespondInteraction(ctx context.Context, thread, id, decision string, answers map[string]string) error {
	if !c.Connected() {
		return ErrInteractionGone
	}
	err := c.conn.interactions.Respond(ctx, thread, id, decision, answers, nil, c.conn.write)
	if errors.Is(err, ErrUncertain) {
		c.Close()
	}
	return err
}

func (c *Client) Call(ctx context.Context, method string, params, reply any) error {
	if c.conn != nil {
		select {
		case <-c.conn.done:
			c.Close()
		default:
		}
	}
	if c.conn == nil {
		var err error
		endpoint, token := c.Config.URL, ""
		if c.remote != nil {
			endpoint, token = c.remote.Endpoint, c.remote.Token
		} else {
			if err := c.Config.Validate(); err != nil {
				return ErrOffline
			}
			secret, err := localstate.Read(c.Config.TokenFile, 8192)
			token = strings.TrimSpace(string(secret))
			if err != nil || token == "" || strings.ContainsAny(token, "\r\n") {
				return ErrOffline
			}
		}
		c.conn, err = connectHostRPC(ctx, endpoint, token)
		if err != nil {
			// The host mutation has not been sent during initialization.
			return ErrOffline
		}
	}
	err := c.conn.call(ctx, method, params, reply)
	if errors.Is(err, ErrUncertain) {
		c.Close()
	}
	return err
}

func Unsupported(err error) bool {
	var rpc *RPCError
	return errors.As(err, &rpc) && rpc.Code == -32601
}

// QueueOrStart preserves the Desktop writer when the native queue is
// supported. Standard App Server exposes resume/start instead of that queue.
func QueueOrStart(ctx context.Context, call Call, thread Thread, request, text string) (state, turn string, err error) {
	return QueueInputOrStart(ctx, call, thread, request, TextInput(thread.ID, request, text)["input"].([]map[string]any))
}

func QueueInputOrStart(ctx context.Context, call Call, thread Thread, request string, input []map[string]any) (state, turn string, err error) {
	err = Queue(ctx, call, thread.ID, request, input)
	if !Unsupported(err) {
		if err == nil {
			StartIdleQueue(ctx, call, thread.ID)
		}
		return "queued", "", err
	}
	turn, err = startIdleTurn(ctx, call, thread, request, input, "", "", ChatPermission{})
	return "submitted", turn, err
}

func StartConfiguredInput(ctx context.Context, call Call, thread Thread, request string, input []map[string]any, model, effort string, permission ChatPermission) (string, error) {
	if thread.Status.Type == "active" {
		return "", ErrSettingsBusy
	}
	var queue struct{ Data []json.RawMessage }
	err := call(ctx, "thread/queue/list", map[string]any{"threadId": thread.ID, "limit": 1}, &queue)
	if err == nil && (queue.Data == nil || len(queue.Data) > 0) {
		return "", ErrSettingsBusy
	}
	if err != nil && !Unsupported(err) {
		// Nothing has been sent while checking the queue.
		if UnknownOutcome(err) {
			err = ErrOffline
		}
		return "", err
	}
	return startIdleTurn(ctx, call, thread, request, input, model, effort, permission)
}

var ErrSettingsBusy = errors.New("native thread has active or queued messages")

func startIdleTurn(ctx context.Context, call Call, thread Thread, request string, input []map[string]any, model, effort string, permission ChatPermission) (string, error) {
	if thread.Status.Type == "active" {
		return "", ErrSettingsBusy
	}
	var resumed struct {
		Thread Thread `json:"thread"`
	}
	err := call(ctx, "thread/resume", map[string]any{"threadId": thread.ID, "excludeTurns": true}, &resumed)
	if err != nil {
		// Resume can load a thread but cannot submit the user's message.
		if UnknownOutcome(err) {
			err = ErrOffline
		}
		return "", err
	}
	if resumed.Thread.ID != thread.ID || resumed.Thread.CWD != thread.CWD {
		return "", &RPCError{Code: -32000, Message: "native thread changed"}
	}
	if resumed.Thread.Status.Type == "active" {
		return "", ErrSettingsBusy
	}
	params := map[string]any{"threadId": thread.ID, "clientUserMessageId": request, "input": input}
	if model != "" {
		params["model"] = model
	}
	if effort != "" {
		params["effort"] = effort
	}
	permission.Apply(params)
	return StartTurn(ctx, call, params)
}

func UnknownOutcome(err error) bool {
	var rpc *RPCError
	return errors.Is(err, ErrUncertain) || (errors.As(err, &rpc) && rpc.Code == -32603)
}
