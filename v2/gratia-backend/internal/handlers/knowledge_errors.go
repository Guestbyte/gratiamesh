package handlers

import (
	"errors"
	"net/http"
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

func friendlyEmbeddingError(err error) string {
	s := strings.ToLower(err.Error())
	switch {
	case strings.Contains(s, "api key not valid"), strings.Contains(s, "invalid api key"), strings.Contains(s, "api_key"):
		return "Embedding failed: the API key on the embedding LLM is invalid. Open LLMs, edit the Gemini embedding model, set a valid API key, save, then reindex."
	case strings.Contains(s, "embedder not configured"), strings.Contains(s, "bifrost client not available"):
		return "Embedding service is not configured. Check that Bifrost is running and the collection has an embedding LLM assigned."
	case strings.Contains(s, "not an embedding model"):
		return err.Error()
	default:
		return "Embeddings failed via Bifrost. Check the embedding LLM (provider, model name, API key) and Bifrost logs."
	}
}
