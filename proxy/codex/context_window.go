package codex

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ContextWindow is the most recent model request, never the cumulative bill.
type ContextWindow struct {
	Used int64 `json:"used"`
	Size int64 `json:"size"`
}

func window(used *int64, size int64) *ContextWindow {
	if used == nil || *used < 0 || size <= 0 {
		return nil
	}
	return &ContextWindow{Used: *used, Size: size}
}

func (l *LiveProgress) observeTokens(raw json.RawMessage) {
	var p struct {
		ThreadID   string
		TokenUsage struct {
			Last               struct{ TotalTokens *int64 }
			ModelContextWindow int64
		}
	}
	if json.Unmarshal(raw, &p) != nil || p.ThreadID == "" {
		return
	}
	usage := window(p.TokenUsage.Last.TotalTokens, p.TokenUsage.ModelContextWindow)
	l.mu.Lock()
	defer l.mu.Unlock()
	if usage == nil {
		delete(l.windows, p.ThreadID)
		return
	}
	if l.windows == nil {
		l.windows = make(map[string]ContextWindow)
	}
	if len(l.windows) >= 256 {
		for k := range l.windows {
			delete(l.windows, k)
			break
		}
	}
	l.windows[p.ThreadID] = *usage
}

func (c *Client) ContextWindow(thread Thread) *ContextWindow {
	if !c.Connected() {
		return nil
	}
	return c.conn.live.ContextWindow(thread, c.remote == nil)
}

// Call only after thread authorization. A remote host must never select a
// local file. On reconnect, a local rollout can supply the last observation.
func (l *LiveProgress) ContextWindow(thread Thread, local bool) *ContextWindow {
	l.mu.Lock()
	usage, ok := l.windows[thread.ID]
	l.mu.Unlock()
	if ok {
		return &usage
	}
	if !local {
		return nil
	}
	return localObservation(thread, lastWindow)
}

func localCodexHome() string {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		base, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		home = filepath.Join(base, ".codex")
	}
	return home
}

// A local rollout is usable only after the host, session root and file header agree.
func localObservation[T any](thread Thread, read func(io.ReaderAt, int64) *T) *T {
	home := localCodexHome()
	if home == "" || thread.ID == "" || !filepath.IsAbs(thread.Path) {
		return nil
	}
	root, err := filepath.EvalSymlinks(filepath.Join(home, "sessions"))
	if err != nil {
		return nil
	}
	path, err := filepath.EvalSymlinks(thread.Path)
	if err != nil || !strings.HasSuffix(filepath.Base(path), "-"+thread.ID+".jsonl") {
		return nil
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return nil
	}
	stat, err := os.Stat(path)
	if err != nil || !stat.Mode().IsRegular() {
		return nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !os.SameFile(info, stat) {
		return nil
	}
	var meta struct {
		Type    string
		Payload struct{ ID string }
	}
	if json.NewDecoder(io.LimitReader(file, 256<<10)).Decode(&meta) != nil ||
		meta.Type != "session_meta" || meta.Payload.ID != thread.ID {
		return nil
	}
	return read(file, info.Size())
}

func lastWindow(file io.ReaderAt, size int64) *ContextWindow {
	return lastObservation(file, size, 2<<20, []byte(`"token_count"`), func(line []byte) (*ContextWindow, bool) {
		var event struct {
			Type    string
			Payload struct {
				Type string
				Info *struct {
					Last struct {
						Total *int64 `json:"total_tokens"`
					} `json:"last_token_usage"`
					Size int64 `json:"model_context_window"`
				}
			}
		}
		if json.Unmarshal(line, &event) == nil && event.Type == "event_msg" && event.Payload.Type == "token_count" && event.Payload.Info != nil {
			return window(event.Payload.Info.Last.Total, event.Payload.Info.Size), true
		}
		return nil, false
	})
}

// Skip unrelated lines without decoding large message or image records.
func lastObservation[T any](file io.ReaderAt, size, limit int64, marker []byte, parse func([]byte) (*T, bool)) *T {
	const block = 32 << 10
	buf := make([]byte, block)
	var suffix []byte
	for end := size; end > 0 && size-end < limit; {
		n := min(end, int64(block))
		end -= n
		if _, err := file.ReadAt(buf[:n], end); err != nil {
			return nil
		}
		lines := buf[:n]
		if len(suffix) > 0 {
			lines = append(lines, suffix...)
		}
		for {
			split := bytes.LastIndexByte(lines, '\n')
			if split < 0 && end > 0 {
				suffix = append(suffix[:0], lines[:min(len(lines), block)]...)
				break
			}
			line := lines[split+1:]
			if bytes.Contains(line[:min(len(line), 256)], marker) {
				if value, found := parse(line); found {
					return value
				}

			}
			if split < 0 {
				break
			}
			lines = lines[:split]
		}
	}
	return nil
}
