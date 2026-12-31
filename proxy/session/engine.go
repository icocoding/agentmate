package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/icocoding/agentmate/proxy/codex"
	"github.com/icocoding/agentmate/proxy/dsh"
	"github.com/icocoding/agentmate/proxy/fileexport"
	"github.com/icocoding/agentmate/proxy/localstate"
)

const ledgerFile = "lan-receipts-v2.json"
const unassigned = "~unassigned"

type record struct {
	Backend          string  `json:"backend,omitempty"`
	DesktopSteerTurn string  `json:"desktop_steer_turn,omitempty"`
	SteerQueueID     string  `json:"steer_queue_id,omitempty"`
	DesktopRemote    bool    `json:"desktop_remote,omitempty"`
	Digest           string  `json:"digest"`
	Project          string  `json:"project_id"`
	Method           string  `json:"method"`
	NativeRequest    string  `json:"native_request_id"`
	Turn             string  `json:"turn_id,omitempty"`
	Receipt          Receipt `json:"receipt"`
}

// Extensions must explicitly opt into limited read-only project access.
type readOnlyExtension interface{ SupportsReadOnlyProject() bool }

// Deferred replies wait without holding the LAN device lock. No project data
// is returned on wake-up; a fresh authorized query retrieves the snapshot.
type Deferred func(context.Context) Result
type ProjectExtension interface {
	ProjectCapabilities(context.Context, Project) map[string]any
	ProjectRequest(context.Context, Project, string, string, json.RawMessage) Result
}

type Engine struct {
	Extension          ProjectExtension
	dsh                dsh.Config
	dshEnabled         bool
	dshLife            context.Context
	cancelDSH          context.CancelFunc
	dshJobs            sync.WaitGroup
	dshRunMu           sync.Mutex
	dshRuns            map[string]*dshRun
	dshACP             atomic.Int32
	state              *localstate.Dir
	host               codex.Client
	desktopQueue       func(context.Context, codex.Thread, string, string) (string, string)
	desktopHandoffs    codex.DesktopHandoffs
	projects           []Project
	configured         []Project
	catalog            *CatalogSettings
	projectCheck       time.Time
	projectError       error
	dshProjects        []Project
	dshProjectError    error
	projectPreferences map[string]projectPreference
	cliSources         map[string]*cliSource
	cliRoute           map[string]string
	cliCheck           time.Time
	cliRevision        string
	threads            map[string]ThreadGrant
	records            map[string]record
	created            map[string]string
	watches            []watchReference
	remoteFiles        []fileexport.Grant
	cursorKey          string
	observeCache       observeCache
	observing          bool
}

