package codex

import (
	"bufio"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type FileChange struct {
	Path string `json:"path"`
	Diff string `json:"diff"`
	Kind struct {
		Type string `json:"type"`
	} `json:"kind"`
}

type TimelineActivity struct {
	Kind     string `json:"kind"`
	Status   string `json:"status"`
	Duration *int64 `json:"duration_ms,omitempty"`
	Preview  string `json:"command_preview,omitempty"`
	Details  bool   `json:"details,omitempty"`
}

type TimelineFile struct {
	Path    string `json:"path"`
	Kind    string `json:"kind"`
	Added   *int   `json:"added,omitempty"`
	Deleted *int   `json:"deleted,omitempty"`
}

type TimelineFileChange struct {
	Status  string         `json:"status"`
	Total   int            `json:"total"`
	Files   []TimelineFile `json:"files"`
	Created int            `json:"created,omitempty"`
	Removed int            `json:"removed,omitempty"`
}

func SettledActivity(status string) bool {
	switch status {
	case "completed", "failed", "declined":
		return true
	default:
		return false
	}
}

// A desktop snapshot can include timings without a public reasoning summary.
// Never substitute content or claim a completion before an end is observed.
func (item Item) Timeline(summary bool, started, completed *int64) *TimelineActivity {
	if item.Type != "reasoning" {
		return item.Activity(summary)
	}
	if item.Status == "inProgress" || (started != nil && completed == nil && item.Status == "") {
		return nil
	}
	preview := item.SummaryPreview()
	duration := item.Duration
	if duration != nil && *duration < 0 {
		duration = nil
	}
	if started != nil && completed != nil && *started >= 0 && *completed >= *started {
		ms := *completed - *started
		duration = &ms
	}
	if preview == "" && duration == nil && completed == nil {
		return nil
	}
	status := item.Status
	if status == "" {
		status = "completed"
	}
	return &TimelineActivity{Kind: "reasoning", Status: status, Preview: preview, Duration: duration}
}

func (item Item) Activity(summary bool) *TimelineActivity {
	kind, status := "tool", item.Status
	switch item.Type {
	case "webSearch":
		kind, status = "web_search", "completed"
	case "imageView":
		kind, status = "image_view", "completed"
	case "commandExecution":
		kind = "command"
		// A compound command is only a read when every parsed action is read-only.
		if len(item.Actions) > 0 {
			kind = "read"
			for _, action := range item.Actions {
				if action.Type != "read" && action.Type != "listFiles" && action.Type != "search" {
					kind = "command"
					break
				}
			}
		}
	}
	if !SettledActivity(status) {
		return nil
	}
	if summary {
		return &TimelineActivity{Kind: kind, Status: status}
	}
	duration := item.Duration
	if duration != nil && *duration < 0 {
		duration = nil
	}
	activity := &TimelineActivity{Kind: kind, Status: status, Duration: duration}
	if item.Type == "commandExecution" {
		activity.Preview = CommandDisplayPreview(item.Command)
		activity.Details = item.Command != "" || item.Output != ""
	}
	return activity
}

var commandPreludeAssignment = regexp.MustCompile(`^(?:export )?[A-Za-z_][A-Za-z0-9_]*=(?:[^\s;]+|"[^"]*"|'[^']*')$`)

func CommandDisplayPreview(command string) string {
	command = strings.TrimSpace(command)
	for _, shell := range []string{"/bin/zsh -lc ", "/bin/bash -lc ", "/bin/sh -c ", "zsh -lc ", "bash -lc ", "sh -c "} {
		if inner, ok := strings.CutPrefix(command, shell); ok && len(inner) >= 2 &&
			(inner[0] == '\'' || inner[0] == '"') {
			command = strings.TrimSuffix(inner[1:], inner[:1])
			break
		}
	}
	first, _, _ := strings.Cut(command, "\n")
	for _, line := range strings.Split(command, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") && line != "set -e" && line != "set -o pipefail" && line != "umask 077" &&
			!commandPreludeAssignment.MatchString(line) {
			return FitJSONString(line, 230)
		}
	}
	return FitJSONString(strings.TrimSpace(first), 230)
}

var terminalEscape = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\))`)

func (item Item) ChangedFiles(cwd string, summary bool) *TimelineFileChange {
	if !SettledActivity(item.Status) || len(item.Changes) == 0 {
		return nil
	}
	const maxFiles = 16
	result := &TimelineFileChange{
		Status: item.Status,
		Total:  len(item.Changes),
	}
	for _, change := range item.Changes {
		switch change.Kind.Type {
		case "add":
			result.Created++
		case "delete":
			result.Removed++
		}
	}
	if summary {
		return result
	}
	result.Files = make([]TimelineFile, 0, min(len(item.Changes), maxFiles))
	for _, change := range item.Changes {
		path := timelinePath(cwd, change.Path)
		if path == "" {
			continue
		}
		kind := change.Kind.Type
		if kind != "add" && kind != "delete" {
			kind = "update"
		}
		added, deleted := diffLineCounts(change.Diff, kind)
		result.Files = append(result.Files, TimelineFile{
			Path: path, Kind: kind, Added: added, Deleted: deleted,
		})
		if len(result.Files) == maxFiles {
			break
		}
	}
	return result
}

func timelinePath(cwd, path string) string {
	if path == "" || strings.ContainsFunc(path, unicode.IsControl) {
		return ""
	}
	path = filepath.Clean(path)
	if filepath.IsAbs(path) && filepath.IsAbs(cwd) {
		if rel, err := filepath.Rel(cwd, path); err == nil && rel != "." && filepath.IsLocal(rel) {
			path = rel
		}
	}
	if !filepath.IsLocal(path) {
		path = filepath.Base(path)
	}
	return FitJSONString(path, 128)
}

func diffLineCounts(diff, kind string) (*int, *int) {
	if len(diff) == 0 || len(diff) > 512*1024 {
		return nil, nil
	}
	added, deleted := 0, 0
	hunk := false
	scanner := bufio.NewScanner(strings.NewReader(diff))
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "@@ ") && strings.Contains(line[3:], " @@"):
			hunk = true
		case strings.HasPrefix(line, "diff --git "):
			hunk = false
		case hunk && strings.HasPrefix(line, "+"):
			added++
		case hunk && strings.HasPrefix(line, "-"):
			deleted++
		}
	}
	if scanner.Err() != nil {
		return nil, nil
	}
	// Codex represents adds and deletes with their raw file contents.
	if !hunk && !strings.Contains(diff, "\n@@ ") &&
		!strings.HasPrefix(diff, "diff --git ") && !strings.ContainsRune(diff, '\x00') {
		lines := strings.Count(strings.TrimSuffix(diff, "\n"), "\n") + 1
		switch kind {
		case "add":
			return &lines, &deleted
		case "delete":
			return &added, &lines
		}
	}
	if !hunk && added == 0 && deleted == 0 {
		return nil, nil
	}
	return &added, &deleted
}

// FitJSONString returns a UTF-8 prefix that fits the JSON string byte budget.
func FitJSONString(text string, budget int) string {
	if budget <= 2 {
		return ""
	}
	n := min(budget, len(text))
	for n < len(text) && n > 0 && !utf8.RuneStart(text[n]) {
		n--
	}
	for n > 0 {
		encoded, _ := json.Marshal(text[:n])
		if len(encoded) <= budget {
			return text[:n]
		}
		n = n * (budget - 2) / (len(encoded) - 2)
		for n > 0 && !utf8.RuneStart(text[n]) {
			n--
		}
	}
	return ""
}

// DisplayOutput strips terminal escapes and normalizes line endings for previews.
func DisplayOutput(output string) string {
	output = terminalEscape.ReplaceAllString(output, "")
	return strings.ReplaceAll(strings.ReplaceAll(output, "\r\n", "\n"), "\r", "\n")
}
