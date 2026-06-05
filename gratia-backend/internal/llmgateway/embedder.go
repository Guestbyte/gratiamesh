package llmgateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/pgvector/pgvector-go"
	"golang.org/x/sync/errgroup"
)

// BifrostEmbedder calls OpenAI-compatible /v1/embeddings via Bifrost.
type BifrostEmbedder struct {
	client *BifrostClient
	model  string
}

// NewBifrostEmbedderFromBase builds an embedder from a Bifrost base URL.
func NewBifrostEmbedderFromBase(baseURL, model string) *BifrostEmbedder {
	gw := NewBifrostClient(baseURL)
	client, ok := gw.(*BifrostClient)
	if !ok || client == nil {
		return nil
	}
	return NewBifrostEmbedder(client, model)
}

func NewBifrostEmbedder(client *BifrostClient, model string) *BifrostEmbedder {
	if client == nil {
		return nil
	}
	return &BifrostEmbedder{client: client, model: NormalizeBifrostEmbeddingModel(model)}
}

// NormalizeBifrostEmbeddingModel keeps provider/model for Bifrost and strips only a trailing
// dimension suffix (e.g. openai/text-embedding-3-small/1536 → openai/text-embedding-3-small).
func NormalizeBifrostEmbeddingModel(model string) string {
	model = strings.TrimSpace(model)
	if model == "" {
		return "openai/text-embedding-3-small"
	}
	if i := strings.LastIndex(model, "/"); i > 0 {
		suffix := model[i+1:]
		if len(suffix) <= 4 && strings.Trim(suffix, "0123456789") == "" {
			model = model[:i]
		}
	}
	if strings.Contains(model, "/") {
		return model
	}
	return "openai/" + model
}

func (e *BifrostEmbedder) Embed(ctx context.Context, text string) (pgvector.Vector, error) {
	batch, err := e.EmbedBatch(ctx, []string{text})
	if err != nil {
		return pgvector.Vector{}, err
	}
	if len(batch) == 0 {
		return pgvector.Vector{}, fmt.Errorf("empty embedding response")
	}
	return batch[0], nil
}

func (e *BifrostEmbedder) EmbedBatch(ctx context.Context, texts []string) ([]pgvector.Vector, error) {
	if e == nil || e.client == nil {
		return nil, fmt.Errorf("embedder not configured")
	}
	if len(texts) == 0 {
		return nil, nil
	}

	const batchSize = 50
	if len(texts) <= batchSize {
		return e.embedBatchSingle(ctx, texts, 0)
	}

	// Partition into batches and call in parallel.
	numBatches := (len(texts) + batchSize - 1) / batchSize
	results := make([][]pgvector.Vector, numBatches)
	var mu sync.Mutex
	var firstErr error

	g, ctx := errgroup.WithContext(ctx)
	for i := 0; i < numBatches; i++ {
		i := i
		start := i * batchSize
		end := start + batchSize
		if end > len(texts) {
			end = len(texts)
		}
		g.Go(func() error {
			vecs, err := e.embedBatchSingle(ctx, texts[start:end], start)
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return err
			}
			mu.Lock()
			results[i] = vecs
			mu.Unlock()
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return nil, firstErr
	}

	// Flatten results preserving order.
	out := make([]pgvector.Vector, 0, len(texts))
	for i := 0; i < numBatches; i++ {
		out = append(out, results[i]...)
	}
	if err := validateEmbeddingBatch(out, e.model); err != nil {
		return nil, err
	}
	return out, nil
}

func (e *BifrostEmbedder) embedBatchSingle(ctx context.Context, texts []string, globalOffset int) ([]pgvector.Vector, error) {
	body, err := json.Marshal(map[string]interface{}{
		"model": e.model,
		"input": texts,
	})
	if err != nil {
		return nil, err
	}
	resp, err := e.client.doRequest(ctx, http.MethodPost, "/v1/embeddings", body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("embeddings: status %d: %s", resp.StatusCode, b)
	}
	var result struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
			Index     int       `json:"index"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	if len(result.Data) < len(texts) {
		return nil, fmt.Errorf("embedding model %q returned %d embeddings for %d inputs",
			e.model, len(result.Data), len(texts))
	}
	out := make([]pgvector.Vector, len(texts))
	for _, d := range result.Data {
		if d.Index < 0 || d.Index >= len(out) {
			continue
		}
		if dim := len(d.Embedding); dim > pgvectorMaxDim {
			return nil, fmt.Errorf("embedding model %q returned %d dimensions (pgvector max is %d); pick a smaller embedding model or one that supports Matryoshka truncation",
				e.model, dim, pgvectorMaxDim)
		}
		out[d.Index] = pgvector.NewVector(d.Embedding)
	}
	return out, nil
}

// validateEmbeddingBatch rejects zero-length vectors before pgvector upsert.
func validateEmbeddingBatch(vectors []pgvector.Vector, model string) error {
	var empty []int
	for i, v := range vectors {
		if len(v.Slice()) == 0 {
			empty = append(empty, i)
		}
	}
	if len(empty) == 0 {
		return nil
	}
	if len(empty) > 8 {
		return fmt.Errorf("embedding model %q: %d empty vectors (first indices: %v)", model, len(empty), empty[:8])
	}
	return fmt.Errorf("embedding model %q: empty vectors at indices %v", model, empty)
}

// pgvectorMaxDim is the upper bound enforced by the pgvector extension
// (Postgres errors with SQLSTATE 54000 above this). Validating it at the
// embedder boundary keeps the failure message close to the root cause
// (the LLM returned an oversized vector) instead of bubbling up a
// cryptic SQL error from the upsert.
const pgvectorMaxDim = 16000
