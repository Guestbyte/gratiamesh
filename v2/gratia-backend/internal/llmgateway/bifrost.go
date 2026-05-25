package llmgateway

import (
	"bytes"
	"context"
	"encoding/json"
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

func (c *BifrostClient) withCache(cache ModelCache) *BifrostClient {
	c.cache = cache
	return c
}

func (c *BifrostClient) doRequest(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	ctx, span := observability.StartSpan(ctx, "bifrost.request",
		attribute.String("bifrost.method", method),
		attribute.String("bifrost.path", path),
	)
	defer span.End()

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		span.RecordError(err)
		return nil, fmt.Errorf("create request: %w", err)
	}
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}

	op := func() (*http.Response, error) {
		return c.http.Do(req)
	}

	notify := func(err error, d time.Duration) {
		if err != nil {
			span.RecordError(err)
		}
	}

	resp, err := backoff.RetryNotifyWithData(op, backoff.NewExponentialBackOff(backoff.WithMaxElapsedTime(30*time.Second)), notify)
	if err != nil {
		span.RecordError(err)
		return nil, fmt.Errorf("bifrost request failed: %w", err)
	}
	span.SetAttributes(attribute.Int("bifrost.status_code", resp.StatusCode))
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
	ctx, span := observability.StartSpan(ctx, "bifrost.chat_completions",
		attribute.String("bifrost.model", req.Model),
		attribute.Bool("bifrost.stream", req.Stream),
	)
	defer span.End()

	body, err := json.Marshal(req)
	if err != nil {
		span.RecordError(err)
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	resp, err := c.doRequest(ctx, http.MethodPost, "/v1/chat/completions", body)
	if err != nil {
		span.RecordError(err)
		return nil, fmt.Errorf("chat completions: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		err := fmt.Errorf("chat completions: status %d: %s", resp.StatusCode, body)
		span.RecordError(err)
		return nil, err
	}

	span.SetAttributes(attribute.Int("bifrost.status_code", resp.StatusCode))
	return resp.Body, nil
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
