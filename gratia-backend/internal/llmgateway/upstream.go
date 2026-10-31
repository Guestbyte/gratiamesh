package llmgateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"gratia/internal/db"
)

const (
	UpstreamBifrost = "bifrost"
	UpstreamDirect  = "direct"
)

var directUpstreamKinds = map[string]struct{}{
	"openrouter": {},
}

// LLMUpstreamRoute is the gateway and model id for one gratia.llms row.
type LLMUpstreamRoute struct {
	Gateway Gateway
	ModelID string
	Direct  bool
	Kind    string
}

func normalizeUpstream(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case UpstreamDirect:
		return UpstreamDirect
	default:
		return UpstreamBifrost
	}
}

// NormalizeUpstreamPublic returns a stable upstream label for API responses.
func NormalizeUpstreamPublic(v string) string { return normalizeUpstream(v) }

// DirectUpstreamAvailable reports whether kind supports upstream=direct in this release.
func DirectUpstreamAvailable(kind string) bool {
	_, ok := directUpstreamKinds[strings.ToLower(strings.TrimSpace(kind))]
	return ok
}

// ValidateProviderUpstream rejects unsupported (kind, upstream) pairs.
func ValidateProviderUpstream(kind, upstream string) error {
	upstream = normalizeUpstream(upstream)
	kind = strings.ToLower(strings.TrimSpace(kind))
	if upstream == UpstreamDirect && !DirectUpstreamAvailable(kind) {
		return fmt.Errorf("direct upstream is not available for provider kind %q yet", kind)
	}
	return nil
}

func providerForLLM(ctx context.Context, q *db.Queries, llm db.GratiaLLM) (db.GratiaLLMProvider, error) {
	if q == nil {
		return db.GratiaLLMProvider{}, fmt.Errorf("provider lookup unavailable")
	}
	name := BifrostProviderName(llm.Provider)
	if name == "" {
		return db.GratiaLLMProvider{}, fmt.Errorf("llm %q: provider is required", llm.Name)
	}
	return q.GetLLMProviderByName(ctx, name)
}

// AnyProviderRequiresBifrost is true when at least one provider row uses upstream=bifrost.
func AnyProviderRequiresBifrost(ctx context.Context, q *db.Queries) (bool, error) {
	ok, err := q.AnyLLMProviderUsesBifrostUpstream(ctx)
	if err != nil {
		return true, err
	}
	return ok, nil
}

// ProviderUsesDirectUpstream reports whether the named provider is configured for direct calls.
func ProviderUsesDirectUpstream(ctx context.Context, q *db.Queries, providerName string) (bool, error) {
	name := BifrostProviderName(providerName)
	if name == "" {
		return false, nil
	}
	row, err := q.GetLLMProviderByName(ctx, name)
	if err != nil {
		return false, err
	}
	return normalizeUpstream(row.Upstream) == UpstreamDirect, nil
}

// ResolveLLMUpstreamRoute picks gateway + JSON model field for chat/embeddings/OCR.
func ResolveLLMUpstreamRoute(ctx context.Context, q *db.Queries, llm db.GratiaLLM) (LLMUpstreamRoute, error) {
	modelName := EffectiveModelName(llm.ModelName, llm.Name)
	if modelName == "" {
		return LLMUpstreamRoute{}, fmt.Errorf("llm %q: model_name is required", llm.Name)
	}
	prov, err := providerForLLM(ctx, q, llm)
	if err != nil {
		// No provider row: legacy bifrost-only routing.
		return LLMUpstreamRoute{
			Gateway: NewBifrostClient(BifrostHTTPBase()),
			ModelID: BifrostModelID(llm.Provider, modelName),
			Direct:  false,
		}, nil
	}
	if normalizeUpstream(prov.Upstream) == UpstreamDirect {
		if !DirectUpstreamAvailable(prov.Kind) {
			return LLMUpstreamRoute{}, fmt.Errorf("provider %q: direct upstream unavailable for kind %q", prov.Name, prov.Kind)
		}
		key, kerr := ResolveLLMAPIKey(ctx, q, llm)
		if kerr != nil {
			return LLMUpstreamRoute{}, kerr
		}
		base := openRouterDirectBase(prov)
		gw := NewOpenAICompatDirectGateway(base, key.Value)
		return LLMUpstreamRoute{
			Gateway: gw,
			ModelID: modelName,
			Direct:  true,
			Kind:    prov.Kind,
		}, nil
	}
	return LLMUpstreamRoute{
		Gateway: NewBifrostClient(BifrostHTTPBase()),
		ModelID: BifrostModelID(llm.Provider, modelName),
		Direct:  false,
		Kind:    prov.Kind,
	}, nil
}

// ChatModelForLLM builds an eino chat model using the provider upstream route.
func ChatModelForLLM(ctx context.Context, q *db.Queries, llm db.GratiaLLM) (*BifrostChatModel, error) {
	route, err := ResolveLLMUpstreamRoute(ctx, q, llm)
	if err != nil {
		return nil, err
	}
	if route.ModelID == "" {
		return nil, fmt.Errorf("llm %q: empty model id", llm.Name)
	}
	return NewBifrostChatModel(route.Gateway, route.ModelID), nil
}

// UpstreamChatModelID returns the model field for chat/embeddings without loading a gateway.
func UpstreamChatModelID(ctx context.Context, q *db.Queries, llm db.GratiaLLM) (string, error) {
	route, err := ResolveLLMUpstreamRoute(ctx, q, llm)
	if err != nil {
		return "", err
	}
	return route.ModelID, nil
}

// NewOpenAICompatDirectGateway posts to an OpenAI-compatible base URL with a bearer API key.
func NewOpenAICompatDirectGateway(baseURL, apiKey string) Gateway {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if strings.HasSuffix(baseURL, "/v1") {
		baseURL = strings.TrimSuffix(baseURL, "/v1")
	}
	c := NewBifrostClientWithHTTP(baseURL, http.DefaultClient).(*BifrostClient)
	c.apiKey = strings.TrimSpace(apiKey)
	return c
}

func openRouterDirectBase(prov db.GratiaLLMProvider) string {
	// Optional override in provider config (HTTP-Referer / X-Title live there too).
	if len(prov.Config) > 0 {
		var cfg map[string]interface{}
		if err := json.Unmarshal(prov.Config, &cfg); err == nil {
			if u, ok := cfg["base_url"].(string); ok && strings.TrimSpace(u) != "" {
				return strings.TrimRight(strings.TrimSpace(u), "/")
			}
		}
	}
	return strings.TrimSuffix(defaultOpenRouterBase, "/v1")
}
