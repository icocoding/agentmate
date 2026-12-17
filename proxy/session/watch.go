package session

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/icocoding/agentmate/proxy/codex"
	"github.com/icocoding/agentmate/proxy/localstate"
)

const watchFile = "lan-watches-v2.json"

type watchReference struct {
	Project string `json:"project_id"`
	Thread  string `json:"thread_id"`
}

func watchReferences(dir string) ([]watchReference, error) {
	data, err := localstate.Read(filepath.Join(dir, watchFile), 64<<10)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var watches []watchReference
	if json.Unmarshal(data, &watches) != nil || len(watches) > codex.MaxWatches {
		return nil, errors.New("invalid direct connection watch list")
	}
	return watches, nil
}

func (e *Engine) loadWatches() error {
	watches, err := watchReferences(e.state.Path)
	e.watches = watches
	return err
}

func WatchHookCommand(args []string, input io.Reader, output io.Writer) {
	codex.HandleWatchHook(args, input, output, WatchesThread)
}

// WatchesThread reports whether this private direct-connection state follows thread.
func WatchesThread(dir, thread string) bool {
	watches, err := watchReferences(dir)
	return err == nil && slices.ContainsFunc(watches, func(ref watchReference) bool {
		return ref.Thread == thread
	})
}

func (e *Engine) watchedThread(ctx context.Context, permissions *map[string]Grant, ref watchReference) (codex.Thread, bool, Result) {
	project, exists := e.project(ref.Project)
	grant := e.grant(permissions, ref.Project, true)
	if !grant.Read || (ref.Project != unassigned &&
		(!exists || project.Host == "dsh" || project.SourceID != "" || e.cliRoute[ref.Project] != "")) {
		return codex.Thread{}, false, forbidden()
	}
	thread := e.readGrant(ctx, permissions, params{Project: ref.Project, Thread: ref.Thread})
	if !thread.Read || thread.Project != ref.Project {
		return codex.Thread{}, false, forbidden()
	}
	native, result := e.authorizedThread(ctx, thread)
	return native, thread.Send && grant.Send, result
}

func (e *Engine) setWatch(ctx context.Context, permissions *map[string]Grant, p params) Result {
	if p.Enabled == nil || p.Project == "" || p.Thread == "" || len(p.Thread) > 512 {
		return Reject("BAD_REQUEST", "请指定会话和关注状态")
	}
	ref := watchReference{Project: p.Project, Thread: p.Thread}
	_, _, result := e.watchedThread(ctx, permissions, ref)
	if !result.OK {
		return result
	}
	index := slices.Index(e.watches, ref)
	if (index >= 0) == *p.Enabled {
		return e.listWatches(ctx, permissions)
	}
	next := slices.Clone(e.watches)
	if *p.Enabled {
		if len(next) >= codex.MaxWatches {
			return Reject("WATCH_LIMIT", "每台 Proxy 最多可关注 16 个会话")
		}
		next = append(next, ref)
	} else {
		next = slices.Delete(next, index, index+1)
	}
	if err := e.state.Save(watchFile, next); err != nil {
		return Reject("WATCH_SAVE_FAILED", "无法保存关注的会话")
	}
	e.watches = next
	if !*p.Enabled && !slices.ContainsFunc(next, func(other watchReference) bool { return other.Thread == ref.Thread }) {
		if name := codex.WatchHookFile(ref.Thread); name != "" {
			_ = os.Remove(filepath.Join(e.state.Path, name))
		}
	}
	return e.listWatches(ctx, permissions)
}

func (e *Engine) listWatches(ctx context.Context, permissions *map[string]Grant) Result {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	chats := make([]codex.WatchedChat, 0, len(e.watches))
	for _, ref := range e.watches {
		thread, canSend, result := e.watchedThread(ctx, permissions, ref)
		if !result.OK {
			if result.Error.Code == "FORBIDDEN" {
				continue
			}
			return result
		}
		title := summary(thread, canSend)["title"].(string)
		row := codex.WatchedChat{ThreadID: ref.Thread, ProjectID: ref.Project, Title: title, CanSend: canSend}
		turn, _ := codex.LatestTurn(ctx, e.host.Call, ref.Thread)
		hook := codex.ReadWatchHook(e.state.Path, ref.Thread)
		appliedHook := hook.ApplyWatchHook(time.Now(), turn, &row)
		if !appliedHook {
			row.SetNativeStatus(thread.Status, turn)
		}
		if canSend && !appliedHook && row.Status == "approval" {
			for _, interaction := range e.host.PendingInteractions(ctx, thread) {
				if interaction.Kind != "questions" {
					row.Approval = Fingerprint([]byte(row.TurnID + "/" + interaction.ID))
					break
				}
			}
		}
		if !canSend && row.Status == "approval" {
			row.Status, row.Approval = "running", ""
		}
		chats = append(chats, row)
	}
	return success(map[string][]codex.WatchedChat{"watches": chats})
}
