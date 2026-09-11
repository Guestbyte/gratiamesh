package llmgateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"gratia/internal/db"
)

const defaultOpenRouterBase = "https://openrouter.ai/api/v1"

// DirectChatCompletions calls the LLM upstream directly with the prepared OpenAI body.
// Used when Bifrost drops provider-specific response fields (e.g. OpenRouter message.images).
// The secret is resolved from the shared provider credential (gratia.llm_providers).
func DirectChatCompletions(ctx context.Context, llm db.GratiaLLM, upstreamBody []byte) ([]byte, int, error) {
	queries := db.New(db.Pool)
	resolved, err := ResolveLLMAPIKey(ctx, queries, llm)
	if err != nil {
		return nil, 0, err
	}
	apiKey := resolved.Value

	var payload map[string]interface{}
	if err := json.Unmarshal(upstreamBody, &payload); err != nil {
		return nil, 0, fmt.Errorf("invalid chat payload: %w", err)
	}
	if model, ok := payload["model"].(string); ok {
		payload["model"] = directUpstreamModelID(llm.Provider, model)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}

	base := strings.TrimRight(strings.TrimSpace(llm.BaseURL.String), "/")
	if base == "" {
		base = strings.TrimRight(defaultOpenRouterBase, "/v1")
	}
	if strings.HasSuffix(base, "/v1") {
		base = strings.TrimSuffix(base, "/v1")
	}
	endpoint := base + "/v1/chat/completions"

	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, err
	}
	return respBody, resp.StatusCode, nil
}

// directUpstreamModelID strips the Bifrost provider prefix from the model field.
func directUpstreamModelID(provider, model string) string {
	model = strings.TrimSpace(model)
	p := BifrostProviderName(provider)
	prefix := p + "/"
	if strings.HasPrefix(model, prefix) {
		return strings.TrimPrefix(model, prefix)
	}
	return model
}
