package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/llmgateway"
)

func resolveLLMForChat(ctx context.Context, queries *db.Queries, model string) (db.GratiaLLM, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return db.GratiaLLM{}, errors.New("model is required")
	}
	llm, err := queries.GetLLMByName(ctx, model)
	if err == nil {
		return llm, nil
	}
	llm, err = queries.GetLLMByModelName(ctx, model)
	if err == nil {
		return llm, nil
	}
	return db.GratiaLLM{}, fmt.Errorf("model %q not found", model)
}

func upstreamChatModelID(ctx context.Context, queries *db.Queries, llm db.GratiaLLM) (string, error) {
	return llmgateway.UpstreamChatModelID(ctx, queries, llm)
}

func bifrostChatModel(ctx context.Context, llm db.GratiaLLM) (string, error) {
	return upstreamChatModelID(ctx, db.New(db.Pool), llm)
}

// llmHasAPIKey checks that the LLM's provider has a usable shared credential.
func llmHasAPIKey(ctx context.Context, llm db.GratiaLLM) error {
	queries := db.New(db.Pool)
	if _, err := llmgateway.ResolveLLMAPIKey(ctx, queries, llm); err != nil {
		return err
	}
	return nil
}

// prepareChatBifrost resolves gratia.llms and rewrites model for the configured upstream route.
func prepareChatBifrost(ctx context.Context, rawBody []byte) (db.GratiaLLM, []byte, error) {
	var payload map[string]interface{}
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return db.GratiaLLM{}, nil, errors.New("invalid JSON body")
	}
	modelVal, ok := payload["model"].(string)
	if !ok || strings.TrimSpace(modelVal) == "" {
		return db.GratiaLLM{}, nil, errors.New("model is required")
	}

	queries := db.New(db.Pool)
	llm, err := resolveLLMForChat(ctx, queries, modelVal)
	if err != nil {
		return db.GratiaLLM{}, nil, err
	}
	if !llm.Enabled {
		return db.GratiaLLM{}, nil, errors.New("model disabled")
	}
	if err := llmHasAPIKey(ctx, llm); err != nil {
		return db.GratiaLLM{}, nil, err
	}

	upstreamModel, err := upstreamChatModelID(ctx, queries, llm)
	if err != nil {
		return db.GratiaLLM{}, nil, err
	}
	payload["model"] = upstreamModel
	if llm.ReasoningEffort.Valid {
		effort := llm.ReasoningEffort.String
		llmgateway.InjectReasoningIfAbsent(payload, &effort)
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return db.GratiaLLM{}, nil, err
	}
	return llm, out, nil
}

func forwardChatToBifrost(body []byte) (*http.Response, error) {
	return bifrostAPI(http.MethodPost, "/v1/chat/completions", body)
}

func forwardChatUpstream(ctx context.Context, llm db.GratiaLLM, body []byte) (*http.Response, error) {
	queries := db.New(db.Pool)
	route, err := llmgateway.ResolveLLMUpstreamRoute(ctx, queries, llm)
	if err != nil {
		return nil, err
	}
	if !route.Direct {
		return forwardChatToBifrost(body)
	}
	client, ok := route.Gateway.(*llmgateway.BifrostClient)
	if !ok || client == nil {
		return nil, fmt.Errorf("direct upstream client unavailable")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, directChatCompletionsURL(client), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if client.APIKey() != "" {
		req.Header.Set("Authorization", "Bearer "+client.APIKey())
	}
	return http.DefaultClient.Do(req)
}

func directChatCompletionsURL(c *llmgateway.BifrostClient) string {
	base := strings.TrimRight(c.BaseURL(), "/")
	return base + "/v1/chat/completions"
}

func invokeLLMChat(ctx context.Context, llm db.GratiaLLM, upstreamBody []byte) ([]byte, int, error) {
	var payload map[string]interface{}
	if err := json.Unmarshal(upstreamBody, &payload); err != nil {
		return nil, 0, fmt.Errorf("invalid chat payload: %w", err)
	}

	model, _ := payload["model"].(string)
	msgsRaw, _ := payload["messages"].([]interface{})
	messages := make([]llmgateway.ChatMessage, 0, len(msgsRaw))
	for _, item := range msgsRaw {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		role, _ := m["role"].(string)
		messages = append(messages, llmgateway.ChatMessage{
			Role:    role,
			Content: m["content"],
		})
	}

	stream, _ := payload["stream"].(bool)
	req := llmgateway.ChatRequest{
		Model:    model,
		Messages: messages,
		Stream:   stream,
	}

	queries := db.New(db.Pool)
	route, err := llmgateway.ResolveLLMUpstreamRoute(ctx, queries, llm)
	if err != nil {
		return nil, 0, err
	}
	body, err := route.Gateway.ChatCompletions(ctx, req)
	if err != nil {
		return nil, 0, err
	}
	defer body.Close()

	respBody, err := io.ReadAll(body)
	if err != nil {
		return nil, 0, err
	}
	return respBody, 200, nil
}

func writeChatError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"error": map[string]string{"message": msg},
	})
}
