package websearch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gratia/internal/metrics"

	"github.com/google/uuid"
)

// Run executes a governed search for one tool instance.
func Run(ctx context.Context, toolID uuid.UUID, cfg Config, query string, maxResultsArg int) (Response, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return Response{}, fmt.Errorf("query is required")
	}
	cfg.normalize()
	if err := cfg.Validate(true); err != nil {
		return Response{}, err
	}
	maxResults := cfg.MaxResults
	if maxResultsArg > 0 && maxResultsArg < maxResults {
		maxResults = maxResultsArg
	}
	if _, err := ConsumeQuota(ctx, toolID, cfg.DailyCap); err != nil {
		if errors.Is(err, ErrQuotaExceeded) {
			metrics.IncWebSearch(cfg.Provider, "quota_exceeded")
		} else {
			metrics.IncWebSearch(cfg.Provider, "error")
		}
		return Response{}, err
	}
	key, err := cfg.OpenAPIKey(ctx)
	if err != nil {
		metrics.IncWebSearch(cfg.Provider, "error")
		return Response{}, err
	}
	p, err := providerFor(cfg.Provider)
	if err != nil {
		metrics.IncWebSearch(cfg.Provider, "error")
		return Response{}, err
	}
	resp, err := p.Search(ctx, SearchRequest{
		Query: query, MaxResults: maxResults, APIKey: key, TimeoutMS: cfg.TimeoutMS,
	})
	if err != nil {
		metrics.IncWebSearch(cfg.Provider, "error")
		return Response{}, err
	}
	resp.Query = query
	resp.Provider = cfg.Provider
	resp.Results = filterResults(cfg, resp.Results)
	if len(resp.Results) > maxResults {
		resp.Results = resp.Results[:maxResults]
	}
	metrics.IncWebSearch(cfg.Provider, "ok")
	return resp, nil
}

// MarshalResponse encodes the tool result JSON.
func MarshalResponse(resp Response) (string, error) {
	b, err := json.Marshal(resp)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
