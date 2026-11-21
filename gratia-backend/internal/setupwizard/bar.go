package setupwizard

import (
	"strings"
	"time"
)

const (
	// MinContextLength is the smallest context window accepted for the
	// assistant base model. Tool schemas plus a configuration plan need it.
	MinContextLength = 16384
	// MaxProbeLatency is the slowest chat probe accepted for that model.
	MaxProbeLatency = 20 * time.Second
)

// Snapshot is catalog metadata for one upstream model, before the live probe.
type Snapshot struct {
	Embeddings    bool
	Vision        bool
	ContextLength int
	Tools         bool
	// ParamsPresent is true when the catalog returned supported_parameters.
	// An empty list means tool calling was not declared, so the caller runs
	// a live tool probe instead of rejecting on metadata alone.
	ParamsPresent bool
}

// Evaluate reports why a model cannot be the assistant base model.
// An empty slice means the catalog bar passed. needsToolProbe is true when
// the catalog did not declare parameters and a live tool call is still required.
func Evaluate(s Snapshot) (reasons []string, needsToolProbe bool) {
	if s.Embeddings {
		reasons = append(reasons, "model is an embedding model")
	}
	if !s.Vision {
		reasons = append(reasons, "model does not declare image input")
	}
	if s.ContextLength < MinContextLength {
		reasons = append(reasons, "context_length is below 16384")
	}
	if s.ParamsPresent && !s.Tools {
		reasons = append(reasons, "model does not declare tool calling")
	}
	if !s.ParamsPresent && !s.Embeddings {
		needsToolProbe = true
	}
	return reasons, needsToolProbe
}

// AzureLiveProbeSnapshot skips unreliable Bifrost catalog metadata for Azure
// OpenAI / Foundry deployments. Evaluate returns no catalog reasons and asks
// for a live tool probe; chat ProbeLLM remains mandatory in the handler.
func AzureLiveProbeSnapshot() Snapshot {
	return Snapshot{
		Embeddings:    false,
		Vision:        true,
		ContextLength: MinContextLength,
		Tools:         false,
		ParamsPresent: false,
	}
}

// VisionFromModality treats architecture.modality values such as
// "text+image->text" as image input when input_modalities is empty.
func VisionFromModality(modality string, inputModalities []string) bool {
	for _, m := range inputModalities {
		if strings.EqualFold(strings.TrimSpace(m), "image") {
			return true
		}
	}
	mod := strings.ToLower(modality)
	return strings.Contains(mod, "image") && !strings.Contains(mod, "embed")
}
