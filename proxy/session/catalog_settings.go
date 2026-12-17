package session

import (
	"slices"
	"time"

	"github.com/icocoding/agentmate/projectinfo"
	"github.com/icocoding/agentmate/proxy/connection"
)

// CatalogSettings supplies one current snapshot from an external local catalog.
// The protocol still discovers native projects and checks each device's grants.
type CatalogSettings struct {
	Connections map[string]connection.Profile
	Workspaces  []Project
	Codex       map[projectinfo.Key]ProjectSettings
	DSH         map[string]ProjectSettings // Canonical Desktop workspace path.
	DSHEnabled  bool
}

type ProjectSettings struct {
	CanCreate *bool
	Info      projectinfo.Info
}

// ApplyCatalog runs under the LAN service's request lock.
func (e *Engine) ApplyCatalog(settings CatalogSettings) {
	if e.catalog == nil || !slices.EqualFunc(e.catalog.Workspaces, settings.Workspaces, sameWorkspace) {
		e.projectCheck = time.Time{}
	}
	e.catalog = &settings
	if e.dshEnabled != settings.DSHEnabled {
		e.SetDSHEnabled(settings.DSHEnabled)
	}
}

func sameWorkspace(a, b Project) bool {
	return a.ID == b.ID && a.Path == b.Path && a.Label == b.Label &&
		a.NoCreate == b.NoCreate && a.Section == b.Section
}

func (e *Engine) catalogProjectSettings(project Project) ProjectSettings {
	if project.SourceID != "" {
		return ProjectSettings{}
	}
	if project.Host == "dsh" {
		return e.catalog.DSH[project.Path]
	}
	return e.catalog.Codex[projectinfo.Key{ID: project.ID, Path: project.Path}]
}
