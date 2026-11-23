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

	"gratia/internal/retrieval"

	"github.com/cloudwego/eino/schema"
)

// CohereReranker calls the Cohere /v1/rerank endpoint directly. The
// implementation is intentionally minimal: one HTTP round-trip per
// Rerank call, no caching. When COHERE_API_KEY is empty the reranker
// falls back to retrieval.NoopReranker so callers can leave it wired
// in environments without a Cohere key.
//
// Reference: https://docs.cohere.com/reference/rerank
type CohereReranker struct {
	apiKey  string
	model   string
	baseURL string
	client  *http.Client
}

// NewCohereReranker builds a Cohere-backed Reranker. Returns the
// NoopReranker when apiKey is empty so the caller doesn't need to
// branch on environment.
func NewCohereReranker(apiKey, model string) retrieval.Reranker {
	if strings.TrimSpace(apiKey) == "" {
		return retrieval.NoopReranker{}
	}
	if strings.TrimSpace(model) == "" {
		model = "rerank-v3.5"
	}
	return &CohereReranker{
		apiKey:  apiKey,
		model:   model,
		baseURL: "https://api.cohere.com",
		client:  &http.Client{Timeout: 30 * time.Second},
	}
}

// NewCohereRerankerFromEnv is the convenience constructor used by
// BuildRetriever when wiring the retriever at startup.
func NewCohereRerankerFromEnv() retrieval.Reranker {
	return NewCohereReranker(
		os.Getenv("COHERE_API_KEY"),
		os.Getenv("COHERE_RERANK_MODEL"),
	)
}

// NewCohereRerankerForTest builds a Cohere-backed Reranker pointing at
// the given base URL. Test-only; production callers use
// NewCohereRerankerFromEnv.
func NewCohereRerankerForTest(apiKey, model, baseURL string) retrieval.Reranker {
	if strings.TrimSpace(apiKey) == "" {
		return retrieval.NoopReranker{}
	}
	if strings.TrimSpace(model) == "" {
		model = "rerank-v3.5"
	}
	return &CohereReranker{
		apiKey:  apiKey,
		model:   model,
		baseURL: baseURL,
		client:  &http.Client{Timeout: 30 * time.Second},
	}
}

type cohereRerankRequest struct {
	Documents []string `json:"documents"`
	Query     string   `json:"query"`
	TopN      int      `json:"top_n,omitempty"`
	Model     string   `json:"model"`
}

type cohereRerankResult struct {
	Index          int     `json:"index"`
	RelevanceScore float64 `json:"relevance_score"`
}

type cohereRerankResponse struct {
	Results []cohereRerankResult `json:"results"`
}

func (c *CohereReranker) Rerank(ctx context.Context, query string, docs []*schema.Document, topN int) ([]*schema.Document, error) {
	if c == nil || len(docs) == 0 {
		return docs, nil
	}
	if topN <= 0 {
		topN = len(docs)
	}
	if topN > len(docs) {
		topN = len(docs)
	}

	docTexts := make([]string, 0, len(docs))
	for _, d := range docs {
		if d == nil {
			docTexts = append(docTexts, "")
			continue
		}
		docTexts = append(docTexts, d.Content)
	}

	body, err := json.Marshal(cohereRerankRequest{
		Documents: docTexts,
		Query:     query,
		TopN:      topN,
		Model:     c.model,
	})
	if err != nil {
		return nil, fmt.Errorf("cohere rerank: marshal: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/rerank", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("cohere rerank: request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cohere rerank: http: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("cohere rerank: read: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cohere rerank: status %d: %s", resp.StatusCode, truncateForLog(respBody))
	}

	var parsed cohereRerankResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("cohere rerank: decode: %w", err)
	}

	out := make([]*schema.Document, 0, len(parsed.Results))
	for _, r := range parsed.Results {
		if r.Index < 0 || r.Index >= len(docs) {
			continue
		}
		d := docs[r.Index]
		if d.MetaData == nil {
			d.MetaData = map[string]any{}
		}
		d.MetaData["cohere_score"] = r.RelevanceScore
		out = append(out, d)
	}
	return out, nil
}

func truncateForLog(b []byte) string {
	const max = 256
	if len(b) <= max {
		return string(b)
	}
	return string(b[:max]) + "...(truncated)"
}
