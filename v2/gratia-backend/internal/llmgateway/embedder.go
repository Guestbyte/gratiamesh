package llmgateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/pgvector/pgvector-go"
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
	out := make([]pgvector.Vector, len(texts))
	for _, d := range result.Data {
		if d.Index >= 0 && d.Index < len(out) {
			out[d.Index] = pgvector.NewVector(d.Embedding)
		}
	}
	return out, nil
}
