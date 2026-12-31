package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/icocoding/agentmate/proxy/codex"
	"github.com/icocoding/agentmate/proxy/dsh"
	"github.com/icocoding/agentmate/proxy/fileexport"
	"github.com/icocoding/agentmate/proxy/localstate"
)

var projectID = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,100}$`)
var requestID = regexp.MustCompile(`^[0-9a-f]{32}$`)

const ConfigMaxBytes = 128 << 10

type Project struct {
	ExtensionReadOnly bool                 `json:"-"`
	SourceID          string               `json:"-"`
	Native            codex.DesktopProject `json:"-"`
	Host              string               `json:"host,omitempty"`
	DesktopSyncSince  *time.Time           `json:"desktop_sync_since,omitempty"`
	ID                string               `json:"id"`
	Label             string               `json:"label"`
	Path              string               `json:"path"`
	Section           string               `json:"section"`
	NoCreate          bool                 `json:"disable_create"`
}

type ThreadGrant struct {
	ID      string `json:"id"`
	Project string `json:"project_id"`
	Read    bool   `json:"read"`
	Send    bool   `json:"send"`
}

type Grant struct {
	Read   bool `json:"read"`
	Send   bool `json:"send"`
	Create bool `json:"create"`
}

type Config struct {
	DSH         dsh.Config         `json:"dsh_desktop,omitempty"`
	Host        codex.HostConfig   `json:"app_server"`
	Projects    []Project          `json:"workspaces"`
	Threads     []ThreadGrant      `json:"threads"`
	RemoteFiles []fileexport.Grant `json:"remote_files,omitempty"`
}

func LoadConfig(path string) (Config, error) {
	data, err := localstate.Read(path, ConfigMaxBytes)
	if err != nil {
		return Config{}, err
	}
	return DecodeConfig(data)
}

func DecodeConfig(data []byte) (Config, error) {
	var c Config
	// Older read-only configurations can contain unrelated optional fields.
	if err := json.Unmarshal(data, &c); err != nil {
		return c, err
	}
	if c.DSH.Home != "" && !filepath.IsAbs(c.DSH.Home) || c.DSH.App != "" && !filepath.IsAbs(c.DSH.App) {
		return c, errors.New("DSH Desktop paths must be absolute")
	}
	for _, export := range c.RemoteFiles {
		if err := export.Validate(); err != nil {
			return c, err
		}
	}
	projects := map[string]bool{}
	dshProjects := map[string]bool{}
	dshPaths := map[string]bool{}
	for i, p := range c.Projects {
		if !projectID.MatchString(p.ID) || projects[p.ID] || strings.TrimSpace(p.Label) == "" || len(p.Label) > 256 {
			return c, errors.New("projects require a unique ID and label")
		}
		canonical, err := canonicalDirectory(p.Path)
		if err != nil {
			return c, fmt.Errorf("invalid project %s: %w", p.ID, err)
		}
		if p.DesktopSyncSince != nil && p.DesktopSyncSince.Unix() <= 0 {
			return c, errors.New("desktop_sync_since must be after the Unix epoch")
		}
		if p.Host != "" && p.Host != "codex" && p.Host != "dsh" {
			return c, errors.New("unknown project host")
		}
		if p.Host == "dsh" {
			if p.DesktopSyncSince != nil {
				return c, errors.New("DSH uses its own workspace index")
			}
			if dshPaths[canonical] {
				return c, errors.New("DSH project directory is already listed")
			}
			dshPaths[canonical] = true
			dshProjects[p.ID] = true
		}
		c.Projects[i].Path = canonical
		projects[p.ID] = true
	}
	threads := map[string]bool{}
	for _, t := range c.Threads {
		if dshProjects[t.Project] || strings.HasPrefix(t.ID, dshPrefix) || t.ID == "" || len(t.ID) > 256 || threads[t.ID] || (t.Send && !t.Read) || (t.Project != "" && !projects[t.Project]) {
			return c, errors.New("invalid thread grant")
		}
		threads[t.ID] = true
	}
	needsCodex := len(c.Threads) != 0 || c.Host.URL != "" || c.Host.TokenFile != ""
	for _, project := range c.Projects {
		needsCodex = needsCodex || project.Host != "dsh"
	}
	if needsCodex {
		if err := c.Host.Validate(); err != nil {
			return c, err
		}
	}
	return c, nil
}

func canonicalDirectory(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("project path must be absolute")
	}
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("project path must be a directory")
	}
	return path, nil
}
