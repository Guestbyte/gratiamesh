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

const decisionsProbeTimeout = 45 * time.Second

// openRouterAPIRoot returns the OpenRouter API root (…/api) from an optional
// model/provider base URL. Chat uses {root}/v1/…; Decisions uses {root}/alpha/decisions.
func openRouterAPIRoot(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = strings.TrimRight(defaultOpenRouterBase, "/")
	}
	if strings.HasSuffix(base, "/v1") {
		base = strings.TrimSuffix(base, "/v1")
	}
	return strings.TrimRight(base, "/")
}

// DecisionsEndpoint builds POST URL for OpenRouter Decisions API.
func DecisionsEndpoint(baseURL string) string {
	return openRouterAPIRoot(baseURL) + "/alpha/decisions"
}

// ProbeDecisions sends a minimal noul question via OpenRouter Decisions.
// Decision models are never routed through Bifrost chat/completions.
func ProbeDecisions(ctx context.Context, q *db.Queries, llm db.GratiaLLM) error {
	if IsPoolLLM(llm) {
		return fmt.Errorf("%w: decisions", ErrPoolUnsupportedUse)
	}
	ctx, cancel := context.WithTimeout(ctx, decisionsProbeTimeout)
	defer cancel()

	resolved, err := ResolveLLMAPIKey(ctx, q, llm)
	if err != nil {
		return err
	}
	modelName := EffectiveModelName(llm.ModelName, llm.Name)
	if modelName == "" {
		return fmt.Errorf("model_name is required")
	}
	modelID := directUpstreamModelID(llm.Provider, modelName)

	base := ""
	if llm.BaseURL.Valid {
		base = llm.BaseURL.String
	}

	body := map[string]any{
		"model": modelID,
		"state": "GratiaMesh connectivity probe. Reply yes.",
		"questions": map[string]any{
			"ok": map[string]any{
				"type":         "noul",
				"instructions": "Is this a connectivity probe that should succeed?",
			},
		},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal decisions probe: %w", err)
	}

	endpoint := DecisionsEndpoint(base)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+resolved.Value)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("decisions probe: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(respBody))
		if len(msg) > 240 {
			msg = msg[:240] + "…"
		}
		return fmt.Errorf("decisions probe: status %d: %s", resp.StatusCode, msg)
	}
	return nil
}
