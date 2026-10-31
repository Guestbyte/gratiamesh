package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/responses"
)

func prepareResponsesBifrost(ctx context.Context, rawBody []byte) (db.GratiaLLM, []byte, responses.RequestBody, error) {
	norm, body, err := responses.NormalizeRequestBody(rawBody)
	if err != nil {
		return db.GratiaLLM{}, nil, responses.RequestBody{}, err
	}
	queries := db.New(db.Pool)
	llm, err := resolveLLMForChat(ctx, queries, body.Model)
	if err != nil {
		return db.GratiaLLM{}, nil, responses.RequestBody{}, err
	}
	if !llm.Enabled {
		return db.GratiaLLM{}, nil, responses.RequestBody{}, errors.New("model disabled")
	}
	if err := llmHasAPIKey(ctx, llm); err != nil {
		return db.GratiaLLM{}, nil, responses.RequestBody{}, err
	}
	bifrostModel, err := bifrostChatModel(ctx, llm)
	if err != nil {
		return db.GratiaLLM{}, nil, responses.RequestBody{}, err
	}
	var payload map[string]any
	if err := json.Unmarshal(norm, &payload); err != nil {
		return db.GratiaLLM{}, nil, responses.RequestBody{}, errors.New("invalid JSON body")
	}
	payload["model"] = bifrostModel
	if llm.ReasoningEffort.Valid {
		effort := llm.ReasoningEffort.String
		llmgateway.InjectReasoningIfAbsent(payload, &effort)
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return db.GratiaLLM{}, nil, responses.RequestBody{}, err
	}
	return llm, out, body, nil
}

func forwardResponsesToBifrost(body []byte) (*http.Response, error) {
	return bifrostAPI(http.MethodPost, "/v1/responses", body)
}

func getResponsesFromBifrost(id string) (*http.Response, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("response id required")
	}
	return bifrostAPI(http.MethodGet, "/v1/responses/"+id, nil)
}

func deleteResponsesFromBifrost(id string) (*http.Response, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("response id required")
	}
	return bifrostAPI(http.MethodDelete, "/v1/responses/"+id, nil)
}

func bifrostModelFromResponsesBody(body []byte) string {
	var req struct {
		Model string `json:"model"`
	}
	_ = json.Unmarshal(body, &req)
	return req.Model
}

func parseResponsesUsage(body []byte) (tokensIn, tokensOut int32) {
	return responses.ParseUsageFromResponseBody(body)
}

func writeResponsesError(w http.ResponseWriter, status int, msg string) {
	writeChatError(w, status, msg)
}

func publicModelFromTarget(target chatTarget, requested string) string {
	if target.kind == chatTargetAgent {
		req := strings.TrimSpace(requested)
		if strings.HasPrefix(req, legacyAgentModelPrefix) {
			return req
		}
		return legacyAgentModelPrefix + target.agent.Indicator
	}
	return strings.TrimSpace(requested)
}

// ensure llmgateway import used for stream accumulator paths
var _ = llmgateway.UsageAccumulator{}
