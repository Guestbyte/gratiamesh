package llmgateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/cenkalti/backoff/v4"
	"go.opentelemetry.io/otel/attribute"
	"gratia/internal/observability"
)

func BifrostHTTPBase() string {
	for _, k := range []string{"BIFROST_BASE_URL", "BIFROST_URL"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return strings.TrimRight(v, "/")
		}
	}
	return "http://bifrost:8080"
}

type BifrostClient struct {
	baseURL string
	http    *http.Client
	apiKey  string
	cache   ModelCache
	breaker *CircuitBreaker
}

func NewBifrostClient(baseURL string) Gateway {
	return NewBifrostClientWithHTTP(baseURL, http.DefaultClient)
}

func NewBifrostClientWithHTTP(baseURL string, httpClient *http.Client) Gateway {
	if baseURL == "" {
		baseURL = BifrostHTTPBase()
	}
	return &BifrostClient{
		baseURL: baseURL,
		http:    httpClient,
	}
}

// BaseURL returns the OpenAI-compatible API root (without trailing slash).
func (c *BifrostClient) BaseURL() string {
	if c == nil {
		return ""
	}
	return strings.TrimRight(c.baseURL, "/")
}

// APIKey returns the bearer token used on upstream requests, if any.
func (c *BifrostClient) APIKey() string {
	if c == nil {
		return ""
	}
	return c.apiKey
}

func (c *BifrostClient) withCache(cache ModelCache) *BifrostClient {
	c.cache = cache
	return c
}

func (c *BifrostClient) doRequest(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	if rest, ok := strings.CutPrefix(path, "/api/providers/"); ok {
		name, _, _ := strings.Cut(rest, "/")
		if strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("bifrost request: provider is required")
		}
	}
	ctx, span := observability.StartSpan(ctx, "bifrost.request",
		attribute.String("bifrost.method", method),
		attribute.String("bifrost.path", path),
		attribute.String("langsmith.span.kind", "llm"),
	)
	defer span.End()

	resp, err := c.executeHTTP(ctx, method, path, body)
	if err != nil {
		span.RecordError(err)
		return nil, err
	}
	span.SetAttributes(attribute.Int("bifrost.status_code", resp.StatusCode))
	return resp, nil
}

func (c *BifrostClient) executeHTTP(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	if err := AcquireUpstream(ctx); err != nil {
		return nil, err
	}
	defer ReleaseUpstream()

	if isPoolAttempt(ctx) {
		req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("create request: %w", err)
		}
		if c.apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+c.apiKey)
		}
		if len(body) > 0 {
			req.Header.Set("Content-Type", "application/json")
		}
		return c.http.Do(req)
	}

	breaker := c.breaker
	if breaker == nil {
		breaker = currentCircuitBreaker(ctx)
	}
	op := func() (*http.Response, error) {
		if !breaker.Allow(time.Now()) {
			return nil, backoff.Permanent(ErrCircuitOpen)
		}
		// Rebuild the request each attempt: http.Request body is single-use.
		req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bytes.NewReader(body))
		if err != nil {
			return nil, backoff.Permanent(fmt.Errorf("create request: %w", err))
		}
		if c.apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+c.apiKey)
		}
		if len(body) > 0 {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := c.http.Do(req)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return nil, backoff.Permanent(err)
			}
			breaker.RecordFailure(time.Now())
			return nil, err
		}
		if resp.StatusCode >= http.StatusInternalServerError {
			breaker.RecordFailure(time.Now())
		} else {
			breaker.RecordSuccess(time.Now())
		}
		return resp, nil
	}

	bo := backoff.NewExponentialBackOff(backoff.WithMaxElapsedTime(90 * time.Second))
	resp, err := backoff.RetryNotifyWithData(op, bo, func(err error, d time.Duration) {})
	if err != nil {
		return nil, fmt.Errorf("bifrost request failed: %w", err)
	}
	return resp, nil
}

