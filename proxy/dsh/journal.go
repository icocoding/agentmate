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
var imageID = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

type Session struct {
	ID, CWD, Title, Model, Effort, Permission string
	Updated                                   time.Time
	Busy                                      bool
	LastTurnFailed                            bool
	OpenTurn                                  string
	PendingApprovals                          int
	Messages                                  []Message
	Usage                                     *SessionUsage
}

type Message struct {
	ID, Turn, Role, Text string
	Images               []string
	Timestamp            int64
	Activity             *codex.TimelineActivity
	RequestID            string
}

type journalMessage struct {
	ID      string `json:"id"`
	Content []struct {
		Type, Text string
		Attachment struct {
			ID string `json:"attachmentId"`
		} `json:"attachment"`
	} `json:"content"`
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
		Reason                                json.RawMessage `json:"reason"`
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
	pending := map[string]bool{}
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
			row.LastTurnFailed = false
			if event.Data.Turn > 0 {
				row.OpenTurn = strconv.FormatInt(event.Data.Turn, 10)
			} else {
				row.OpenTurn = ""
			}
			clear(calls)
		case "turn/end":
			if row.OpenTurn == strconv.FormatInt(event.Data.Turn, 10) {
				row.OpenTurn = ""
				var reason struct {
					Kind string `json:"kind"`
				}
				row.LastTurnFailed = json.Unmarshal(event.Data.Reason, &reason) == nil && reason.Kind == "error"
			}
			clear(pending)
		case "approval/asked":
			id := event.Data.ID
			if id == "" {
				id = strconv.FormatInt(event.Seq, 10)
			}
			pending[id] = true
		case "approval/decided":
			delete(pending, event.Data.ID)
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
			var text, images []string
			for _, block := range message.Content {
				if block.Type == "text" && block.Text != "" {
					text = append(text, block.Text)
				}
				if block.Type == "image" && len(images) < 4 && imageID.MatchString(block.Attachment.ID) {
					images = append(images, strings.TrimPrefix(block.Attachment.ID, "sha256:"))
				}
			}
			if len(text) == 0 && len(images) == 0 {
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
			entry := Message{ID: id, Turn: strconv.FormatInt(turn, 10), Role: role, Text: content, Images: images, Timestamp: event.Time}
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
	row.PendingApprovals = len(pending)
	row.Usage = usage.Result()
	return row, nil
}

// SessionIndex is a cheap stamp for one native journal. It does not parse history.
type SessionIndex struct {
	ID, File string
	Size     int64
	Updated  time.Time
	Busy     bool
}

func (c Config) Sessions(ctx context.Context, project string, only string, created []string) ([]Session, error) {
	if only != "" {
		row, err := c.ReadSession(ctx, project, only, created, true)
		if err != nil {
			return nil, err
		}
		return []Session{row}, nil
	}
	workspace, err := c.Workspace(project)
	if err != nil {
		return nil, err
	}
	indexes, err := c.SessionIndexes(ctx, project, created)
	if err != nil {
		return nil, err
	}
	logs := map[string]Session{}
	for _, index := range indexes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		row, err := readSession(index.File, project, func(id string) bool {
			return sessionMember(workspace, created, id)
		}, false)
		if err != nil {
			continue
		}
		if prior, found := logs[row.ID]; !found || prior.Updated.Before(row.Updated) {
			logs[row.ID] = row
		}
	}
	result := make([]Session, 0, len(logs))
	for _, row := range logs {
		result = append(result, row)
	}
	return result, nil
}

func (c Config) SessionIndexes(ctx context.Context, project string, created []string) ([]SessionIndex, error) {
	workspace, err := c.Workspace(project)
	if err != nil {
		return nil, err
	}
	root, err := c.sessionRoot()
	if err != nil {
		return nil, err
	}
	paths, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	found := map[string]SessionIndex{}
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
			id, err := journalID(name)
			if err != nil || !sessionMember(workspace, created, id) {
				continue
			}
			info, err := os.Lstat(name)
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			index := SessionIndex{ID: id, File: name, Size: info.Size(), Updated: info.ModTime(), Busy: journalBusy(name)}
			if prior, ok := found[index.ID]; !ok || prior.Updated.Before(index.Updated) {
				found[index.ID] = index
			}
		}
	}
	result := make([]SessionIndex, 0, len(found))
	for _, index := range found {
		result = append(result, index)
	}
	return result, nil
}

func (c Config) ReadSession(ctx context.Context, project, id string, created []string, history bool) (Session, error) {
	if err := ctx.Err(); err != nil {
		return Session{}, err
	}
	workspace, err := c.Workspace(project)
	if err != nil {
		return Session{}, err
	}
	if !sessionMember(workspace, created, id) {
		return Session{}, ErrMembership
	}
	indexes, err := c.SessionIndexes(ctx, project, created)
	if err != nil {
		return Session{}, err
	}
	var chosen SessionIndex
	for _, index := range indexes {
		if index.ID == id {
			chosen = index
			break
		}
	}
	if chosen.File == "" {
		return Session{}, ErrMembership
	}
	return readSession(chosen.File, project, func(got string) bool { return got == id }, history)
}

func (c Config) sessionRoot() (string, error) {
	home := c.Home
	if home == "" {
		home = Home()
	}
	root := filepath.Join(home, "sessions")
	if _, err := os.Lstat(filepath.Join(root, ".segments", "sessions.sqlite")); !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("%w: unsupported DSH session storage", ErrUnavailable)
	}
	return root, nil
}

func sessionMember(workspace Project, created []string, id string) bool {
	return IDValid(id) && !workspace.Archived[id] && (workspace.SessionIDs[id] || slices.Contains(created, id))
}

func journalID(path string) (string, error) {
	f, err := nativeFile(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() > maxJournal {
		return "", errors.New("invalid DSH session snapshot")
	}
	var reader io.Reader = io.LimitReader(f, info.Size())
	if strings.HasSuffix(path, ".zstd") {
		decoder, err := zstd.NewReader(reader, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(64<<20))
		if err != nil {
			return "", err
		}
		defer decoder.Close()
		reader = decoder
	}
	lines := bufio.NewScanner(io.LimitReader(reader, 1<<20))
	lines.Buffer(make([]byte, 8192), 1<<20)
	var header struct{ Type, ID, Origin string }
	if !lines.Scan() || json.Unmarshal(lines.Bytes(), &header) != nil || header.Type != "session" || !IDValid(header.ID) || header.Origin == "subagent" {
		return "", errors.New("invalid DSH session header")
	}
	return header.ID, nil
}
