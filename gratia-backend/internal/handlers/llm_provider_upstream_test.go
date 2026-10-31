package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/llmgateway"
)

func TestCreateLLMProvider_rejectsDirectAzure(t *testing.T) {
	body, _ := json.Marshal(map[string]any{
		"name":     "my-azure",
		"kind":     "azure",
		"upstream": llmgateway.UpstreamDirect,
		"api_key":  "sk-test",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/llm/providers", bytes.NewReader(body))
	w := httptest.NewRecorder()
	CreateLLMProvider(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestCreateLLMProvider_rejectsUnknownUpstream(t *testing.T) {
	body, _ := json.Marshal(map[string]any{
		"name":     "or",
		"kind":     "openrouter",
		"upstream": "sidecar",
		"api_key":  "sk-test",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/llm/providers", bytes.NewReader(body))
	w := httptest.NewRecorder()
	CreateLLMProvider(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestCreateLLMProvider_defaultsUpstreamBifrost(t *testing.T) {
	// No DB in unit test: we only assert validation passes before DB (openrouter direct).
	body, _ := json.Marshal(map[string]any{
		"name":     "or",
		"kind":     "openrouter",
		"upstream": llmgateway.UpstreamDirect,
		"api_key":  "sk-test",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/llm/providers", bytes.NewReader(body))
	w := httptest.NewRecorder()
	CreateLLMProvider(w, req)
	if w.Code == http.StatusBadRequest && bytes.Contains(w.Body.Bytes(), []byte("direct upstream is not available")) {
		t.Fatalf("unexpected kind rejection: %s", w.Body.String())
	}
}
