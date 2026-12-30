package llmgateway

import (
	"strings"
	"time"
)

type Model struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

// ProviderSpec matches Bifrost POST /api/providers (field "provider", not "name").
type ProviderSpec struct {
	Provider                 string                 `json:"provider"`
	NetworkConfig            map[string]interface{} `json:"network_config,omitempty"`
	ConcurrencyAndBufferSize map[string]interface{} `json:"concurrency_and_buffer_size,omitempty"`
	CustomProviderConfig     *CustomProviderConfig  `json:"custom_provider_config,omitempty"`
	BaseProviderType         string                 `json:"-"`
}

// CustomProviderConfig declares a non-builtin Bifrost provider as a
// custom provider backed by a supported base provider type (e.g. openai).
type CustomProviderConfig struct {
	BaseProviderType string `json:"base_provider_type"`
}

// bifrostBuiltinProviders are the provider names Bifrost v1.5 instantiates
// natively (core/schemas/bifrost.go ModelProvider enum). Any other name
// must be registered as a custom provider with a supported base type.
var bifrostBuiltinProviders = map[string]struct{}{
	"openai": {}, "anthropic": {}, "gemini": {}, "vertex": {}, "azure": {},
	"bedrock": {}, "cohere": {}, "mistral": {}, "groq": {}, "ollama": {},
	"s3": {}, "sgl": {}, "parasail": {}, "elevenlabs": {}, "openrouter": {},
}

// isBifrostBuiltinProvider reports whether name is natively supported by Bifrost.
func isBifrostBuiltinProvider(name string) bool {
	_, ok := bifrostBuiltinProviders[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

// bifrostBaseProviderType maps a provider name/kind to a Bifrost-supported
// base provider type for custom providers. Falls back to openai (the
// OpenAI-compatible contract used by openrouter-style gateways).
func bifrostBaseProviderType(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "openai", "anthropic", "gemini", "vertex", "azure", "cohere",
		"mistral", "groq", "ollama", "openrouter", "bedrock":
		return strings.ToLower(strings.TrimSpace(name))
	default:
		return "openai"
	}
}

type ChatRequest struct {
	Model          string                   `json:"model"`
	Messages       []ChatMessage            `json:"messages"`
	Stream         bool                     `json:"stream"`
	Tools          []map[string]interface{} `json:"tools,omitempty"`
	ToolChoice     interface{}              `json:"tool_choice,omitempty"`
	Temperature    *float64                 `json:"temperature,omitempty"`
	Reasoning      *ChatReasoning           `json:"reasoning,omitempty"`
	Config         map[string]interface{}   `json:"config,omitempty"`
	ResponseFormat map[string]string        `json:"response_format,omitempty"`
}

// ChatReasoning is the Bifrost/OpenAI-compatible reasoning control block.
type ChatReasoning struct {
	Effort    string `json:"effort,omitempty"`
	MaxTokens *int   `json:"max_tokens,omitempty"`
}

type ChatMessage struct {
	Role    string      `json:"role"`
	Content interface{} `json:"content,omitempty"`
	// ToolCallID is required for messages with role="tool" so the
	// upstream can match the response to the originating assistant
	// tool_call.id. Bifrost rejects the request with 400 when missing.
	ToolCallID string `json:"tool_call_id,omitempty"`
	// Name is the function name for role="tool" messages; some
	// providers require it alongside tool_call_id.
	Name string `json:"name,omitempty"`
	// ToolCalls is forwarded on role="assistant" messages so the
	// upstream can correlate the following tool response with the
	// originating tool_call.id (some models require the assistant
	// turn to be present alongside the tool message).
	ToolCalls []map[string]interface{} `json:"tool_calls,omitempty"`
}

type UsageReport struct {
	TotalRequests int64     `json:"total_requests"`
	TotalTokens   int64     `json:"total_tokens"`
	Period        time.Time `json:"period"`
}

type ProviderStatus struct {
	Name     string    `json:"name"`
	Kind     string    `json:"kind"`
	Enabled  bool      `json:"enabled"`
	Healthy  bool      `json:"healthy"`
	LastSync time.Time `json:"last_sync"`
}

// bifrostProviderAliases maps UI/legacy provider ids to Bifrost-native names.
var bifrostProviderAliases = map[string]string{
	"google": "gemini",
}

// normalizeBifrostBaseURL strips a trailing /v1 from OpenRouter URLs. Bifrost appends
// /v1/... itself; including /v1 in base_url yields /api/v1/v1/models (list_models_failed).
func normalizeBifrostBaseURL(provider, baseURL string) string {
	u := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if BifrostProviderName(provider) == "openrouter" && strings.HasSuffix(u, "/v1") {
		return strings.TrimSuffix(u, "/v1")
	}
	return u
}

// BifrostProviderName returns the provider id Bifrost expects (e.g. google → gemini).
func BifrostProviderName(provider string) string {
	p := strings.ToLower(strings.TrimSpace(provider))
	if alias, ok := bifrostProviderAliases[p]; ok {
		return alias
	}
	return p
}

// BifrostProviderCleanupNames lists provider ids to purge keys from (canonical + legacy aliases).
func BifrostProviderCleanupNames(provider string) []string {
	canonical := BifrostProviderName(provider)
	if canonical == "" {
		return nil
	}
	seen := map[string]struct{}{canonical: {}}
	out := []string{canonical}
	for legacy, target := range bifrostProviderAliases {
		if target == canonical {
			if _, ok := seen[legacy]; !ok {
				seen[legacy] = struct{}{}
				out = append(out, legacy)
			}
		}
	}
	return out
}

// BifrostModelID is the model field Bifrost expects: provider/model_name.
// If modelName already carries a leading provider segment that resolves to
// the same canonical provider (e.g. "google/gemini-embedding-2-preview" or
// "gemini/gemini-embedding-2-preview" with provider "google"), the prefix
// is stripped to avoid emitting "gemini/google/<model>" — which Bifrost
// forwards literally to the upstream API and produces a 404.
func BifrostModelID(provider, modelName string) string {
	p := BifrostProviderName(provider)
	m := strings.TrimSpace(modelName)
	if p == "" || m == "" {
		return ""
	}
	if idx := strings.Index(m, "/"); idx > 0 {
		head := m[:idx]
		if BifrostProviderName(head) == p {
			m = m[idx+1:]
		}
	}
	return p + "/" + m
}

// EffectiveModelName returns the upstream model id for an LLM row.
func EffectiveModelName(modelName, displayName string) string {
	mn := strings.TrimSpace(modelName)
	if mn != "" && !strings.EqualFold(mn, "undefined") {
		return mn
	}
	name := strings.TrimSpace(displayName)
	if name != "" && !strings.EqualFold(name, "undefined") {
		return name
	}
	return ""
}

// ModelLabel is a human-readable model id for telemetry chips (provider/model when known).
func ModelLabel(provider, modelName, displayName string) string {
	name := EffectiveModelName(modelName, displayName)
	if name == "" {
		return strings.TrimSpace(displayName)
	}
	if strings.Contains(name, "/") {
		return name
	}
	if p := strings.TrimSpace(provider); p != "" {
		return p + "/" + name
	}
	return name
}
