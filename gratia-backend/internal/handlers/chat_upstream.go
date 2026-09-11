package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

func bifrostChatModel(llm db.GratiaLLM) (string, error) {
	modelName := llmgateway.EffectiveModelName(llm.ModelName, llm.Name)
	if modelName == "" {
		return "", errors.New("LLM has no valid model_name; edit the LLM and set Model Name")
	}
	id := llmgateway.BifrostModelID(llm.Provider, modelName)
	if id == "" {
		return "", errors.New("LLM provider/model_name invalid")
	}
	return id, nil
}

// llmHasAPIKey checks that the LLM's provider has a usable shared credential.
// Since migration 00094 the secret lives only on gratia.llm_providers.
func llmHasAPIKey(ctx context.Context, llm db.GratiaLLM) error {
	queries := db.New(db.Pool)
	if _, err := llmgateway.ResolveLLMAPIKey(ctx, queries, llm); err != nil {
		return err
	}
	return nil
}

// prepareChatBifrost resolves gratia.llms and rewrites model to provider/model_name for Bifrost.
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

	bifrostModel, err := bifrostChatModel(llm)
	if err != nil {
		return db.GratiaLLM{}, nil, err
	}
	payload["model"] = bifrostModel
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

func writeChatError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"error": map[string]string{"message": msg},
	})
}