func Open(state *localstate.Dir, config Config, cursorKey string) (*Engine, error) {
	lifetime, cancel := context.WithCancel(context.Background())
	e := &Engine{dsh: config.DSH, dshEnabled: !config.DSH.Disabled, dshLife: lifetime, cancelDSH: cancel, state: state, host: codex.Client{Config: config.Host}, projects: activeProjects(config),
		threads: map[string]ThreadGrant{}, records: map[string]record{}, created: map[string]string{}, cursorKey: cursorKey}
	e.desktopQueue = codex.SteerDesktopQueue
	e.configured = config.Projects
	e.remoteFiles = config.RemoteFiles
	if err := e.loadProjectPreferences(); err != nil {
		cancel()
		return nil, err
	}
	if err := e.loadWatches(); err != nil {
		cancel()
		return nil, err
	}
	for _, t := range config.Threads {
		if t.Project == "" {
			t.Project = unassigned
		}
		e.threads[t.ID] = t
	}
	data, err := localstate.Read(filepath.Join(state.Path, ledgerFile), 32<<20)
	if errors.Is(err, os.ErrNotExist) {
		return e, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(data, &e.records) != nil || e.records == nil {
		return nil, errors.New("invalid LAN receipt ledger")
	}
	for _, row := range e.records {
		e.rememberCreated(row)
	}
	return e, nil
}

func activeProjects(config Config) []Project {
	if !config.DSH.Disabled {
		return config.Projects
	}
	projects := make([]Project, 0, len(config.Projects))
	for _, project := range config.Projects {
		if project.Host != "dsh" {
			projects = append(projects, project)
		}
	}
	return projects
}

func (e *Engine) Close() {
	e.desktopHandoffs.Close()
	e.cancelDSH()
	e.dshJobs.Wait()
	e.host.Close()
	for _, source := range e.cliSources {
		source.close()
	}
}

// DesktopLinks reports actual initialized connections. The LAN service
// serializes the Codex client with its requests.
func (e *Engine) DesktopLinks() (codexConnected, dshConnected bool) {
	return e.host.Connected(), e.dshACP.Load() > 0
}

func (e *Engine) Projects() []Project {
	projects := slices.Clone(e.projects)
	for _, source := range e.cliSources {
		projects = append(projects, source.projects...)
	}
	return projects
}

func (e *Engine) rememberCreated(row record) {
	if row.Method == "threads.create" && row.Receipt.ThreadID != "" {
		e.created[row.Receipt.ThreadID] = row.Project
	}
}

func (e *Engine) persist(key string, row record) error {
	prior, exists := e.records[key]
	e.records[key] = row
	if err := e.state.Save(ledgerFile, e.records); err != nil {
		if exists {
			e.records[key] = prior
		} else {
			delete(e.records, key)
		}
		return err
	}
	e.rememberCreated(row)
	return nil
}

type params struct {
	ExecutionHost       string            `json:"execution_host,omitempty"`
	Project             string            `json:"project_id"`
	Workspace           string            `json:"workspace_id"`
	Thread              string            `json:"thread_id"`
	Request             string            `json:"request_id"`
	Text                string            `json:"text"`
	Older               string            `json:"older_cursor"`
	Newer               string            `json:"newer_cursor"`
	Cursor              string            `json:"cursor"`
	Limit               int               `json:"limit"`
	Model               string            `json:"model,omitempty"`
	Effort              string            `json:"reasoning_effort,omitempty"`
	Turn                string            `json:"turn_id,omitempty"`
	Decision            string            `json:"decision,omitempty"`
	Interaction         string            `json:"interaction_id,omitempty"`
	Answers             map[string]string `json:"answers,omitempty"`
	Path                string            `json:"project_path,omitempty"`
	FileRef             string            `json:"file_ref,omitempty"`
	ImageIndex          *int              `json:"image_index,omitempty"`
	Message             string            `json:"message_id,omitempty"`
	Messages            []string          `json:"message_ids,omitempty"`
	Section             string            `json:"section,omitempty"`
	Offset              int               `json:"offset,omitempty"`
	Permission          string            `json:"permission_mode,omitempty"`
	PermissionConfirmed bool              `json:"permission_confirmed,omitempty"`
	Attachments         []string          `json:"attachments,omitempty"`
	Upload              string            `json:"upload_id,omitempty"`
	FileName            string            `json:"file_name,omitempty"`
	FileSize            int               `json:"file_size,omitempty"`
	Chunk               string            `json:"chunk,omitempty"`
	Enabled             *bool             `json:"enabled,omitempty"`
}

type operation struct {
	ID     string          `json:"request_id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

var allowed = map[string][]string{
	"connections.list":       {},
	"projects.list":          {"limit", "cursor"},
	"threads.list":           {"project_id", "limit", "cursor"},
	"threads.leave":          {"project_id", "thread_id"},
	"threads.open_desktop":   {"project_id", "thread_id"},
	"threads.desktop_status": {"project_id", "thread_id"},
	"threads.read":           {"project_id", "thread_id", "limit", "older_cursor", "newer_cursor"},
	"threads.read_progress":  {"project_id", "thread_id", "limit", "older_cursor", "newer_cursor"},
	"threads.read_timeline":  {"project_id", "thread_id", "limit", "older_cursor", "newer_cursor"},
	"activity.list":          {"project_id", "thread_id", "message_ids"},
	"activity.read":          {"project_id", "thread_id", "message_id", "section", "offset", "cursor"},
	"interactions.list":      {"project_id", "thread_id"},
	"interactions.respond":   {"project_id", "thread_id", "interaction_id", "decision", "answers"},
	"watches.list":           {},
	"watches.set":            {"project_id", "thread_id", "enabled"},
	"messages.send":          {"execution_host", "project_id", "thread_id", "text", "model", "reasoning_effort", "permission_mode", "permission_confirmed", "attachments"},
	"threads.create":         {"execution_host", "project_id", "workspace_id", "text", "model", "reasoning_effort", "permission_mode", "permission_confirmed", "attachments"},
	"models.list":            {"project_id", "thread_id"},
	"reasoning.list":         {"project_id", "thread_id", "model"},
	"permissions.list":       {"project_id", "thread_id"},
	"messages.read":          {"project_id", "thread_id", "message_id", "offset", "cursor"},
	"messages.steer":         {"project_id", "thread_id", "text", "turn_id", "attachments"},
	"turns.stop":             {"project_id", "thread_id", "turn_id"},
	"messages.queue":         {"project_id", "thread_id", "request_id", "decision", "text", "turn_id"},
	"project.files.list":     {"project_id", "thread_id", "project_path", "limit", "cursor"},
	"project.files.read":     {"project_id", "thread_id", "project_path", "offset", "cursor"},
	"attachments.put":        {"project_id", "thread_id", "upload_id", "file_name", "file_size", "offset", "chunk"},
	"files.read":             {"project_id", "thread_id", "message_id", "file_ref", "offset", "cursor"},
	"images.preview":         {"project_id", "thread_id", "message_id", "image_index"},
	"requests.status":        {"request_id"},
}

func strict(data []byte, out any) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(out) == nil && d.Decode(new(any)) == io.EOF
}

func (e *Engine) Dispatch(ctx context.Context, device string, permissions *map[string]Grant, v2 bool, data []byte) Result {
	return e.DispatchPaired(ctx, device, permissions, v2, false, data)
}

// DispatchPaired lets a Proxy-managed device see configured sources even when their catalog is empty.
func (e *Engine) DispatchPaired(ctx context.Context, device string, permissions *map[string]Grant, v2, managed bool, data []byte) Result {
	var op operation
	if !strict(data, &op) || op.Method == "" {
		return Reject("BAD_REQUEST", "请求格式无效")
	}
	if !v2 {
		switch op.Method {
		case "threads.read_progress", "threads.read_timeline":
			op.Method = "threads.read"
		case "projects.list", "threads.list", "threads.read":
		default:
			return Reject("METHOD_NOT_SUPPORTED", "此直连版本不提供该方法")
		}
	}
	if op.Method == "projects.extension" && e.Extension != nil {
		var x struct {
			Project string          `json:"project_id"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params"`
		}
		if !strict(op.Params, &x) || x.Method == "" || len(x.Params) == 0 {
			return Reject("BAD_REQUEST", "项目操作无效")
		}
		project, ok := e.extensionProject(permissions, v2, x.Project)
		if !ok {
			return forbidden()
		}
		return e.Extension.ProjectRequest(ctx, project, op.ID, x.Method, x.Params)
	}
	fields, ok := allowed[op.Method]
	if !ok {
		return Reject("METHOD_NOT_SUPPORTED", "此直连版本不提供该方法")
	}
	var raw map[string]json.RawMessage
	var p params
	if !strict(op.Params, &raw) || raw == nil || !strict(op.Params, &p) {
		return Reject("BAD_REQUEST", "请求参数无效")
	}
	for key, value := range raw {
		if !slices.Contains(fields, key) || string(value) == "null" {
			return Reject("BAD_REQUEST", "此操作不接受该参数")
		}
	}
	if IsMessageTextOperation(op.Method, p.Decision) && len(p.Text) > MaxMessageTextBytes {
		return Reject("MESSAGE_TOO_LONG", "消息超过 24000 个 UTF-8 字节")
	}
	if p.Limit < 0 || p.Limit > 200 {
		return Reject("BAD_REQUEST", "分页范围无效")
	}
	switch op.Method {
	case "watches.list":
		return e.listWatches(ctx, permissions)
	case "watches.set":
		return e.setWatch(ctx, permissions, p)
	}
	projectID := p.Project
	if op.Method == "threads.create" && projectID == "" {
		projectID = p.Workspace
	}
	if reply, handled := e.dispatchCLI(ctx, device, permissions, v2, op, p, projectID, data); handled {
		return reply
	}
	project, _ := e.project(projectID)
	if project.Host == "dsh" || strings.HasPrefix(p.Thread, dshPrefix) {
		return e.dispatchDSH(ctx, device, permissions, v2, op, p)
	}
	switch op.Method {
	case "connections.list":
		return e.connectionDirectory(ctx, permissions, managed)
	case "projects.list":
		return e.listProjects(device, permissions, v2, p)
	case "threads.list":
		reply := e.listThreads(ctx, device, permissions, v2, p)
		if project, ok := e.extensionProject(permissions, v2, p.Project); ok && reply.OK && p.Cursor == "" {
			if meta := e.Extension.ProjectCapabilities(ctx, project); len(meta) != 0 {
				reply.Value.(map[string]any)["project_extensions"] = meta
			}
		}
		return reply
	case "threads.read", "threads.read_progress", "threads.read_timeline":
		return e.read(ctx, device, permissions, v2, p, op.Method)
	case "activity.list", "activity.read":
		return e.activity(ctx, device, permissions, p, op.Method)
	case "interactions.list", "interactions.respond":
		return e.interaction(ctx, permissions, p, op.Method)
	case "messages.read":
		return e.readMessage(ctx, device, permissions, p)
	case "images.preview":
		return e.messageImage(ctx, permissions, p, nil)

	case "models.list", "reasoning.list", "permissions.list":
		return e.settings(ctx, permissions, op.Method, p)
	case "attachments.put":
		return e.putAttachment(ctx, device, permissions, p)
	case "threads.leave", "threads.open_desktop", "threads.desktop_status":
		return e.leaveThread(ctx, permissions, p, op.Method)
	case "turns.stop":
		return e.stopTurn(ctx, permissions, p)
	case "messages.queue":
		if p.Decision == "" {
			return e.manageQueue(ctx, device, permissions, p)
		}
		job, cancel := context.WithTimeout(context.WithoutCancel(ctx), 16*time.Second)
		defer cancel()
		return e.manageQueue(job, device, permissions, p)
	case "project.files.list", "project.files.read", "files.read":
		return e.files(ctx, device, permissions, op.Method, p)
	case "requests.status":
		return e.status(ctx, device, permissions, p.Request)
	default:
		if !requestID.MatchString(op.ID) || (strings.TrimSpace(p.Text) == "" && len(p.Attachments) == 0) {
			return Reject("BAD_REQUEST", "请求编号无效或缺少消息内容")
		}
		if op.Method == "threads.create" {
			if p.Project == "" {
				p.Project = p.Workspace
			}
			if p.Workspace != "" && p.Workspace != p.Project {
				return Reject("BAD_REQUEST", "项目范围不一致")
			}
			p.Workspace = ""
		}
		// Once accepted the operation continues through a phone disconnect.
		job, cancel := context.WithTimeout(context.WithoutCancel(ctx), 16*time.Second)
		defer cancel()
		return e.submit(job, device, permissions, op, p)
	}
}