func (c *BifrostClient) ListModels(ctx context.Context) ([]Model, error) {
	if c.cache != nil {
		if cached, ok := c.cache.Get("models"); ok {
			return cached, nil
		}
	}

	resp, err := c.doRequest(ctx, http.MethodGet, "/v1/models", nil)
	if err != nil {
		return nil, fmt.Errorf("list models: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("list models: status %d: %s", resp.StatusCode, body)
	}

	var result struct {
		Data []Model `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode models: %w", err)
	}

	if c.cache != nil {
		c.cache.Set("models", result.Data, 60*time.Second)
	}
	return result.Data, nil
}

func (c *BifrostClient) EnsureProvider(ctx context.Context, p ProviderSpec) error {
	if strings.TrimSpace(p.Provider) == "" {
		return fmt.Errorf("ensure provider: provider is required")
	}
	// Bifrost v1.5 only instantiates its built-in provider set; any other
	// name must be declared as a custom provider with a supported base
	// type, otherwise every key write fails with "unsupported provider".
	if p.CustomProviderConfig == nil && !isBifrostBuiltinProvider(p.Provider) {
		base := p.Provider
		if p.BaseProviderType != "" {
			base = p.BaseProviderType
		}
		p.CustomProviderConfig = &CustomProviderConfig{
			BaseProviderType: bifrostBaseProviderType(base),
		}
	}
	body, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("marshal provider: %w", err)
	}

	resp, err := c.doRequest(ctx, http.MethodPost, "/api/providers", body)
	if err != nil {
		return fmt.Errorf("ensure provider: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusConflict {
		// Provider already registered in Bifrost — OK for sync.
		if c.cache != nil {
			c.cache.Invalidate("models")
		}
		return nil
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("ensure provider: status %d: %s", resp.StatusCode, body)
	}

	if c.cache != nil {
		c.cache.Invalidate("models")
	}
	return nil
}

func (c *BifrostClient) DeleteProvider(ctx context.Context, name string) error {
	resp, err := c.doRequest(ctx, http.MethodDelete, "/api/providers/"+name, nil)
	if err != nil {
		return fmt.Errorf("delete provider: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusNotFound {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("delete provider: status %d: %s", resp.StatusCode, body)
	}

	if c.cache != nil {
		c.cache.Invalidate("models")
	}
	return nil
}

func (c *BifrostClient) ChatCompletions(ctx context.Context, req ChatRequest) (io.ReadCloser, error) {
	ctx, span := observability.StartSpan(ctx, "bifrost.request",
		attribute.String("bifrost.method", http.MethodPost),
		attribute.String("bifrost.path", "/v1/chat/completions"),
		attribute.String("gen_ai.request.model", req.Model),
		attribute.String("gen_ai.system", "bifrost"),
		attribute.String("langsmith.span.kind", "llm"),
		attribute.Bool("bifrost.stream", req.Stream),
	)
	defer span.End()

	promptMsgs := chatRequestMessagesForTrace(req.Messages)
	promptJSON := observability.PromptJSONFromChatMessages(promptMsgs)

	body, err := json.Marshal(req)
	if err != nil {
		span.RecordError(err)
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	resp, err := c.executeHTTP(ctx, http.MethodPost, "/v1/chat/completions", body)
	if err != nil {
		span.RecordError(err)
		return nil, fmt.Errorf("chat completions: %w", err)
	}

	respBody, readErr := io.ReadAll(resp.Body)
	resp.Body.Close()
	if readErr != nil {
		span.RecordError(readErr)
		return nil, fmt.Errorf("read chat completions: %w", readErr)
	}

	if resp.StatusCode != http.StatusOK {
		err := &UpstreamHTTPError{
			StatusCode: resp.StatusCode,
			RetryAfter: ParseRetryAfter(resp.Header.Get("Retry-After"), time.Now()),
			Body:       string(respBody),
			Op:         "chat completions",
		}
		span.RecordError(err)
		return nil, err
	}

	completionJSON, promptTokens, completionTokens := observability.CompletionJSONFromChatResponse(respBody)
	observability.AnnotateGeneration(span, req.Model, promptJSON, completionJSON, promptTokens, completionTokens)
	span.SetAttributes(attribute.Int("bifrost.status_code", resp.StatusCode))

	return io.NopCloser(bytes.NewReader(respBody)), nil
}

func chatRequestMessagesForTrace(msgs []ChatMessage) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, map[string]interface{}{
			"role":    m.Role,
			"content": m.Content,
		})
	}
	return out
}

func (c *BifrostClient) Usage(ctx context.Context, since time.Time) (UsageReport, error) {
	url := fmt.Sprintf("/api/usage?since=%s", since.Format(time.RFC3339))
	resp, err := c.doRequest(ctx, http.MethodGet, url, nil)
	if err != nil {
		return UsageReport{}, fmt.Errorf("usage: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return UsageReport{}, fmt.Errorf("usage: status %d: %s", resp.StatusCode, body)
	}

	var report UsageReport
	if err := json.NewDecoder(resp.Body).Decode(&report); err != nil {
		return UsageReport{}, fmt.Errorf("decode usage: %w", err)
	}
	return report, nil
}
