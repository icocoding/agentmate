package session

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"github.com/icocoding/agentmate/proxy/codex"
	"github.com/icocoding/agentmate/proxy/connection"
	"github.com/icocoding/agentmate/proxy/fileexport"
	"github.com/icocoding/agentmate/proxy/localstate"
)

const cliProjectPrefix = "cli-"
const cliReceiptBackend = "cli"

type cliSource struct {
	engine    *Engine
	state     *localstate.Dir
	remoteDSH *connection.HarnessClient
	projects  []Project
	profile   connection.Profile
}

func (s *cliSource) close() {
	if s.engine != nil {
		s.engine.Close()
	}
	if s.state != nil {
		s.state.Close()
	}
}

// RefreshCLI picks up edits and removes access immediately when an endpoint or
// its credential changes. Project listings are cached between phone requests.
func (e *Engine) RefreshCLI(ctx context.Context) {
	profiles, raw, err := e.connectionProfiles()
	revision := Fingerprint(raw)
	if err == nil && revision == e.cliRevision && time.Since(e.cliCheck) < 4*time.Second {
		return
	}
	e.cliRevision, e.cliCheck = revision, time.Now()
	if e.cliSources == nil {
		e.cliSources = map[string]*cliSource{}
	}
	next := map[string]*cliSource{}
	e.cliRoute = map[string]string{}
	discovery, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	for _, profile := range profiles {
		if connection.Title(profile.Kind) == "" || !connection.ValidID(profile.ID) {
			continue
		}
		scope := Fingerprint([]byte(profile.ID + "\x00" + profile.Endpoint + "\x00" + profile.Token))
		source := e.cliSources[scope]
		if source == nil {
			source = e.openCLI(discovery, profile, scope)
		}
		if source == nil {
			continue
		}
		next[scope] = source
		if source.remoteDSH != nil {
			source.projects, err = source.harnessProjects(discovery, profile.Label, scope)
		} else {
			source.projects, err = source.codexProjects(discovery, profile.Label, scope)
			source.engine.projects = source.projects
		}
		if err == nil {
			for i := range source.projects {
				source.projects[i].SourceID = profile.ID
				e.cliRoute[source.projects[i].ID] = scope
			}
		}
	}
	for scope, source := range e.cliSources {
		if next[scope] == nil {
			source.close()
		}
	}
	e.cliSources = next
}

func (e *Engine) connectionProfiles() (map[string]connection.Profile, []byte, error) {
	if e.catalog != nil {
		raw, err := json.Marshal(e.catalog.Connections)
		return e.catalog.Connections, raw, err
	}
	return connection.ReadProfiles(e.state)
}

func (s *cliSource) codexProjects(ctx context.Context, section, scope string) ([]Project, error) {
	found, err := codex.RemoteProjects(ctx, s.engine.host.Call)
	if err != nil {
		return nil, err
	}
	rows := make([]Project, 0, len(found))
	for _, native := range found {
		id := cliProjectPrefix + Fingerprint([]byte(scope + "\x00" + native.ID))[:40]
		rows = append(rows, Project{ID: id, Host: "codex", Label: native.Label, Path: native.Roots[0], Section: section, Native: native})
	}
	return rows, nil
}

func (e *Engine) openCLI(ctx context.Context, profile connection.Profile, scope string) *cliSource {
	if profile.Kind == connection.Harness {
		client, err := connection.NewHarnessClient(profile)
		if err != nil {
			return nil
		}
		return &cliSource{remoteDSH: client}
	}
	client, err := codex.NewRemoteClient(profile)
	if err != nil || ctx.Err() != nil {
		return nil
	}
	path := filepath.Join(e.state.Path, "lan-cli", scope)
	if e.observing {
		// The dispatch engine owns the directory lock. Read its atomic ledger
		// without acquiring a second writer lock or creating state on disk.
		engine, err := Open(&localstate.Dir{Path: path}, Config{}, e.cursorKey+"/cli/"+scope)
		if err != nil {
			return nil
		}
		engine.host = *client
		return &cliSource{engine: engine, profile: profile}
	}
	state, err := localstate.Open(path)
	if err != nil {
		return nil
	}
	engine, err := Open(state, Config{}, e.cursorKey+"/cli/"+scope)
	if err != nil {
		state.Close()
		return nil
	}
	engine.host = *client
	engine.desktopQueue = nil
	return &cliSource{engine: engine, state: state, profile: profile}
}