func (e *Engine) project(id string) (Project, bool) {
	if scope, ok := e.cliRoute[id]; ok {
		for _, p := range e.cliSources[scope].projects {
			if p.ID == id {
				return p, true
			}
		}
		return Project{}, false
	}
	for _, p := range e.projects {
		if p.ID == id {
			return p, true
		}
	}
	return Project{}, false
}

func (e *Engine) extensionProject(permissions *map[string]Grant, v2 bool, id string) (Project, bool) {
	if !v2 || e.Extension == nil || id == "" {
		return Project{}, false
	}
	p, ok := e.project(id)
	g := e.grant(permissions, id, v2)
	if !ok || p.Path == "" || p.Host == "dsh" || p.SourceID != "" || !g.Read || permissions == nil {
		return Project{}, false
	}
	if !g.Send || !g.Create {
		if x, ok := e.Extension.(readOnlyExtension); !ok || !x.SupportsReadOnlyProject() {
			return Project{}, false
		}
		p.ExtensionReadOnly = true
	}
	return p, true
}

func (e *Engine) grant(permissions *map[string]Grant, id string, v2 bool) Grant {
	project, exists := e.project(id)
	if !exists && id != unassigned {
		return Grant{}
	}
	if permissions == nil {
		if e.catalog != nil && slices.ContainsFunc(e.catalog.Workspaces, func(workspace Project) bool {
			return workspace.ID == project.ID
		}) && !slices.ContainsFunc(e.configured, func(configured Project) bool {
			return configured.ID == project.ID
		}) {
			return Grant{}
		}
		if project.Host == "dsh" {
			// Legacy pairings predate native DSH discovery.
			return Grant{Read: slices.ContainsFunc(e.configured, func(configured Project) bool {
				return configured.Host == "dsh" && configured.ID == project.ID
			})}
		}
		return Grant{Read: project.Native.ID == ""}
	}
	g := (*permissions)[id]
	if !g.Read || !v2 {
		return Grant{Read: g.Read}
	}
	g.Create = g.Create && exists && e.CanCreateProject(project)
	return g
}

