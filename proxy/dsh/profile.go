package dsh

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"

	"github.com/icocoding/agentmate/proxy/localstate"

	"gopkg.in/yaml.v3"
)

type ProfilePatch struct {
	ID     string          `yaml:"id" json:"id,omitempty"`
	Config map[string]any  `yaml:"config" json:"config,omitempty"`
	Insert []ProfilePlugin `yaml:"-" json:"insert,omitempty"`
}

type ProfilePlugin struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	Config map[string]any `json:"config"`
}

var desktopCredentialRef = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)

// Desktop and ACP have separate profile patches. Project only the model
// settings ACP can use and let its native credentials service resolve refs.
func DesktopModelPatches(home string) ([]ProfilePatch, error) {
	raw, err := localstate.Read(filepath.Join(home, "profiles", "desktop", "cordis.patch.yml"), 1<<20)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []ProfilePatch
	if err := yaml.Unmarshal(raw, &entries); err != nil {
		return nil, errors.New("invalid DSH Desktop model settings")
	}
	providers := map[string]any{}
	var selection map[string]any
	for _, entry := range entries {
		switch entry.ID {
		case "llm-pi-ai":
			routes, _ := entry.Config["providers"].(map[string]any)
			for name, value := range routes {
				if profile, _ := value.(map[string]any); profile != nil {
					if config := desktopACPProvider(profile); config != nil {
						providers[name] = config
					}
				}
			}
		case "agent-default-model":
			selection = entry.Config
		}
	}
	var patches []ProfilePatch
	if len(providers) > 0 {
		patches = append(patches, ProfilePatch{ID: "llm-pi-ai", Config: map[string]any{"providers": providers}})
	}
	provider, _ := selection["provider"].(string)
	model, _ := selection["model"].(string)
	if model != "" && (provider == "deepseek-official" || providers[provider] != nil) {
		route := map[string]any{"provider": provider, "model": model}
		patches = append(patches, ProfilePatch{ID: "acp", Config: route})
	}
	return patches, nil
}

func desktopACPProvider(profile map[string]any) map[string]any {
	if headers, ok := profile["headers"].(map[string]any); ok && len(headers) != 0 {
		return nil
	}
	if value, present := profile["apiKeyEnv"]; present {
		if ref, _ := value.(string); !desktopCredentialRef.MatchString(ref) {
			return nil
		}
	}
	if value, present := profile["baseURL"]; present {
		raw, _ := value.(string)
		endpoint, err := url.Parse(raw)
		if err != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") || endpoint.Hostname() == "" ||
			endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" {
			return nil
		}
	}
	config := map[string]any{}
	for _, key := range []string{
		"apiKeyEnv", "displayName", "api", "baseURL", "models", "modelOverrides", "compat",
		"defaultContextWindow", "defaultMaxTokens", "defaultInput", "reasoning", "thinkingBudgets",
		"cacheRetention", "transport", "timeoutMs", "websocketConnectTimeoutMs", "streamIdleTimeoutMs",
		"maxRequestImageBytes", "maxRequestImages", "imageOffloadCountQuantum", "requestImageBudgetCount",
		"requestImagePixelBudget", "requestImageMaxDimension", "requestImageMaxBytes", "retryPolicy",
	} {
		if value, found := profile[key]; found {
			config[key] = value
		}
	}
	return config
}

// ACP model options are opaque JSON pairs. Only routes already configured
// by the desktop profile may override the connection's initial model.
func imageRoutes(patches []ProfilePatch) map[string]string {
	routes := map[string]string{}
	for _, patch := range patches {
		if patch.ID != "llm-pi-ai" {
			continue
		}
		providers, _ := patch.Config["providers"].(map[string]any)
		for provider, raw := range providers {
			config, _ := raw.(map[string]any)
			models, _ := config["models"].([]any)
			for _, item := range models {
				model, _ := item.(map[string]any)
				id, _ := model["id"].(string)
				input, exists := model["input"]
				if !exists {
					input = config["defaultInput"]
				}
				modalities, _ := input.([]any)
				for _, modality := range modalities {
					if id != "" && modality == "image" {
						name, _ := model["name"].(string)
						if name == "" {
							name = id
						}
						key, _ := json.Marshal([2]string{provider, id})
						routes[string(key)] = name
					}
				}
			}
		}
	}
	return routes
}

func modelRoute(value string) [2]string {
	var pair []string
	if json.Unmarshal([]byte(value), &pair) != nil || len(pair) != 2 {
		return [2]string{}
	}
	return [2]string{pair[0], pair[1]}
}

func prepareModelPatch(home, temporary string, isolated bool, imageModel string) (string, map[string]string, error) {
	patches, err := DesktopModelPatches(home)
	if err != nil {
		return "", nil, err
	}
	routes := imageRoutes(patches)
	if route := modelRoute(imageModel); routes[imageModel] != "" {
		// DSH negotiates image support once, before session/new or resume.
		// Apply the chosen route to this private ACP process only.
		patches = append(patches, ProfilePatch{ID: "acp", Config: map[string]any{
			"provider": route[0], "model": route[1],
		}})
	}
	if isolated {
		patches = append(patches, ProfilePatch{ID: "session-persistence-jsonl", Config: map[string]any{"root": filepath.Join(temporary, "sessions")}})
	}
	if len(patches) == 0 {
		return "", routes, nil
	}
	const name = "model-patch.yml"
	if err := (&localstate.Dir{Path: temporary}).Save(name, patches); err != nil {
		return "", nil, err
	}
	return filepath.Join(temporary, name), routes, nil
}
