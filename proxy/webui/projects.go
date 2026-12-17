package webui

import (
	_ "embed"
	"html/template"
	"strings"

	"github.com/icocoding/agentmate/projectinfo"
)

//go:embed projects.css
var ProjectCSS string

//go:embed projects.js
var ProjectScript string

//go:embed projects.html
var projectTemplates string

const ProjectScriptPath = "/assets/local-projects.js"
const CodexProjectsDescription = "自动读取 Codex Desktop 的项目，同时显示本机 Proxy 配置的项目。"

type ProjectTab struct {
	Label, Href string
	Selected    bool
}

type ProjectCard struct {
	Workspace
	projectinfo.Info
	Allowed bool
	Key     string
}

type ProjectPage struct {
	Path, BackHref, CSRF, Notice, Empty, PermissionAction string
	NewProjectHref                                        string
	Tabs                                                  []ProjectTab
	Title, Description                                    string
	Harness, ShowAlias                                    bool
	Header                                                template.HTML // Existing host status and actual server-rendered controls.
	Cards                                                 []ProjectCard
}

func (p ProjectPage) AllowedCount() int {
	count := 0
	for _, project := range p.Cards {
		if project.Allowed {
			count++
		}
	}
	return count
}

var projects = template.Must(template.Must(configuration.Clone()).Parse(projectTemplates))

func RenderProjects(page ProjectPage) string {
	var output strings.Builder
	_ = projects.ExecuteTemplate(&output, "project-page", page)
	return output.String()
}
