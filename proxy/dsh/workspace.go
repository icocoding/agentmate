// Package dsh connects directly to a local DeepSeek Harness installation.
package dsh

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

func ValidWorkspaceLabel(s string) bool {
	return s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= 160 && !strings.ContainsFunc(s, unicode.IsControl) && !filepath.IsAbs(s)
}

// Home resolves the local DSH data directory.
func Home() string {
	home := os.Getenv("DSH_HOME")
	if home == "" {
		base, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		home = filepath.Join(base, ".dsh")
	}
	return home
}

func WorkspaceProjectID(scope, path string) string {
	sum := sha256.Sum256([]byte(scope + "\x00" + path))
	return "harness-" + hex.EncodeToString(sum[:])
}

type Project struct {
	ID, Title, Path string
	CanCreate       bool
	SessionIDs      map[string]bool
	Archived        map[string]bool
}

func CanonicalWorkspace(path string) (string, bool) {
	valid := func(s string) bool {
		return filepath.IsAbs(s) && len(s) <= 4096 && utf8.ValidString(s) && !strings.ContainsFunc(s, unicode.IsControl)
	}
	if !valid(path) {
		return "", false
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil || !valid(real) {
		return "", false
	}
	info, err := os.Stat(real)
	return real, err == nil && info.IsDir()
}

// Workspaces reads the native roster and omits archived sessions.
func Workspaces(home string) ([]Project, error) {
	if !filepath.IsAbs(home) {
		return nil, errors.New("invalid DSH home")
	}
	path := filepath.Join(home, "storages", "workspace.json")
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	const maxIndex = 8 << 20
	if !info.Mode().IsRegular() || info.Size() > maxIndex {
		return nil, errors.New("invalid workspace index")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxIndex+1))
	if err != nil {
		return nil, err
	}
	var index struct {
		Unit struct {
			Name    string
			Version int
		}
		Global struct {
			WorkspaceIDs       []string
			ArchivedSessionIDs []string
		}
		Tables struct {
			Workspaces map[string]struct {
				Path, Title string
				SessionIDs  []string
			}
		}
	}
	if len(data) > maxIndex || json.Unmarshal(data, &index) != nil || index.Unit.Name != "workspace" || index.Unit.Version != 2 || index.Global.WorkspaceIDs == nil || index.Tables.Workspaces == nil {
		return nil, errors.New("unsupported DSH workspace index")
	}
	seen := map[string]bool{}
	archived := map[string]bool{}
	for _, id := range index.Global.ArchivedSessionIDs {
		archived[id] = true
	}
	var result []Project
	for _, id := range index.Global.WorkspaceIDs {
		project, ok := index.Tables.Workspaces[id]
		if !ok {
			continue
		}
		path, ok := CanonicalWorkspace(project.Path)
		if !ok || seen[path] {
			continue
		}
		title := strings.TrimSpace(project.Title)
		if !ValidWorkspaceLabel(title) {
			title = filepath.Base(path)
		}
		if !ValidWorkspaceLabel(title) {
			continue
		}
		seen[path] = true
		item := Project{Path: path, CanCreate: true, Archived: archived}
		item.Title = title
		item.SessionIDs = make(map[string]bool)
		for _, sessionID := range project.SessionIDs {
			if sessionID != "" && !archived[sessionID] {
				item.SessionIDs[sessionID] = true
			}
		}
		result = append(result, item)
	}
	return result, nil
}
