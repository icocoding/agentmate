package codex

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const DesktopProjectPrefix = "codex-"

var nativeProjectID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,96}$`)

type DesktopProject struct {
	ID     string
	Label  string
	Roots  []string
	Remote bool
	Legacy bool

	// Older local conversations can lack a project ID. Their exact directory
	// supplies membership through the project's primary root, or its sole root.
	unassignedRoots []string
}

func (p DesktopProject) ProxyID() string { return DesktopProjectPrefix + p.ID }

// DesktopProjects uses the attached App Server's project catalog. The
// catalog can include empty projects and does not depend on thread history.
func DesktopProjects(ctx context.Context, call Call) ([]DesktopProject, error) {
	projects, err := listProjects(ctx, call, false)
	if err != nil {
		return nil, err
	}
	candidates := make(map[string][]int)
	for i := range projects {
		seen := make(map[string]bool)
		for _, root := range projects[i].Roots {
			if !seen[root] {
				seen[root] = true
				candidates[root] = append(candidates[root], i)
			}
		}
	}
	// Desktop lists a project's own directory first. An aggregate project can
	// also include another project's directory as a secondary root, so a shared
	// root belongs to its primary projects. If there is no primary owner, keep
	// the older conservative rule and use a root only when exactly one project
	// declares it.
	owners := make(map[string]map[int]bool)
	for root, ownersForRoot := range candidates {
		selected := ownersForRoot
		if len(ownersForRoot) > 1 {
			selected = nil
			for _, i := range ownersForRoot {
				if len(projects[i].Roots) > 0 && projects[i].Roots[0] == root {
					selected = append(selected, i)
				}
			}
		}
		if len(selected) > 0 {
			owners[root] = make(map[int]bool, len(selected))
			for _, i := range selected {
				owners[root][i] = true
			}
		}
	}
	for i := range projects {
		project := &projects[i]
		seen := make(map[string]bool)
		for _, root := range project.Roots {
			if !seen[root] && owners[root][i] {
				seen[root] = true
				project.unassignedRoots = append(project.unassignedRoots, root)
			}
		}
	}
	return projects, nil
}

func RemoteProjects(ctx context.Context, call Call) ([]DesktopProject, error) {
	projects, err := listProjects(ctx, call, true)
	if !Unsupported(err) {
		return projects, err
	}
	// Older CLI hosts group existing conversations by their working directory.
	params := map[string]any{"limit": 100, "sortKey": "updated_at", "modelProviders": []string{}, "useStateDbOnly": true}
	seen, cursors := map[string]bool{}, map[string]bool{}
	for range 100 {
		var page ThreadPage
		if err := call(ctx, "thread/list", params, &page); err != nil {
			return nil, err
		}
		for _, thread := range page.Data {
			root := remoteProjectDirectory(thread.CWD)
			if root != "" && !seen[root] {
				seen[root] = true
				sum := sha256.Sum256([]byte(root))
				projects = append(projects, DesktopProject{
					ID: hex.EncodeToString(sum[:]), Label: path.Base(strings.ReplaceAll(root, "\\", "/")), Roots: []string{root}, Remote: true, Legacy: true,
				})
			}
		}
		if page.Next == "" {
			return projects, nil
		}
		if cursors[page.Next] {
			break
		}
		cursors[page.Next] = true
		params["cursor"] = page.Next
	}
	return nil, errors.New("invalid CLI project pagination")
}

func listProjects(ctx context.Context, call Call, remote bool) ([]DesktopProject, error) {
	params := map[string]any{"limit": 100, "sortKey": "position"}
	ids, cursors := map[string]bool{}, map[string]bool{}
	var projects []DesktopProject
	for range 100 {
		var page struct {
			Data []struct {
				ID, Name string
				Roots    []struct{ Path string }
			}
			Next string `json:"nextCursor"`
		}
		if err := call(ctx, "project/list", params, &page); err != nil {
			return nil, err
		}
		if page.Data == nil {
			return nil, errors.New("invalid Codex project list")
		}
		for _, row := range page.Data {
			label := strings.TrimSpace(row.Name)
			if !nativeProjectID.MatchString(row.ID) || ids[row.ID] || label == "" || len(label) > 256 {
				continue
			}
			project := DesktopProject{ID: row.ID, Label: label, Remote: remote}
			for _, root := range row.Roots {
				if dir := project.directory(root.Path); dir != "" {
					project.Roots = append(project.Roots, dir)
				}
			}
			if len(project.Roots) != 0 {
				ids[row.ID] = true
				projects = append(projects, project)
			}
		}
		if page.Next == "" {
			return projects, nil
		}
		if cursors[page.Next] {
			break
		}
		cursors[page.Next] = true
		params["cursor"] = page.Next
	}
	return nil, errors.New("invalid Codex project pagination")
}

func localProjectDirectory(path string) string {
	if !filepath.IsAbs(path) {
		return ""
	}
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	if info, err := os.Stat(canonical); err == nil && info.IsDir() {
		return canonical
	}
	return ""
}

func remoteProjectDirectory(value string) string {
	if len(value) > 4096 || strings.ContainsAny(value, "\r\n\x00") {
		return ""
	}
	if strings.HasPrefix(value, "/") {
		return value
	}
	if len(value) > 3 && strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz", rune(value[0])) &&
		value[1] == ':' && (value[2] == '\\' || value[2] == '/') {
		return value
	}
	return ""
}

func (p DesktopProject) directory(value string) string {
	if p.Remote {
		return remoteProjectDirectory(value)
	}
	return localProjectDirectory(value)
}

func (p DesktopProject) StartProjectID() string {
	if p.Legacy {
		return ""
	}
	return p.ID
}

func (p DesktopProject) ContainsThread(thread Thread) bool {
	if p.ID == "" || thread.Ephemeral || thread.Parent != "" || thread.AttachedTo != "" {
		return false
	}
	if !p.Legacy && thread.ProjectID != p.ID {
		return thread.ProjectID == "" && len(p.unassignedRoots) > 0 &&
			slices.Contains(p.unassignedRoots, p.directory(thread.CWD))
	}
	dir := p.directory(thread.CWD)
	if dir == "" {
		return false
	}
	if !p.Remote {
		return p.containingLocalRoot(dir) != ""
	}
	for _, root := range p.Roots {
		base := path.Clean(strings.ReplaceAll(root, "\\", "/"))
		current := path.Clean(strings.ReplaceAll(dir, "\\", "/"))
		if current == base || (!p.Legacy && strings.HasPrefix(current, strings.TrimRight(base, "/")+"/")) {
			return true
		}
	}
	return false
}

func (p DesktopProject) containingLocalRoot(directory string) string {
	var selected string
	for _, root := range p.Roots {
		relative, err := filepath.Rel(root, directory)
		if err == nil && relative != ".." &&
			!strings.HasPrefix(relative, ".."+string(filepath.Separator)) && len(root) > len(selected) {
			selected = root
		}
	}
	return selected
}

// LocalFilesRoot picks the most specific catalog root for an authorized
// conversation. A root replaced since discovery is unavailable until refresh.
func (p DesktopProject) LocalFilesRoot(thread Thread) string {
	if p.Remote || !p.ContainsThread(thread) {
		return ""
	}
	directory := localProjectDirectory(thread.CWD)
	if directory == "" {
		return ""
	}
	root := p.containingLocalRoot(directory)
	if root != "" && localProjectDirectory(root) == root {
		return root
	}
	return ""
}

// CanOpenThread rechecks the account-scoped roster for unassigned local
// conversations because thread/read by itself does not scope by account.
func (p DesktopProject) CanOpenThread(ctx context.Context, call Call, thread Thread) (bool, error) {
	if !p.ContainsThread(thread) {
		return false, nil
	}
	if p.Legacy || thread.ProjectID != "" {
		return true, nil
	}
	var page ThreadPage
	params := projectThreadQuery()
	params["cwd"] = thread.CWD
	params["includedThreadIds"] = []string{thread.ID}
	params["limit"] = 1
	if err := call(ctx, "thread/list", params, &page); err != nil {
		return false, err
	}
	return slices.ContainsFunc(page.Data, func(listed Thread) bool {
		return listed.ID == thread.ID && p.ContainsThread(listed)
	}), nil
}

func projectThreadQuery() map[string]any {
	return map[string]any{"limit": 100, "archived": false, "currentAccountOnly": true, "useStateDbOnly": true}
}

func (p DesktopProject) Threads(ctx context.Context, call Call) ([]Thread, error) {
	params := projectThreadQuery()
	if p.Legacy {
		params["cwd"] = p.Roots[0]
	} else {
		params["projectId"] = p.ID
	}
	seen := map[string]bool{}
	threads, err := p.readThreads(ctx, call, params, seen)
	if err != nil {
		return nil, err
	}
	for _, root := range p.unassignedRoots {
		params := projectThreadQuery()
		params["cwd"] = root
		older, err := p.readThreads(ctx, call, params, seen)
		if err != nil {
			return nil, err
		}
		threads = append(threads, older...)
	}
	return threads, nil
}

func (p DesktopProject) readThreads(ctx context.Context, call Call, params map[string]any, seen map[string]bool) ([]Thread, error) {
	cursors := map[string]bool{}
	var threads []Thread
	for range 100 {
		var page ThreadPage
		if err := call(ctx, "thread/list", params, &page); err != nil {
			return nil, err
		}
		for _, thread := range page.WithReadState() {
			if thread.ID != "" && len(thread.ID) <= 256 && !seen[thread.ID] && p.ContainsThread(thread) {
				threads = append(threads, thread)
				seen[thread.ID] = true
			}
		}
		if page.Next == "" {
			return threads, nil
		}
		if cursors[page.Next] {
			break
		}
		cursors[page.Next] = true
		params["cursor"] = page.Next
	}
	return nil, errors.New("invalid Codex thread pagination")
}
