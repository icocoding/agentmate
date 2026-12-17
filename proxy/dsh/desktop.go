package dsh

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var (
	ErrUnavailable  = errors.New("DSH Desktop is unavailable")
	ErrBusy         = errors.New("DSH Desktop already owns the session")
	ErrMembership   = errors.New("DSH project or session is no longer shared")
	ErrRegistration = errors.New("DSH Desktop session registration is not installed")
)

type Config struct {
	Disabled bool   `json:"disabled,omitempty"`
	App      string `json:"desktop_app,omitempty"`
	Home     string `json:"home,omitempty"`
}

type Desktop struct {
	App, Launcher, Version string
}

// Discover only inspects the signed application. It does not start the host.
func Discover(ctx context.Context, configured string) (Desktop, error) {
	if runtime.GOOS != "darwin" {
		return Desktop{}, ErrUnavailable
	}
	if configured != "" {
		return inspectDesktop(ctx, configured)
	}
	home, _ := os.UserHomeDir()
	for _, app := range []string{"/Applications/DeepSeek Harness.app", filepath.Join(home, "Applications", "DeepSeek Harness.app")} {
		if desktop, err := inspectDesktop(ctx, app); err == nil {
			return desktop, nil
		}
	}
	// A running app can outlive the Finder alias that originally pointed to it.
	probe, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	raw, err := exec.CommandContext(probe, "/usr/bin/lsappinfo", "info", "-only", "bundlepath", "com.deepseek.dsh").Output()
	if err != nil {
		return Desktop{}, ErrUnavailable
	}
	quotedPath, found := strings.CutPrefix(strings.TrimSpace(string(raw)), `"LSBundlePath"=`)
	path, err := strconv.Unquote(quotedPath)
	if !found || err != nil {
		return Desktop{}, ErrUnavailable
	}
	return inspectDesktop(ctx, path)
}

func inspectDesktop(ctx context.Context, app string) (Desktop, error) {
	if !filepath.IsAbs(app) || filepath.Ext(app) != ".app" {
		return Desktop{}, ErrUnavailable
	}
	info, err := os.Stat(app)
	if err != nil {
		return Desktop{}, ErrUnavailable
	}
	if info.Mode().IsRegular() {
		const resolve = `use framework "Foundation"
on run input
	set aliasURL to current application's NSURL's fileURLWithPath:(item 1 of input)
	set targetURL to current application's NSURL's URLByResolvingAliasFileAtURL:aliasURL options:768 |error|:(missing value)
	if targetURL is missing value then return ""
	return (targetURL's |path|()) as text
end run`
		probe, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		defer cancel()
		raw, err := exec.CommandContext(probe, "/usr/bin/osascript", "-e", resolve, app).Output()
		app = strings.TrimSuffix(string(raw), "\n")
		if err != nil || !filepath.IsAbs(app) || filepath.Ext(app) != ".app" {
			return Desktop{}, ErrUnavailable
		}
	}
	contents := filepath.Join(app, "Contents")
	launcher := filepath.Join(contents, "Resources", "runtime", "cli", "bin", "dsh")
	if !desktopFile(launcher, true) ||
		!desktopFile(filepath.Join(contents, "MacOS", "DeepSeek Harness"), true) ||
		!desktopFile(filepath.Join(contents, "Resources", "app.asar"), false) ||
		!VerifiedDesktop(ctx, app) {
		return Desktop{}, ErrUnavailable
	}
	raw, err := exec.CommandContext(ctx, "/usr/bin/plutil", "-extract", "CFBundleShortVersionString", "raw", filepath.Join(contents, "Info.plist")).Output()
	version := strings.TrimSpace(string(raw))
	if err != nil || len(version) == 0 || len(version) > 64 {
		return Desktop{}, ErrUnavailable
	}
	return Desktop{App: app, Launcher: launcher, Version: version}, nil
}

func desktopFile(path string, executable bool) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Size() > 0 && (!executable || info.Mode().Perm()&0111 != 0)
}

func VerifiedDesktop(ctx context.Context, app string) bool {
	const requirement = `anchor apple generic and identifier "com.deepseek.dsh" and certificate leaf[subject.OU] = "NAN929V4UM"`
	return exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "-R="+requirement, app).Run() == nil
}

func (c Config) DataHome() string {
	if c.Home != "" {
		return c.Home
	}
	return Home()
}

func (c Config) Workspace(project string) (Project, error) {
	projects, err := Workspaces(c.DataHome())
	if err != nil {
		return Project{}, err
	}
	for _, listed := range projects {
		if listed.Path == project {
			return listed, nil
		}
	}
	return Project{}, ErrMembership
}
