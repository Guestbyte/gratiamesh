package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"gratia/internal/httpx"
	"gratia/internal/knowledgesvc"
)

// writeKnowledgeEmbeddingError maps Bifrost/embedding failures to 502 with a clear message.
func writeKnowledgeEmbeddingError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, knowledgesvc.ErrEmbeddingUnavailable) || strings.Contains(err.Error(), "embeddings:") {
		httpx.WriteError(w, http.StatusBadGateway, friendlyEmbeddingError(err))
		return true
	}
	return false
}

// embedderDimRegex extracts the actual returned dimension count from the
// embedder boundary check error, e.g. `returned 18432 dimensions`.
var embedderDimRegex = regexp.MustCompile(`returned (\d+) dimensions`)

func friendlyEmbeddingError(err error) string {
	raw := err.Error()
	s := strings.ToLower(raw)
	switch {
	case strings.Contains(s, "api key not valid"), strings.Contains(s, "invalid api key"), strings.Contains(s, "api_key"):
		return "Embedding failed: the API key on the embedding LLM is invalid. Open LLMs, edit the embedding model, set a valid API key, save, then reindex."
	case strings.Contains(s, "embedder not configured"), strings.Contains(s, "bifrost client not available"):
		return "Embedding service is not configured. Check that Bifrost is running and the collection has an embedding LLM assigned."
	case strings.Contains(s, "not an embedding model"):
		return raw
	case strings.Contains(s, "dimensions") && (strings.Contains(s, "16000") || strings.Contains(s, "pgvector") || strings.Contains(s, "54000")):
		dim := ""
		if m := embedderDimRegex.FindStringSubmatch(raw); len(m) == 2 {
			dim = m[1]
		}
		return oversizedEmbeddingMessage(dim)
	case strings.Contains(s, "resource not found"), strings.Contains(s, "status 404"):
		return "Embedding failed: the model id was rejected by the upstream API (404). Verify the LLM's provider/model_name matches what the provider expects."
	default:
		return "Embeddings failed via Bifrost. Check the embedding LLM (provider, model name, API key) and Bifrost logs. Raw: " + raw
	}
}

// oversizedEmbeddingMessage explains the >16000-dim failure. Real embedding
// models return 384-3072 dims, so a value this large means the configured
// LLM is not actually an embedding model (e.g. a chat model was selected),
// or the gateway is returning a malformed/concatenated payload. The user's
// best move is to pick a known embedding model from the catalogue, not to
// chase provider changes blindly.
func oversizedEmbeddingMessage(dim string) string {
	const advice = "Real embedding models return 384-3072 dims, so this value means the configured model is not actually an embedding model (a chat model was likely selected) or the gateway returned a malformed payload. " +
		"Open LLMs, edit this embedding LLM, and pick a known embedding model — e.g. openai/text-embedding-3-small (1536), openai/text-embedding-3-large (3072), google/gemini-embedding-001 (3072), or qwen/qwen3-embedding-4b (2560). " +
		"Save, then reindex."
	if dim != "" {
		return fmt.Sprintf("Embedding failed: the upstream returned %s-dim vectors (pgvector's hard limit is 16000). %s", dim, advice)
	}
	return "Embedding failed: the upstream returned vectors larger than pgvector's 16000-dim limit. " + advice
}
