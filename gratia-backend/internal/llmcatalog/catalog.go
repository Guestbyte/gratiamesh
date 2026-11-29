package llmcatalog

import (
	_ "embed"
	"encoding/json"
	"strings"
	"sync"
)

//go:embed model_catalog.json
var catalogJSON []byte

// OverlayEntry is Gratia-curated guidance for a provider model.
type OverlayEntry struct {
	Provider                 string   `json:"provider"`
	ModelName                string   `json:"model_name"`
	Recommendation           string   `json:"recommendation"`
	Categories               []string `json:"categories"`
	UseCases                 []string `json:"use_cases"`
	SuggestedReasoningEffort string   `json:"suggested_reasoning_effort"`
	Warnings                 []string `json:"warnings,omitempty"`
	Notes                    string   `json:"notes,omitempty"`
}

// UseCaseRow maps a workload to primary/alternate models (OpenRouter ids).
type UseCaseRow struct {
	UseCase   string `json:"use_case"`
	Primary   string `json:"primary"`
	Alternate string `json:"alternate"`
}

type catalogFile struct {
	Models        []OverlayEntry `json:"models"`
	UseCaseMatrix []UseCaseRow   `json:"use_case_matrix"`
}

var (
	loadOnce sync.Once
	loaded   catalogFile
	index    map[string]OverlayEntry
)

func load() {
	loadOnce.Do(func() {
		_ = json.Unmarshal(catalogJSON, &loaded)
		index = make(map[string]OverlayEntry, len(loaded.Models))
		for _, m := range loaded.Models {
			index[overlayKey(m.Provider, m.ModelName)] = m
		}
	})
}

func overlayKey(provider, modelName string) string {
	return strings.ToLower(strings.TrimSpace(provider)) + "|" + normalizeModelName(modelName)
}

// NormalizeModelName strips provider prefix from Bifrost ids when present.
func NormalizeModelName(provider, bifrostID, modelName string) string {
	if strings.TrimSpace(modelName) != "" {
		return normalizeModelName(modelName)
	}
	return normalizeModelName(stripProviderPrefix(provider, bifrostID))
}

func normalizeModelName(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func stripProviderPrefix(provider, id string) string {
	id = strings.TrimSpace(id)
	p := strings.ToLower(strings.TrimSpace(provider))
	if p == "" || id == "" {
		return id
	}
	for _, prefix := range []string{p + "/", "openrouter/", "openai/", "anthropic/", "gemini/"} {
		if strings.HasPrefix(strings.ToLower(id), prefix) {
			return strings.TrimPrefix(strings.ToLower(id), prefix)
		}
	}
	if idx := strings.Index(id, "/"); idx > 0 && !strings.HasPrefix(id, "@") {
		parts := strings.Split(id, "/")
		if len(parts) >= 2 {
			return strings.Join(parts[1:], "/")
		}
	}
	return id
}

// LookupOverlay returns curated guidance for a provider/model pair.
func LookupOverlay(provider, modelName string) (OverlayEntry, bool) {
	load()
	entry, ok := index[overlayKey(provider, modelName)]
	return entry, ok
}

// Recommendations returns the use-case matrix from the embedded catalog.
func Recommendations() []UseCaseRow {
	load()
	out := make([]UseCaseRow, len(loaded.UseCaseMatrix))
	copy(out, loaded.UseCaseMatrix)
	return out
}

// Capabilities inferred from Bifrost upstream model metadata.
type Capabilities struct {
	Tools      bool     `json:"tools"`
	Vision     bool     `json:"vision"`
	Reasoning  bool     `json:"reasoning"`
	Embeddings bool     `json:"embeddings"`
	Decisions  bool     `json:"decisions"`
	Modalities []string `json:"modalities,omitempty"`
}

// InferCapabilities derives technical tags from upstream metadata.
func InferCapabilities(supported []string, inputModalities []string, modality string) Capabilities {
	caps := Capabilities{Modalities: append([]string(nil), inputModalities...)}
	mod := strings.ToLower(modality)
	for _, p := range supported {
		switch strings.ToLower(strings.TrimSpace(p)) {
		case "tools", "tool_choice":
			caps.Tools = true
		case "reasoning", "reasoning_effort", "include_reasoning":
			caps.Reasoning = true
		}
	}
	for _, m := range inputModalities {
		if strings.EqualFold(m, "image") {
			caps.Vision = true
		}
	}
	if strings.Contains(mod, "embed") {
		caps.Embeddings = true
	}
	if strings.Contains(mod, "decision") {
		caps.Decisions = true
	}
	return caps
}

// MatchCapabilityFilter returns true when entry capabilities satisfy filter.
func MatchCapabilityFilter(caps Capabilities, filter string) bool {
	f := strings.ToLower(strings.TrimSpace(filter))
	if f == "" {
		return true
	}
	switch f {
	case "tools", "tool-calling":
		return caps.Tools
	case "vision":
		return caps.Vision
	case "reasoning":
		return caps.Reasoning
	case "embeddings":
		return caps.Embeddings
	case "decisions", "decision", "system1":
		return caps.Decisions
	default:
		return true
	}
}
