package textgraphsvc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultEntityExtractionModel is the Bifrost model id used when neither
// knowledge.graph_config.extraction_llm_id nor
// app_settings.entity_extraction_llm_id is set. Prefer configuring those
// settings (docs/MODEL_CATALOG.md) so this string is never hit in prod.
const DefaultEntityExtractionModel = "openrouter/deepseek/deepseek-v4-flash"

// httpLLMClient implements llmClient against an OpenAI-compatible
// /v1/chat/completions endpoint (Bifrost in production, an httptest
// server in unit tests). It is the only file in this package that
// imports "net/http"; the rest stay pure-function so unit tests do
// not need to stand up an HTTP server.
//
// The transport is intentionally minimal: 90 second timeout per
// request, no retries (the worker decides retries via the runner's
// backoff loop — that way the policy lives in one place).
type httpLLMClient struct {
	endpoint string
	apiKey   string
	http     *http.Client
}

// newHTTPLLMClient builds a client. The baseURL is the OpenAI-compatible
// root (e.g. "http://bifrost:8080/v1"); we append /chat/completions.
// apiKey may be empty — the caller (worker constructor) is responsible
// for refusing to create a client with no key. Exported as
// NewHTTPLLMClient so the jobs worker can construct one at startup.
func NewHTTPLLMClient(baseURL, apiKey string) LLMClient {
	endpoint := strings.TrimRight(baseURL, "/")
	if !strings.HasSuffix(endpoint, "/v1") {
		endpoint += "/v1"
	}
	return &httpLLMClient{
		endpoint: endpoint + "/chat/completions",
		apiKey:   apiKey,
		http:     &http.Client{Timeout: 90 * time.Second},
	}
}

// Complete is the single network round-trip. The request body is the
// OpenAI chat completions schema. We honor CompletionRequest.JSONMode
// by setting `response_format: {type: json_object}` (most providers
// support this; older models silently ignore it).
func (c *httpLLMClient) Complete(ctx context.Context, req CompletionRequest) (CompletionResponse, error) {
	messages := []map[string]string{}
	if s := strings.TrimSpace(req.SystemPrompt); s != "" {
		messages = append(messages, map[string]string{"role": "system", "content": s})
	}
	messages = append(messages, map[string]string{"role": "user", "content": req.UserPrompt})

	body := map[string]interface{}{
		"messages":    messages,
		"temperature": req.Temperature,
	}
	if strings.TrimSpace(req.Model) != "" {
		body["model"] = req.Model
	} else {
		// Last-resort Bifrost id when app_settings / graph_config omit an LLM.
		// Prefer wiring entity_extraction_llm_id (see docs/MODEL_CATALOG.md).
		body["model"] = DefaultEntityExtractionModel
	}
	if req.JSONMode {
		body["response_format"] = map[string]string{"type": "json_object"}
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return CompletionResponse{}, fmt.Errorf("textgraphsvc.httpLLMClient: marshal: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return CompletionResponse{}, fmt.Errorf("textgraphsvc.httpLLMClient: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.http.Do(httpReq)
	if err != nil {
		// Network errors and timeouts are transient; the worker should
		// retry. We wrap with errors.Is support so transient detection
		// in the worker is `!IsPermanent(err)`.
		return CompletionResponse{}, fmt.Errorf("textgraphsvc.httpLLMClient: do: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return CompletionResponse{}, fmt.Errorf("textgraphsvc.httpLLMClient: read: %w", err)
	}

	if resp.StatusCode >= 500 || resp.StatusCode == 429 {
		// Transient upstream failure. Wrap so IsPermanent(err) returns
		// false and the worker retries with backoff.
		return CompletionResponse{}, perm(
			fmt.Errorf("textgraphsvc.httpLLMClient: upstream %d: %s", resp.StatusCode, truncateForLog(respBody)),
			errTransientUpstream)
	}
	if resp.StatusCode >= 400 {
		// Client error — sending a bad prompt is permanent. The worker
		// goes to DLQ.
		return CompletionResponse{}, perm(
			fmt.Errorf("textgraphsvc.httpLLMClient: client error %d: %s", resp.StatusCode, truncateForLog(respBody)),
			errClientUpstream)
	}

	// Parse the OpenAI chat completion response.
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage *struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return CompletionResponse{}, fmt.Errorf("textgraphsvc.httpLLMClient: decode response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return CompletionResponse{}, perm(errors.New("textgraphsvc.httpLLMClient: empty choices"), errClientUpstream)
	}
	out := CompletionResponse{
		Content: parsed.Choices[0].Message.Content,
	}
	if parsed.Usage != nil {
		out.TokensIn = parsed.Usage.PromptTokens
		out.TokensOut = parsed.Usage.CompletionTokens
	}
	if strings.EqualFold(parsed.Choices[0].FinishReason, "length") {
		out.Truncated = true
	}
	return out, nil
}

// Two more sentinels for transport-layer failures. They are local to
// this file so the extractor core doesn't import them, but they share
// IsPermanent's treatment (transient vs permanent).
var (
	errTransientUpstream = errors.New("textgraphsvc: transient upstream failure")
	errClientUpstream    = errors.New("textgraphsvc: client upstream failure")
)

// truncateForLog keeps error messages short for the DLQ.
func truncateForLog(b []byte) string {
	const max = 256
	if len(b) <= max {
		return string(b)
	}
	return string(b[:max]) + "...(truncated)"
}