func (e *Engine) dispatchCLI(ctx context.Context, device string, permissions *map[string]Grant, v2 bool, op operation, p params, projectID string, raw []byte) (Result, bool) {
	if e.cliRoute == nil {
		return Result{}, false
	}
	if op.Method == "requests.status" {
		row := e.records[device+"/"+p.Request]
		if row.Backend != cliReceiptBackend {
			return Result{}, false
		}
		projectID = row.Project
	}
	if !strings.HasPrefix(projectID, cliProjectPrefix) || projectID == "" {
		return Result{}, false
	}
	scope := e.cliRoute[projectID]
	source := e.cliSources[scope]
	if source == nil || !e.grant(permissions, projectID, v2).Read {
		return forbidden(), true
	}
	if source.remoteDSH != nil {
		project, _ := e.project(projectID)
		return e.dispatchCLIHarness(ctx, device, project, e.grant(permissions, projectID, v2), source, op, p), true
	}

	switch op.Method {
	case "threads.open_desktop", "threads.desktop_status":
		return Reject("DESKTOP_UNAVAILABLE", "请在此会话所在的电脑打开 Codex Desktop"), true
	case "project.files.list", "project.files.read":
		thread := source.engine.readGrant(ctx, permissions, p)
		if !thread.Read || thread.Project != projectID {
			return forbidden(), true
		}
		if _, result := source.engine.authorizedThread(ctx, thread); !result.OK {
			return result, true
		}
		return Reject("PROJECT_FILES_UNAVAILABLE", "此会话没有可浏览的项目目录"), true
	case "attachments.put":
		return Reject("METHOD_NOT_SUPPORTED", "内网 Codex 会话暂不支持上传附件"), true
	case "images.preview":
		return source.engine.messageImage(ctx, permissions, p, func(thread codex.Thread, ref string, limit int) []byte {
			return fileexport.Read(ctx, e.remoteFiles, source.profile.ID, source.profile.Endpoint, thread.CWD, ref, limit)
		}), true
	case "files.read":
		threadGrant := source.engine.readGrant(ctx, permissions, p)
		if !threadGrant.Read || threadGrant.Project != projectID {
			return forbidden(), true
		}
		thread, result := source.engine.authorizedThread(ctx, threadGrant)
		if !result.OK {
			return result, true
		}
		return e.readCLIFile(ctx, device, source, projectID, thread, p), true
	case "threads.create", "messages.send", "messages.steer":
		if !v2 || !requestID.MatchString(op.ID) || len(p.Attachments) != 0 {
			return Reject("BAD_REQUEST", "无法处理此内网会话请求"), true
		}
		grant := e.grant(permissions, projectID, v2)
		if op.Method == "threads.create" && !grant.Create || op.Method != "threads.create" && !grant.Send {
			return forbidden(), true
		}
		key := device + "/" + op.ID
		data, _ := json.Marshal(p)
		digest := Fingerprint(append([]byte(op.Method+"\n"), data...))
		existing, found := e.records[key]
		if found && (existing.Backend != cliReceiptBackend || existing.Project != projectID || existing.Digest != digest) {
			return Reject("REQUEST_CONFLICT", "请求编号已用于另一项操作"), true
		}
		if !found && (len(e.records) >= 16000 || e.persist(key, record{Backend: cliReceiptBackend, Project: projectID, Digest: digest}) != nil) {
			return Reject("HOST_ERROR", "电脑无法保存内网请求路由"), true
		}
	}
	return source.engine.Dispatch(ctx, device, permissions, v2, raw), true
}

// The Codex service authenticates the native conversation. Its separate export
// serves only the file named in that conversation and allowed by the local grant.
func (e *Engine) readCLIFile(ctx context.Context, device string, source *cliSource, projectID string, thread codex.Thread, p params) Result {
	unavailable := Reject("FILE_UNAVAILABLE", "无法读取消息中引用的内网项目文件")
	if p.Offset < 0 || p.Offset > fileexport.MaxMessageFileBytes {
		return unavailable
	}
	ref := source.engine.linkedReference(ctx, thread, p, func(value string) string {
		return fileexport.ResolveReference(thread.CWD, normalizeRemoteReference(value))
	})
	if ref == "" {
		return unavailable
	}
	scope := strings.Join([]string{device, projectID, thread.ID, "files.read", p.Message, ref}, "\x00")
	cursor, ok := e.parse(scope, p.Cursor)
	if !ok {
		return Reject("CURSOR_INVALID", "文件路径已变化，请重新读取")
	}
	data := fileexport.Read(ctx, e.remoteFiles, source.profile.ID, source.profile.Endpoint, thread.CWD, ref, fileexport.MaxMessageFileBytes)
	if len(data) == 0 || p.Offset > len(data) {
		return unavailable
	}
	return e.fileData(scope, cursor, p, ref, data)
}