func (e *Engine) threadGrant(id string) ThreadGrant {
	if t, ok := e.threads[id]; ok {
		return t
	}
	if project, ok := e.created[id]; ok {
		return ThreadGrant{ID: id, Project: project, Read: true, Send: true}
	}
	return ThreadGrant{}
}

func (e *Engine) authorizedThread(ctx context.Context, g ThreadGrant) (codex.Thread, Result) {
	native, err := codex.Read(ctx, e.host.Call, g.ID)
	if err != nil {
		return native, hostFailure(err)
	}
	if !e.sameContext(native, g.Project) {
		return native, forbidden()
	}
	return native, Result{OK: true}
}

func (e *Engine) sameContext(thread codex.Thread, id string) bool {
	if thread.Ephemeral || thread.Parent != "" || thread.AttachedTo != "" {
		return false
	}
	if id == unassigned {
		return true
	}
	p, ok := e.project(id)
	if !ok || p.Host == "dsh" {
		return false
	}
	if p.Native.ID != "" {
		return p.Native.ContainsThread(thread)
	}
	actual, err := canonicalDirectory(thread.CWD)
	return err == nil && actual == p.Path
}

func forbidden() Result { return Reject("FORBIDDEN", "电脑未授权此项目或会话的操作") }
func hostFailure(err error) Result {
	if errors.Is(err, errTurnChanged) {
		return Reject("TURN_CHANGED", "执行轮次已变化，请重新选择发送方式")
	}
	if errors.Is(err, codex.ErrSettingsBusy) {
		return Reject("SETTINGS_BUSY", "请等 Codex 完成当前执行和排队消息后再切换设置")
	}
	if errors.Is(err, codex.ErrSettingsNotLoaded) {
		return Reject("MODEL_NOT_LOADED", "当前宿主未载入此会话，请沿用原设置发送")
	}
	if errors.Is(err, codex.ErrQueueUnsupported) {
		return Reject("QUEUE_UNSUPPORTED", "当前 Codex 不支持原生队列，请在原应用发送")
	}
	if errors.Is(err, codex.ErrOffline) {
		return Reject("HOST_NOT_READY", "电脑上的 Codex 暂不可用")
	}
	return Reject("HOST_ERROR", "Codex 暂时无法处理此请求")
}
