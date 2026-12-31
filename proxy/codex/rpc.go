package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var ErrOffline = errors.New("Codex App Server is unavailable")
var ErrUncertain = errors.New("Codex App Server outcome is unknown")

type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *RPCError) Error() string {
	return fmt.Sprintf("Codex App Server rejected the request (%d)", e.Code)
}

type rpcReply struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *RPCError       `json:"error"`
}

type rpcConn struct {
	writerHost   WriterHost
	ws           *websocket.Conn
	done         chan struct{}
	mu           sync.Mutex
	seq          uint64
	pending      map[string]chan rpcReply
	live         LiveProgress
	interactions InteractionQueue
	watched      map[string]struct{}
}

func newRPC(ws *websocket.Conn) *rpcConn {
	ws.SetReadLimit(8 * 1024 * 1024)
	connection := &rpcConn{ws: ws, done: make(chan struct{}), pending: map[string]chan rpcReply{}, watched: map[string]struct{}{}}
	go connection.read()
	return connection
}

func (r *rpcConn) read() {
	defer close(r.done)
	defer r.ws.Close()
	for {
		var message rpcReply
		if err := r.ws.ReadJSON(&message); err != nil {
			return
		}
		if len(message.Result) == 0 && message.Error == nil {
			r.live.Observe(message.Method, message.Params)
			r.interactions.Observe(message.ID, message.Method, message.Params)
			continue
		}
		r.mu.Lock()
		reply := r.pending[string(message.ID)]
		r.mu.Unlock()
		if reply != nil {
			select {
			case reply <- message:
			default:
			}
		}
	}
}

func (r *rpcConn) call(ctx context.Context, method string, params any, target any) error {
	if ctx.Err() != nil {
		return ErrOffline
	}
	r.mu.Lock()
	r.seq++
	id := r.seq
	key := strconv.FormatUint(id, 10)
	reply := make(chan rpcReply, 1)
	r.pending[key] = reply
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.pending, key)
		r.mu.Unlock()
	}()
	if err := r.write(map[string]any{"id": id, "method": method, "params": params}); err != nil {
		return ErrUncertain
	}
	select {
	case answer := <-reply:
		if answer.Error != nil {
			return answer.Error
		}
		if method == "thread/start" || method == "thread/resume" {
			r.live.ObservePermissionReply(answer.Result)
		}
		if err := json.Unmarshal(answer.Result, target); err != nil {
			return ErrUncertain
		}
		return nil
	case <-ctx.Done():
		return ErrUncertain
	case <-r.done:
		return ErrUncertain
	}
}

func (r *rpcConn) write(message any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.ws.SetWriteDeadline(time.Now().Add(8 * time.Second)); err != nil {
		return err
	}
	return r.ws.WriteJSON(message)
}

func connectHostRPC(ctx context.Context, address, token string) (*rpcConn, error) {
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	headers := http.Header{}
	if token != "" {
		headers.Set("Authorization", "Bearer "+token)
	}
	ws, response, err := dialer.DialContext(ctx, address, headers)
	if err != nil {
		if response != nil {
			_ = response.Body.Close()
		}
		return nil, ErrOffline
	}
	c := newRPC(ws)
	params := map[string]any{
		"clientInfo":   map[string]string{"name": "agentmate", "title": "AgentMate", "version": "0.1.0"},
		"capabilities": map[string]bool{"experimentalApi": true},
	}
	var init struct {
		Home string `json:"codexHome"`
	}
	if err := c.call(ctx, "initialize", params, &init); err != nil {
		_ = ws.Close()
		return nil, err
	}
	c.writerHost = NewWriterHost(init.Home, ws.LocalAddr(), ws.RemoteAddr())
	if err := c.write(map[string]string{"method": "initialized"}); err != nil {
		_ = ws.Close()
		return nil, ErrOffline
	}
	return c, nil
}
