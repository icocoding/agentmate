package dsh

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/icocoding/agentmate/proxy/codex"
	"github.com/klauspost/compress/zstd"
	"golang.org/x/sys/unix"
)

const maxJournal = 256 << 20
const maxVisibleMessages = 10000

var journalName = regexp.MustCompile(`^session(?:\.v([1-9][0-9]*))?\.jsonl(?:\.zstd)?$`)
var NativeID = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,160}$`)

type Session struct {
	ID, CWD, Title, Model, Effort, Permission string
	Updated                                   time.Time
	Busy                                      bool
	OpenTurn                                  string
	Messages                                  []Message
	Usage                                     *SessionUsage
}

type Message struct {
	ID, Turn, Role, Text string
	Timestamp            int64
	Activity             *codex.TimelineActivity
	RequestID            string
}

type journalMessage struct {
	ID      string                                      `json:"id"`
	Content []struct{ Type, Text string }               `json:"content"`
	CallID  string                                      `json:"toolCallId"`
	IsError bool                                        `json:"isError"`
	Source  struct{ Kind, Model, CallID, RPCID string } `json:"source"`
}

type journalEvent struct {
	Type string `json:"type"`
	Seq  int64  `json:"seq"`
	Time int64  `json:"time"`
	Data struct {
		journalMessage
		Message                               journalMessage `json:"message"`
		CallID, Name                          string
		Turn                                  int64
		Title, Model, ReasoningEffort, Preset string
		Header                                struct {
			Config struct {
				Model, ReasoningEffort string
			} `json:"config"`
		} `json:"header"`
	} `json:"data"`
}

func IDValid(id string) bool {
	return id != "." && id != ".." && NativeID.MatchString(id)
}

func sessionFile(path string) (string, error) {
	list, err := os.ReadDir(path)
	if err != nil {
		return "", err
	}
	version := -1
	var filename string
	for _, file := range list {
		match := journalName.FindStringSubmatch(file.Name())
		if !file.Type().IsRegular() || match == nil {
			continue
		}
		n, _ := strconv.Atoi(match[1])
		if n > version || n == version && strings.HasSuffix(file.Name(), ".zstd") {
			version, filename = n, file.Name()
		}
	}
	if filename == "" || version > 4 {
		return "", os.ErrNotExist
	}
	return filepath.Join(path, filename), nil
}

func nativeFile(name string) (*os.File, error) {
	fd, err := unix.Open(name, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), name)
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		return nil, errors.New("not a regular DSH file")
	}
	return file, nil
}

func journalBusy(path string) bool {
	file, err := nativeFile(filepath.Join(filepath.Dir(path), "session.lock"))
	if errors.Is(err, os.ErrNotExist) {
		return false
	}
	if err != nil {
		return true
	}
	defer file.Close()
	return unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil
}

func readSession(path, project string, accepts func(string) bool, history bool) (Session, error) {
	f, err := nativeFile(path)
	if err != nil {
		return Session{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() > maxJournal {
		return Session{}, errors.New("invalid DSH session snapshot")
	}
	var reader io.Reader = io.LimitReader(f, info.Size())
	if strings.HasSuffix(path, ".zstd") {
		decoder, err := zstd.NewReader(reader, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(64<<20))
		if err != nil {
			return Session{}, err
		}
		defer decoder.Close()
		reader = decoder
	}
	lines := bufio.NewScanner(io.LimitReader(reader, maxJournal+1))
	lines.Buffer(make([]byte, 8192), 16<<20)
	var header struct{ Type, ID, CWD, Origin string }
	if !lines.Scan() || json.Unmarshal(lines.Bytes(), &header) != nil || header.Type != "session" || !IDValid(header.ID) || header.Origin == "subagent" || !accepts(header.ID) {
		return Session{}, errors.New("invalid DSH session header")
	}
	if physical, ok := CanonicalWorkspace(header.CWD); !ok || physical != project {
		return Session{}, ErrMembership
	}
	row := Session{ID: header.ID, CWD: project, Updated: info.ModTime(), Busy: journalBusy(path)}
	var title string
	var turn int64
	var usage UsageFold
	calls := ToolTrace{}
	for lines.Scan() {
		var event journalEvent
		if json.Unmarshal(lines.Bytes(), &event) != nil {
			continue
		}
		if history {
			usage.Apply(event.Type, lines.Bytes())
		}
		switch event.Type {
		case "turn/start":
			turn++
			if event.Data.Turn > 0 {
				row.OpenTurn = strconv.FormatInt(event.Data.Turn, 10)
			} else {
				row.OpenTurn = ""
			}
			clear(calls)
		case "turn/end":
			if row.OpenTurn == strconv.FormatInt(event.Data.Turn, 10) {
				row.OpenTurn = ""
			}
		case "tool/call":
			if history {
				calls.Start(event.Data.CallID, event.Data.Name, event.Time)
			}
		case "tool/result":
			if !history {
				continue
			}
			message := event.Data.Message
			callID := message.CallID
			if callID == "" {
				callID = message.Source.CallID
			}
			if step := calls.Settle(callID, event.Time, message.IsError); step != nil {
				if len(row.Messages) == maxVisibleMessages {
					return Session{}, errors.New("DSH history exceeds the readable limit")
				}
				row.Messages = append(row.Messages, Message{
					ID: "tool-" + strconv.FormatInt(event.Seq, 10), Turn: strconv.FormatInt(turn, 10),
					Role: "activity", Activity: step, Timestamp: event.Time,
				})
			}
		case "session/title":
			title = strings.TrimSpace(event.Data.Title)
		case "model/selection":
			row.Model, row.Effort = event.Data.Model, event.Data.ReasoningEffort
		case "request/header":
			// Current Desktop journals persist the effective model settings on
			// each request. Some sessions have no model/selection events, so the
			// header is the only place that records the active reasoning level.
			config := event.Data.Header.Config
			if config.Model != "" || config.ReasoningEffort != "" {
				if config.Model != "" {
					row.Model = config.Model
				}
				row.Effort = config.ReasoningEffort
			}
		case "permission/preset":
			row.Permission = event.Data.Preset
		case "user/message", "assistant/message":
			role := "user"
			message := event.Data.journalMessage
			if event.Type == "assistant/message" {
				role = "assistant"
				message = event.Data.Message
				if row.Model == "" {
					row.Model = message.Source.Model
				}
			} else {
				if message.Content == nil {
					message = event.Data.Message
				}
				if message.Source.Kind != "" && message.Source.Kind != "user" {
					continue
				}
			}
			var text []string
			for _, block := range message.Content {
				if block.Type == "text" && block.Text != "" {
					text = append(text, block.Text)
				}
			}
			if len(text) == 0 {
				continue
			}
			content := strings.Join(text, "\n")
			if role == "user" && row.Title == "" {
				row.Title = strings.TrimSpace(content)
			}
			if !history {
				continue
			}
			if len(row.Messages) == maxVisibleMessages {
				return Session{}, errors.New("DSH history exceeds the readable limit")
			}
			id := message.ID
			if id == "" || len(id) > 160 {
				id = strconv.FormatInt(event.Seq, 10)
			}
			entry := Message{ID: id, Turn: strconv.FormatInt(turn, 10), Role: role, Text: content, Timestamp: event.Time}
			if role == "user" {
				entry.RequestID = DesktopRequestID(message.Source.RPCID)
			}
			row.Messages = append(row.Messages, entry)
		}
	}
	if err := lines.Err(); err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return Session{}, err
	}
	if title != "" {
		row.Title = title
	}
	row.Usage = usage.Result()
	return row, nil
}

func (c Config) Sessions(ctx context.Context, project string, only string, created []string) ([]Session, error) {
	workspace, err := c.Workspace(project)
	if err != nil {
		return nil, err
	}
	if only != "" && (workspace.Archived[only] || !workspace.SessionIDs[only] && !slices.Contains(created, only)) {
		return nil, ErrMembership
	}
	home := c.Home
	if home == "" {
		home = Home()
	}
	root := filepath.Join(home, "sessions")
	if _, err := os.Lstat(filepath.Join(root, ".segments", "sessions.sqlite")); !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: unsupported DSH session storage", ErrUnavailable)
	}
	paths, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	logs := map[string]Session{}
	for _, directory := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !directory.IsDir() || !strings.HasPrefix(directory.Name(), "--") {
			continue
		}
		path := filepath.Join(root, directory.Name())
		candidates, err := os.ReadDir(path)
		if err != nil {
			continue
		}
		for _, candidate := range candidates {
			if !candidate.IsDir() {
				continue
			}
			name, err := sessionFile(filepath.Join(path, candidate.Name()))
			if err != nil {
				continue
			}
			row, err := readSession(name, project, func(id string) bool {
				return !workspace.Archived[id] && (only == "" || id == only) && (workspace.SessionIDs[id] || slices.Contains(created, id))
			}, only != "")
			if err != nil {
				continue
			}
			if prior, found := logs[row.ID]; !found || prior.Updated.Before(row.Updated) {
				logs[row.ID] = row
			}
		}
	}
	result := make([]Session, 0, len(logs))
	for _, row := range logs {
		result = append(result, row)
	}
	return result, nil
}
