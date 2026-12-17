package codex

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	sidebarProjectPrefix = "codex:project:"
	maxSidebarStateBytes = 16 << 20
)

// DesktopProjectSections reads the desktop's local sidebar labels for the
// active owner. The App Server catalog remains the authority for project IDs.
func DesktopProjectSections(projects []DesktopProject) map[string]string {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		user, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		home = filepath.Join(user, ".codex")
	}
	file, err := os.Open(filepath.Join(home, ".codex-global-state.json"))
	if err != nil {
		return nil
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxSidebarStateBytes+1))
	if err != nil || len(data) > maxSidebarStateBytes {
		return nil
	}
	return desktopProjectSections(data, projects)
}

func desktopProjectSections(data []byte, projects []DesktopProject) map[string]string {
	var state map[string]json.RawMessage
	if json.Unmarshal(data, &state) != nil {
		return nil
	}
	var owner string
	if json.Unmarshal(state["electron-renderer-content-owner"], &owner) != nil || owner == "" {
		return nil
	}
	var sidebar struct {
		Partitions map[string]struct {
			Sections []struct {
				Name           string
				ItemKeys       []string
				HostSectionIDs map[string]string `json:"hostSectionIds"`
			}
		} `json:"sidebar-custom-sections-v3"`
	}
	if json.Unmarshal(state["electron-owner-atoms:"+owner], &sidebar) != nil {
		return nil
	}
	known := make(map[string]bool, len(projects))
	for _, project := range projects {
		known[project.ID] = true
	}
	var migrations map[string]map[string]string
	_ = json.Unmarshal(state["app-server-project-id-by-legacy-project-id-by-host"], &migrations)
	aliases := map[string]string{}
	for _, hostMappings := range migrations {
		for legacy, current := range hostMappings {
			if !known[current] {
				continue
			}
			if previous, exists := aliases[legacy]; !exists || previous == current {
				aliases[legacy] = current
			} else {
				aliases[legacy] = ""
			}
		}
	}
	groups := map[string]string{}
	for _, partition := range sidebar.Partitions {
		for _, section := range partition.Sections {
			name := strings.TrimSpace(section.Name)
			if name == "" || len(name) > 256 || (len(section.HostSectionIDs) != 0 && section.HostSectionIDs["local"] == "") {
				continue
			}
			for _, key := range section.ItemKeys {
				id, match := strings.CutPrefix(key, sidebarProjectPrefix)
				if !match {
					continue
				}
				if !known[id] {
					id = aliases[id]
				}
				if id == "" {
					continue
				}
				if previous, exists := groups[id]; !exists || previous == name {
					groups[id] = name
				} else {
					// A conflicting desktop snapshot cannot establish a group.
					groups[id] = ""
				}
			}
		}
	}
	return groups
}
