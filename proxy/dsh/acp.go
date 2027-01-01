package dsh

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Choice struct {
	Value, Name string
	Options     []Choice
}

type Option struct {
	ID, Category string
	Current      string `json:"currentValue"`
	Options      []Choice
}

func (option Option) Offers(value string) bool {
	for _, choice := range option.Options {
		if choice.Value == value {
			return true
		}
		for _, item := range choice.Options {
			if item.Value == value {
				return true
			}
		}
	}
	return false
}

func (option Option) Choices() []Choice {
	var choices []Choice
	for _, group := range option.Options {
		if len(group.Options) == 0 {
			choices = append(choices, group)
		} else {
			choices = append(choices, group.Options...)
		}
	}
	return choices
}

// Older journals sometimes store only the model name. Do not guess a
// provider when more than one route has the same model ID.
func (option Option) ResolveModel(model string) string {
	if model == "" || option.Offers(model) {
		return model
	}
	var match string
	for _, choice := range option.Choices() {
		if modelRoute(choice.Value)[1] == model {
			if match != "" {
				return ""
			}
			match = choice.Value
		}
	}
	return match
}

type Options []Option

func (options Options) Model() Option      { return options.find("model", "model") }
func (options Options) Reasoning() Option  { return options.find("thought_level", "reasoning_effort") }
func (options Options) Permission() Option { return options.find("permission", "permission_mode") }

func (options Options) find(category, id string) Option {
	for _, option := range options {
		if option.Category == category || option.ID == id {
			return option
		}
	}
	return Option{}
}

type acpReply struct {
	Capabilities struct {
		Prompt struct {
			Image bool `json:"image"`
		} `json:"promptCapabilities"`
	} `json:"agentCapabilities"`
	Version   int     `json:"protocolVersion"`
	SessionID string  `json:"sessionId"`
	Stop      string  `json:"stopReason"`
	Options   Options `json:"configOptions"`
}

type frame struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Error  json.RawMessage `json:"error"`
	Result acpReply        `json:"result"`
	Params struct {
		Session string             `json:"sessionId"`
		Options []PermissionOption `json:"options"`
		Tool    ToolApproval       `json:"toolCall"`
		Update  struct {
			ToolApproval
			Kind   string `json:"sessionUpdate"`
			Status string `json:"status"`
			Used   *int64 `json:"used"`
			Size   *int64 `json:"size"`
		} `json:"update"`
	} `json:"params"`
}

var ErrRejected = errors.New("DSH explicitly rejected an ACP request")
var ErrImageUnsupported = errors.New("DSH does not accept images on this connection")

type ACP struct {
	cmd          *exec.Cmd
	in           io.WriteCloser
	send         *json.Encoder
	frames       chan frame
	cancel       context.CancelFunc
	done         <-chan struct{}
	closeOnce    sync.Once
	temporary    string
	seq          int
	ID           string
	Options      Options
	imageEnabled bool
	imageRoutes  map[string]string
}

func (c Config) Open(ctx, lifetime context.Context, state, project, nativeID string) (*ACP, error) {
	return c.open(ctx, lifetime, state, project, nativeID, false, "")
}

func (c Config) OpenImageSession(ctx, lifetime context.Context, state, project, nativeID, model string) (*ACP, error) {
	return c.open(ctx, lifetime, state, project, nativeID, false, model)
}

func (c Config) Probe(ctx context.Context, state, project string) (Options, error) {
	client, err := c.open(ctx, ctx, state, project, "", true, "")
	if err != nil {
		return nil, err
	}
	defer client.Close()
	return client.Options, nil
}

// Some ACP profiles expose only the initial route in their model options.
// A configured image route can negotiate support on a separate connection.
func (c Config) ImageModels(ctx context.Context, state, project string) (Option, []string, error) {
	client, err := c.open(ctx, ctx, state, project, "", true, "")
	if err != nil {
		return Option{}, nil, err
	}
	defer client.Close()
	models := client.Options.Model()
	if client.imageEnabled && models.Current != "" {
		client.imageRoutes[models.Current] = models.Current
	}
	images := make([]string, 0, len(client.imageRoutes))
	for id := range client.imageRoutes {
		images = append(images, id)
	}
	sort.Strings(images)
	for _, id := range images {
		if !models.Offers(id) {
			models.Options = append(models.Options, Choice{Value: id, Name: client.imageRoutes[id]})
		}
	}
	return models, images, nil
}

