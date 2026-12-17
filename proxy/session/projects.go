package session

import (
	"cmp"
	"context"
	"errors"
	"os"
	"slices"
	"time"

	"github.com/icocoding/agentmate/proxy/codex"
	"github.com/icocoding/agentmate/proxy/dsh"
)

// RefreshDesktopProjects is called under the same serialization as Dispatch.
// A failed refresh drops dynamic entries instead of retaining stale grants.
func (e *Engine) RefreshDesktopProjects(ctx context.Context) error {
	if time.Since(e.projectCheck) < 2*time.Second {
		return e.projectError
	}
	e.projectCheck = time.Now()
	e.refreshDSHProjects()
	e.projects = make([]Project, 0, len(e.configured)+len(e.dshProjects))
	for _, project := range e.configured {
		if project.Host != "dsh" {
			e.projects = append(e.projects, project)
		}
	}
	if e.dshEnabled {
		e.projects = append(e.projects, e.dshProjects...)
	}
	if e.catalog != nil {
		for _, project := range e.catalog.Workspaces {
			if _, exists := e.project(project.ID); !exists {
				e.projects = append(e.projects, project)
			}
		}
	}
	if e.host.Config.URL == "" {
		return nil
	}
	query, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	native, err := codex.DesktopProjects(query, e.host.Call)
	e.projectError = err
	if err != nil {
		return err
	}
	sections := codex.DesktopProjectSections(native)
	for _, row := range native {
		id := row.ProxyID()
		if _, exists := e.project(id); exists {
			continue
		}
		e.projects = append(e.projects, Project{ID: id, Host: "codex", Label: row.Label, Path: row.Roots[0], Section: sections[row.ID], Native: row})
	}
	return nil
}

func (e *Engine) refreshDSHProjects() {
	native, err := dsh.Workspaces(e.dsh.DataHome())
	e.dshProjects = nil
	e.dshProjectError = err
	if err != nil {
		return
	}
	for _, item := range native {
		if i := slices.IndexFunc(e.configured, func(p Project) bool { return p.Host == "dsh" && p.Path == item.Path }); i >= 0 {
			project := e.configured[i]
			project.Label = item.Title
			e.dshProjects = append(e.dshProjects, project)
			continue
		}
		e.dshProjects = append(e.dshProjects, Project{
			Host: "dsh", ID: dsh.WorkspaceProjectID(e.dsh.DataHome(), item.Path), Label: item.Title, Path: item.Path,
		})
	}
}

func (e *Engine) ProjectCatalog(host string) ([]Project, error) {
	if host == "dsh" {
		if errors.Is(e.dshProjectError, os.ErrNotExist) {
			return nil, nil
		}
		return slices.Clone(e.dshProjects), e.dshProjectError
	}
	var projects []Project
	for _, project := range e.projects {
		if project.Host != "dsh" {
			projects = append(projects, project)
		}
	}
	slices.SortFunc(projects, func(left, right Project) int {
		if order := cmp.Compare(left.Section, right.Section); order != 0 {
			return order
		}
		if order := cmp.Compare(left.Label, right.Label); order != 0 {
			return order
		}
		return cmp.Compare(left.ID, right.ID)
	})
	return projects, e.projectError
}

// SetDSHEnabled changes access to the local Desktop roster for future
// requests. Running host work retains its original ACP session configuration.
func (e *Engine) SetDSHEnabled(enabled bool) {
	e.dshEnabled = enabled
	e.projects = slices.DeleteFunc(slices.Clone(e.projects), func(project Project) bool { return project.Host == "dsh" })
	if enabled {
		e.refreshDSHProjects()
		e.projects = append(e.projects, e.dshProjects...)
	}
}
