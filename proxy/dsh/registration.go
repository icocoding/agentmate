package dsh

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/icocoding/agentmate/proxy/localstate"
)

//go:embed session-links.mjs
var desktopLinksPlugin []byte

const desktopLinksEntry = "agma-desktop-session-links"

func InstallRegistration(home string) error {
	if !filepath.IsAbs(home) {
		return errors.New("invalid DSH home")
	}
	resolved, err := filepath.EvalSymlinks(home)
	if err != nil {
		return err
	}
	profile := filepath.Join(resolved, "profiles", "desktop")
	patchPath := filepath.Join(profile, "cordis.patch.yml")
	original, err := localstate.Read(patchPath, 1<<20)
	if err != nil {
		return fmt.Errorf("open DSH Desktop profile: %w", err)
	}

	queue, err := localstate.Open(filepath.Join(resolved, "agma-session-links"))
	if err != nil {
		return err
	}
	defer queue.Close()
	pluginPath := filepath.Join(queue.Path, "session-links.mjs")
	pluginURL := (&url.URL{Scheme: "file", Path: pluginPath}).String()
	quoted, _ := json.Marshal(pluginURL)
	entry := fmt.Sprintf("- insert:\n    - id: %s\n      name: %s\n", desktopLinksEntry, quoted)
	patch := string(original)
	if strings.Contains(patch, desktopLinksEntry) && !strings.Contains(patch, entry) {
		return errors.New("Desktop already has a different registration plugin entry")
	}
	if !strings.Contains(patch, entry) {
		first := firstYAMLContent(patch)
		if first != "" && !strings.HasPrefix(first, "- ") || strings.HasSuffix(strings.TrimSpace(patch), "\n...") {
			return errors.New("DSH Desktop profile is not a recognized YAML patch list")
		}
	}

	previous, err := localstate.Read(pluginPath, 1<<20)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if !bytes.Equal(previous, desktopLinksPlugin) {
		if err := WriteDesktopLinkFile(pluginPath, desktopLinksPlugin, previous); err != nil {
			return err
		}
	}
	if !strings.Contains(patch, entry) {
		if err := BackupDesktopPatch(queue.Path, "desktop-profile.before-agma.yml", original); err != nil {
			return err
		}
		updated := append(bytes.Clone(original), []byte("\n# Agma project sessions\n"+entry)...)
		if err := WriteDesktopLinkFile(patchPath, updated, original); err != nil {
			return err
		}
	}
	return queue.Save("installed.json", struct {
		Version int `json:"version"`
	}{1})
}

func firstYAMLContent(patch string) string {
	for _, line := range strings.Split(patch, "\n") {
		start := strings.TrimSpace(line)
		if start != "" && start != "---" && !strings.HasPrefix(start, "#") {
			return start
		}
	}
	return ""
}

func BackupDesktopPatch(queue, name string, original []byte) error {
	path := filepath.Join(queue, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(original); err != nil {
		return err
	}
	return f.Sync()
}

func WriteDesktopLinkFile(path string, data, expected []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".agma-session-links-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	current, err := localstate.Read(path, 1<<20)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if !bytes.Equal(current, expected) {
		return errors.New("DSH Desktop configuration changed during installation")
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

var registrationID = regexp.MustCompile(`^[a-f0-9]{32}$`)

type sessionRegistration struct {
	ID  string `json:"id"`
	CWD string `json:"cwd"`
}

func (c Config) Registration() (*localstate.Dir, error) {
	home := c.DataHome()
	if !filepath.IsAbs(home) {
		return nil, ErrRegistration
	}
	dir := filepath.Join(home, "agma-session-links")
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, ErrRegistration
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) {
		return nil, ErrRegistration
	}
	for _, marker := range []string{"ready.json", "installed.json"} {
		raw, err := localstate.Read(filepath.Join(dir, marker), 256)
		var record struct{ Version int }
		if err == nil && json.Unmarshal(raw, &record) == nil && record.Version == 1 {
			return &localstate.Dir{Path: dir}, nil
		}
	}
	return nil, ErrRegistration
}

func (c Config) RegisterSession(request, id, cwd string) error {
	if !registrationID.MatchString(request) || !IDValid(id) {
		return ErrRegistration
	}
	if _, err := c.Workspace(cwd); err != nil {
		return err
	}
	dir, err := c.Registration()
	if err != nil {
		return err
	}
	return dir.Save(request+".json", sessionRegistration{ID: id, CWD: cwd})
}

func (c Config) PendingRegistration(request, id, cwd string) bool {
	if !registrationID.MatchString(request) || !IDValid(id) {
		return false
	}
	dir, err := c.Registration()
	if err != nil {
		return false
	}
	raw, err := localstate.Read(filepath.Join(dir.Path, request+".json"), 8192)
	var row sessionRegistration
	return err == nil && json.Unmarshal(raw, &row) == nil && row.ID == id && row.CWD == cwd
}