func (c Config) open(ctx, lifetime context.Context, state, project, nativeID string, isolated bool, imageModel string) (*ACP, error) {
	if _, err := c.Workspace(project); err != nil {
		return nil, err
	}
	if nativeID != "" && !IDValid(nativeID) {
		return nil, ErrMembership
	}
	app, err := Discover(ctx, c.App)
	if err != nil {
		return nil, err
	}
	// ACP runs inside its temporary directory, so the profile and patch
	// paths must still resolve there when --state-dir was relative.
	state, err = filepath.Abs(state)
	if err != nil {
		return nil, err
	}
	temporary, err := os.MkdirTemp(state, "dsh-acp-")
	if err != nil {
		return nil, err
	}
	runtimeCtx, cancel := context.WithTimeout(lifetime, 30*time.Minute)
	client := &ACP{cancel: cancel, done: runtimeCtx.Done(), temporary: temporary, frames: make(chan frame)}
	started := false
	defer func() {
		if !started {
			client.Close()
		}
	}()
	home := c.Home
	if home == "" {
		home = Home()
	}
	args := []string{"--profile", "acp"}
	path, routes, err := prepareModelPatch(home, temporary, isolated, imageModel)
	if err != nil {
		return nil, err
	}
	if path != "" {
		args = append(args, "--patch", path)
	}
	cmd := exec.CommandContext(runtimeCtx, app.Launcher, args...)
	cmd.Dir = temporary
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = []string{
		"HOME=" + temporary, "DSH_HOME=" + home, "TMPDIR=" + temporary,
		"LANG=en_US.UTF-8", "DSH_TELEMETRY_MODE=DISABLED",
		"DSH_PERMISSION_MODE=workspace-write",
		"PATH=/usr/bin:/bin:/usr/sbin:/sbin:/usr/local/bin:/opt/homebrew/bin",
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, ErrUnavailable
	}
	client.in, client.send = in, json.NewEncoder(in)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, ErrUnavailable
	}
	if err := cmd.Start(); err != nil {
		return nil, ErrUnavailable
	}
	client.cmd = cmd
	go client.scan(runtimeCtx, out)
	reply, err := client.call(ctx, "initialize", map[string]any{
		"protocolVersion": 1, "clientCapabilities": map[string]any{},
		"clientInfo": map[string]string{"name": "Agma", "version": "1"},
	})
	if err != nil || reply.Version != 1 {
		return nil, ErrUnavailable
	}
	client.imageEnabled = reply.Capabilities.Prompt.Image
	method := "session/new"
	params := map[string]any{"cwd": project, "mcpServers": []any{}}
	if nativeID != "" {
		method = "session/resume"
		params["sessionId"] = nativeID
	}
	reply, err = client.call(ctx, method, params)
	if err != nil {
		return nil, err
	}
	client.ID = nativeID
	if nativeID == "" {
		client.ID = reply.SessionID
	}
	if !IDValid(client.ID) || (reply.SessionID != "" && reply.SessionID != client.ID) {
		return nil, ErrUnavailable
	}
	client.Options = reply.Options
	client.imageRoutes = routes
	started = true
	return client, nil
}

func (a *ACP) Close() {
	a.closeOnce.Do(func() {
		if a.ID != "" && a.cmd != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_, _ = a.call(ctx, "session/close", map[string]string{"sessionId": a.ID})
			cancel()
		}
		if a.in != nil {
			_ = a.in.Close()
		}
		if a.cmd != nil {
			timer := time.AfterFunc(2*time.Second, a.cancel)
			_ = a.cmd.Wait()
			timer.Stop()
		}
		a.cancel()
		_ = os.RemoveAll(a.temporary)
	})
}

func (a *ACP) scan(ctx context.Context, out io.Reader) {
	defer close(a.frames)
	scanner := bufio.NewScanner(out)
	scanner.Buffer(make([]byte, 8192), 8<<20)
	for scanner.Scan() {
		var f frame
		if json.Unmarshal(scanner.Bytes(), &f) != nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case a.frames <- f:
		}
	}
}

func (a *ACP) start(method string, params any) (int, error) {
	a.seq++
	return a.seq, a.send.Encode(map[string]any{"jsonrpc": "2.0", "id": a.seq, "method": method, "params": params})
}

