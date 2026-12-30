package llmgateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/pgvector/pgvector-go"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/semaphore"
)

// BifrostEmbedder calls OpenAI-compatible /v1/embeddings via Bifrost.
type BifrostEmbedder struct {
	client     *BifrostClient
	model      string
	compliance LLMComplianceMeta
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
		return ""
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

// EmbedBatchSize is the number of texts per /v1/embeddings call.
// Keep this modest: large batches against slow embedding models (e.g. qwen3-embedding-8b
// via OpenRouter) hit Bifrost's provider request timeout (often 30s default).
const EmbedBatchSize = 8

const embedBatchRetries = 5

func (e *BifrostEmbedder) EmbedBatch(ctx context.Context, texts []string) ([]pgvector.Vector, error) {
	if e == nil || e.client == nil {
		return nil, fmt.Errorf("embedder not configured")
	}
	if strings.TrimSpace(e.model) == "" {
		return nil, fmt.Errorf("embedding model not configured")
	}
	if len(texts) == 0 {
		return nil, nil
	}

	redactions := 0
	if e.compliance.MaskPII {
		scrubber := NewPIIScrubber()
		masked := make([]string, len(texts))
		for i, t := range texts {
			masked[i] = scrubber.Mask(t)
		}
		texts = masked
		redactions = scrubber.Count()
	}
	if len(texts) <= EmbedBatchSize {
		vecs, err := e.embedBatchSingleWithRetry(ctx, texts)
		st := "ok"
		if err != nil {
			st = "error"
		}
		RecordLLMCallAudit(ctx, e.compliance, "embeddings", e.model, "", st, redactions)
		return vecs, err
	}

	numBatches := (len(texts) + EmbedBatchSize - 1) / EmbedBatchSize
	results := make([][]pgvector.Vector, numBatches)
	parallel := EmbedParallelLimit(ctx)
	sem := semaphore.NewWeighted(parallel)

	// Use Group (not WithContext): a failed batch must not cancel siblings mid-read
	// (that surfaces as "unexpected EOF" on Decode/ReadAll).
	var g errgroup.Group
	var mu sync.Mutex
	var firstErr error

	for i := 0; i < numBatches; i++ {
		i := i
		start := i * EmbedBatchSize
		end := start + EmbedBatchSize
		if end > len(texts) {
			end = len(texts)
		}
		g.Go(func() error {
			if err := sem.Acquire(ctx, 1); err != nil {
				return err
			}
			defer sem.Release(1)

			vecs, err := e.embedBatchSingleWithRetry(ctx, texts[start:end])
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return err
			}
			results[i] = vecs
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		if firstErr != nil {
			return nil, firstErr
		}
		return nil, err
	}

	out := make([]pgvector.Vector, 0, len(texts))
	for i := 0; i < numBatches; i++ {
		out = append(out, results[i]...)
	}
	if err := validateEmbeddingBatch(out, e.model); err != nil {
		RecordLLMCallAudit(ctx, e.compliance, "embeddings", e.model, "", "error", redactions)
		return nil, err
	}
	RecordLLMCallAudit(ctx, e.compliance, "embeddings", e.model, "", "ok", redactions)
	return out, nil
}

func (e *BifrostEmbedder) embedBatchSingleWithRetry(ctx context.Context, texts []string) ([]pgvector.Vector, error) {
	var last error
	for attempt := 0; attempt < embedBatchRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		vecs, err := e.embedBatchSingle(ctx, texts)
		if err == nil {
			return vecs, nil
		}
		last = err
		if !isTransientEmbedError(err) || attempt == embedBatchRetries-1 {
			return nil, err
		}
		// Exponential backoff: 500ms, 1s, 2s.
		delay := time.Duration(500<<attempt) * time.Millisecond
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
	}
	return nil, last
}

func isTransientEmbedError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "unexpected eof"),
		strings.Contains(msg, "connection reset"),
		strings.Contains(msg, "connection refused"),
		strings.Contains(msg, "broken pipe"),
		strings.Contains(msg, "i/o timeout"),
		strings.Contains(msg, "request timed out"),
		strings.Contains(msg, "request_timed_out"),
		strings.Contains(msg, "status 502"),
		strings.Contains(msg, "status 503"),
		strings.Contains(msg, "status 504"),
		strings.Contains(msg, "status 529"),
		strings.Contains(msg, "status 429"):
		return true
	default:
		return false
	}
}

func (e *BifrostEmbedder) embedBatchSingle(ctx context.Context, texts []string) ([]pgvector.Vector, error) {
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
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("embeddings: status %d: %s", resp.StatusCode, raw)
	}
	var result struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
			Index     int       `json:"index"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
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
