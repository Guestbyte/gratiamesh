package llmgateway

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/llmutil"
)

const llmProbeTimeout = 45 * time.Second

// ProbeLLM syncs the LLM credentials to Bifrost and performs a minimal upstream
// call (chat completion, embedding, or Decisions) through the gateway.
func (c *BifrostClient) ProbeLLM(ctx context.Context, q *db.Queries, llm db.GratiaLLM, embedding bool) error {
	ctx, cancel := context.WithTimeout(ctx, llmProbeTimeout)
	defer cancel()

	if llmutil.IsDecisions(llm.Extra) {
		return ProbeDecisions(ctx, q, llm)
	}

	route, err := ResolveLLMUpstreamRoute(ctx, q, llm)
	if err != nil {
		return err
	}
	if route.Direct {
		return probeLLMViaRoute(ctx, route, llm, embedding)
	}
	if c == nil {
		return fmt.Errorf("bifrost client not available")
	}
	if err := c.SyncLLM(ctx, q, llm); err != nil {
		return fmt.Errorf("bifrost sync: %w", err)
	}
	return probeLLMViaRoute(ctx, LLMUpstreamRoute{Gateway: c, ModelID: route.ModelID, Direct: false}, llm, embedding)
}

func probeLLMViaRoute(ctx context.Context, route LLMUpstreamRoute, llm db.GratiaLLM, embedding bool) error {
	modelName := EffectiveModelName(llm.ModelName, llm.Name)
	if modelName == "" {
		return fmt.Errorf("model_name is required")
	}
	if embedding {
		modelID := NormalizeBifrostEmbeddingModel(route.ModelID)
		client, ok := route.Gateway.(*BifrostClient)
		if !ok || client == nil {
			return fmt.Errorf("embedder not configured")
		}
		embedder := NewBifrostEmbedder(client, modelID)
		if embedder == nil {
			return fmt.Errorf("embedder not configured")
		}
		if _, err := embedder.Embed(ctx, "ping"); err != nil {
			return err
		}
		return nil
	}
	temp := 0.0
	body, err := route.Gateway.ChatCompletions(ctx, ChatRequest{
		Model:       route.ModelID,
		Messages:    []ChatMessage{{Role: "user", Content: "ping"}},
		Stream:      false,
		Temperature: &temp,
	})
	if err != nil {
		return err
	}
	defer body.Close()
	_, _ = io.Copy(io.Discard, body)
	return nil
}

// ProbeToolCalling sends one tool-enabled chat completion. It is used when
// the upstream catalog does not declare supported_parameters. A transport or
// HTTP error means the model did not accept tools.
func (c *BifrostClient) ProbeToolCalling(ctx context.Context, llm db.GratiaLLM) error {
	ctx, cancel := context.WithTimeout(ctx, llmProbeTimeout)
	defer cancel()
	q := db.New(db.Pool)
	route, err := ResolveLLMUpstreamRoute(ctx, q, llm)
	if err != nil {
		return err
	}
	if !route.Direct {
		if c == nil {
			return fmt.Errorf("bifrost client not available")
		}
		if err := c.SyncLLM(ctx, q, llm); err != nil {
			return fmt.Errorf("bifrost sync: %w", err)
		}
		route.Gateway = c
	}
	temp := 0.0
	body, err := route.Gateway.ChatCompletions(ctx, ChatRequest{
		Model: route.ModelID,
		Messages: []ChatMessage{{
			Role:    "user",
			Content: "Reply with ok.",
		}},
		Stream:      false,
		Temperature: &temp,
		Tools: []map[string]interface{}{{
			"type": "function",
			"function": map[string]interface{}{
				"name":        "ack",
				"description": "Acknowledge the probe",
				"parameters": map[string]interface{}{
					"type":       "object",
					"properties": map[string]interface{}{},
				},
			},
		}},
	})
	if err != nil {
		return err
	}
	defer body.Close()
	_, _ = io.Copy(io.Discard, body)
	return nil
}

func chatModelID(llm db.GratiaLLM) (string, error) {
	modelName := EffectiveModelName(llm.ModelName, llm.Name)
	if modelName == "" {
		return "", fmt.Errorf("model_name is required")
	}
	id := BifrostModelID(llm.Provider, modelName)
	if id == "" {
		return "", fmt.Errorf("invalid provider/model")
	}
	return id, nil
}

// FriendlyProbeError maps upstream failures to short user-facing messages.
func FriendlyProbeError(err error, embedding bool) string {
	if err == nil {
		return ""
	}
	raw := err.Error()
	s := strings.ToLower(raw)
	switch {
	case strings.Contains(s, "bifrost sync"):
		return raw
	case strings.Contains(s, "api key"), strings.Contains(s, "authentication"), strings.Contains(s, "unauthorized"), strings.Contains(s, "401"):
		return "API key rejected by the provider. Check the key and provider."
	case strings.Contains(s, "not a valid model"), strings.Contains(s, "invalid model"):
		return "Model ID not accepted by the provider. Use a catalogue model name (e.g. deepseek/deepseek-v4-flash on OpenRouter)."
	case strings.Contains(s, "status 400"), strings.Contains(s, "status_code\":400"):
		if strings.Contains(s, "model") {
			return "Provider rejected the probe model (400). Check the model name or test from a registered model row."
		}
		return "Provider rejected the request (400). Check the model name and API key."
	case strings.Contains(s, "not found"), strings.Contains(s, "404"):
		if embedding {
			return "Embedding model not found (404). Verify provider and model name match the provider catalogue."
		}
		if strings.Contains(s, "decisions") {
			return "Decision model not found (404). Use an OpenRouter Decisions slug (e.g. typesafe/jev-1.14)."
		}
		return "Model not found (404). Verify provider and model name."
	case strings.Contains(s, "decisions probe"):
		return "Decision probe failed: " + raw
	case strings.Contains(s, "embeddings:"):
		return "Embedding probe failed: " + raw
	case strings.Contains(s, "chat completions:"):
		return "Chat probe failed: " + raw
	default:
		if embedding {
			return "Embedding probe failed: " + raw
		}
		return "Connection probe failed: " + raw
	}
}