func (a *ACP) wait(ctx context.Context, id int, controls *PromptControls) (acpReply, error) {
	var prompt *promptReview
	var stop <-chan struct{}
	var decisions <-chan PermissionDecision
	var timeout <-chan time.Time
	if controls != nil {
		prompt = newPromptReview(controls)
		defer prompt.clear()
		stop, decisions = controls.Stop, controls.Decisions
	}
	for {
		select {
		case <-ctx.Done():
			return acpReply{}, ctx.Err()
		case <-a.done:
			return acpReply{}, ErrUnavailable
		case <-timeout:
			return acpReply{}, ErrStopUnconfirmed
		case <-stop:
			stop, decisions = nil, nil
			for _, request := range prompt.requests {
				if err := a.replyPermission(request.rawID, ""); err != nil {
					return acpReply{}, err
				}
			}
			prompt.clear()
			prompt = nil
			timer := time.NewTimer(6 * time.Second)
			defer timer.Stop()
			timeout = timer.C
			if err := a.send.Encode(map[string]any{
				"jsonrpc": "2.0", "method": "session/cancel", "params": map[string]string{"sessionId": a.ID},
			}); err != nil {
				return acpReply{}, err
			}
		case decision, ok := <-decisions:
			if !ok {
				decisions = nil
				continue
			}
			select {
			case <-stop:
				continue
			default:
			}
			if request, ok := prompt.requests[decision.ID]; ok {
				prompt.dismiss(decision.ID)
				option := request.deny
				if decision.Allow {
					option = request.allow
				}
				if err := a.replyPermission(request.rawID, option); err != nil {
					return acpReply{}, err
				}
			}
		case reply, ok := <-a.frames:
			if !ok {
				return acpReply{}, io.ErrUnexpectedEOF
			}
			if reply.Method != "" {
				if reply.Method == "session/update" && reply.Params.Session == a.ID && prompt != nil {
					update := reply.Params.Update
					prompt.tools.Update(update.Kind, update.Status, update.ToolApproval)
					if update.Kind == "usage_update" && controls.UpdateContext != nil {
						if usage := LiveContext(update.Used, update.Size); usage != nil {
							controls.UpdateContext(usage)
						}
					}
				}
				if len(reply.ID) > 0 && string(reply.ID) != "null" {
					if err := a.respond(reply, prompt, timeout != nil); err != nil {
						return acpReply{}, err
					}
				}
				continue
			}
			if string(reply.ID) != strconv.Itoa(id) {
				continue
			}
			if data := strings.ToLower(string(reply.Error)); data != "" && data != "null" {
				if strings.Contains(data, "already active") || strings.Contains(data, "already owned") || strings.Contains(data, "session_already_owned") {
					return acpReply{}, ErrBusy
				}
				return acpReply{}, ErrRejected
			}
			return reply.Result, nil
		}
	}
}

func (a *ACP) respond(request frame, prompt *promptReview, stopping bool) error {
	if request.Method == "session/request_permission" && request.Params.Session == a.ID {
		if stopping {
			return a.replyPermission(request.ID, "")
		}
		allow, deny := PermissionChoices(request.Params.Options)
		if prompt != nil && prompt.offer(request, allow, deny) {
			return nil
		}
		return a.replyPermission(request.ID, deny)
	}
	return a.send.Encode(map[string]any{
		"jsonrpc": "2.0", "id": request.ID,
		"error": map[string]any{"code": -32601, "message": "Unsupported client method"},
	})
}

func (a *ACP) replyPermission(id json.RawMessage, option string) error {
	outcome := map[string]string{"outcome": "cancelled"}
	if option != "" {
		outcome = map[string]string{"outcome": "selected", "optionId": option}
	}
	return a.send.Encode(map[string]any{
		"jsonrpc": "2.0", "id": id, "result": map[string]any{"outcome": outcome},
	})
}

func (a *ACP) call(ctx context.Context, method string, data any) (acpReply, error) {
	if err := ctx.Err(); err != nil {
		return acpReply{}, err
	}
	id, err := a.start(method, data)
	if err != nil {
		return acpReply{}, err
	}
	return a.wait(ctx, id, nil)
}

func (a *ACP) Select(ctx context.Context, option Option, value string) error {
	if value == "" || value == option.Current {
		return nil
	}
	if option.ID == "" || !option.Offers(value) {
		return errors.New("DSH setting is not offered by this session")
	}
	reply, err := a.call(ctx, "session/set_config_option", map[string]string{"sessionId": a.ID, "configId": option.ID, "value": value})
	if err != nil {
		return err
	}
	for _, setting := range reply.Options {
		if setting.ID == option.ID && setting.Current == value {
			a.Options = reply.Options
			return nil
		}
	}
	return errors.New("DSH did not confirm the selected setting")
}

type Image struct {
	MediaType string
	Data      []byte
}

func (a *ACP) StartPrompt(text string, images ...Image) (int, error) {
	blocks := make([]map[string]any, 0, len(images)+1)
	if text != "" {
		blocks = append(blocks, map[string]any{"type": "text", "text": text})
	}
	if len(images) > 0 && (!a.imageEnabled || a.Options.Model().Current == "") {
		return 0, ErrImageUnsupported
	}
	for _, image := range images {
		blocks = append(blocks, map[string]any{"type": "image", "mimeType": image.MediaType, "data": image.Data})
	}
	return a.start("session/prompt", map[string]any{"sessionId": a.ID, "prompt": blocks})
}

func (a *ACP) WaitPrompt(ctx context.Context, id int, controls *PromptControls) (string, error) {
	reply, err := a.wait(ctx, id, controls)
	return reply.Stop, err
}
