package session

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/icocoding/agentmate/projectinfo"
	"github.com/icocoding/agentmate/proxy/localstate"
)

const projectPreferencesFile = "lan-project-preferences.json"

type projectPreference struct {
	Create *bool            `json:"allow_create,omitempty"`
	Info   projectinfo.Info `json:"info"`
}

func (e *Engine) loadProjectPreferences() error {
	e.projectPreferences = map[string]projectPreference{}
	data, err := localstate.Read(filepath.Join(e.state.Path, projectPreferencesFile), 8<<20)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if json.Unmarshal(data, &e.projectPreferences) != nil || e.projectPreferences == nil {
		return errors.New("invalid LAN project preferences")
	}
	return nil
}

func (e *Engine) ProjectKey(p Project) string {
	source := e.host.Config.URL
	if p.Host == "dsh" {
		source = e.dsh.DataHome()
	}
	return Fingerprint([]byte(source + "\x00" + p.Host + "\x00" + p.ID + "\x00" + p.Path))
}

func (e *Engine) CanCreateProject(p Project) bool {
	if e.catalog != nil {
		if allowed := e.catalogProjectSettings(p).CanCreate; allowed != nil {
			return *allowed
		}
		return !p.NoCreate
	}
	if allowed := e.projectPreferences[e.ProjectKey(p)].Create; allowed != nil {
		return *allowed
	}
	return !p.NoCreate
}

func (e *Engine) ProjectInfo(p Project) projectinfo.Info {
	if e.catalog != nil {
		return e.catalogProjectSettings(p).Info
	}
	return e.projectPreferences[e.ProjectKey(p)].Info
}

func (e *Engine) ProjectLabel(p Project) string {
	if alias := e.ProjectInfo(p).Alias; alias != "" {
		return alias
	}
	return p.Label
}

// SaveProjectPreferences runs under the same lock as LAN request handling.
func (e *Engine) SaveProjectPreferences(project Project, allowed *bool, info *projectinfo.Info) error {
	key := e.ProjectKey(project)
	before, existed := e.projectPreferences[key]
	after := before
	if allowed != nil {
		after.Create = allowed
	}
	if info != nil {
		after.Info = *info
	}
	e.projectPreferences[key] = after
	if err := e.state.Save(projectPreferencesFile, e.projectPreferences); err != nil {
		if existed {
			e.projectPreferences[key] = before
		} else {
			delete(e.projectPreferences, key)
		}
		return err
	}
	return nil
}
