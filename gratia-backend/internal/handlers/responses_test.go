package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gratia/internal/db"
	"gratia/internal/llmmock"

	"github.com/google/uuid"
)

func TestCreateResponse_NoAuth_401(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader([]byte(`{"model":"x","input":"hi"}`)))
	rec := httptest.NewRecorder()
	CreateResponse(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestCreateResponse_InvalidJSON_400(t *testing.T) {
	rec := httptest.NewRecorder()
	CreateResponse(rec, responsesRequest(http.MethodPost, "/v1/responses", bytes.NewReader([]byte(`{`)), uuid.New()))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestCreateResponse_ModelRequired_400(t *testing.T) {
	rec := httptest.NewRecorder()
	CreateResponse(rec, responsesRequest(http.MethodPost, "/v1/responses", bytes.NewReader([]byte(`{"input":"hi"}`)), uuid.New()))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestCreateResponse_ToolsInBody_400(t *testing.T) {
	rec := httptest.NewRecorder()
	body := []byte(`{"model":"x","input":"hi","tools":[{"type":"function"}]}`)
	CreateResponse(rec, responsesRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body), uuid.New()))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "tools") {
		t.Fatalf("expected tools error, got %s", rec.Body.String())
	}
}

func TestParseResponsesRequestShape(t *testing.T) {
	var body struct {
		Model string `json:"model"`
	}
	_ = json.Unmarshal([]byte(`{"model":"my-llm","input":"a"}`), &body)
	if body.Model != "my-llm" {
		t.Fatal(body.Model)
	}
}

func TestCreateResponse_UnknownModel_400(t *testing.T) {
	userID := testUserID(t)
	rec := httptest.NewRecorder()
	body := []byte(`{"model":"nonexistent-resp-model-xyz","input":"hi"}`)
	CreateResponse(rec, responsesRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body), userID))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestCreateResponse_LLMOK_200(t *testing.T) {
	userID := testUserID(t)
	queries := db.New(db.Pool)
	llm := createTestLLM(t, queries, uuid.New().String()[:8])
	withMockBifrost(t, llmmock.WithResponse("hello responses"))

	rec := httptest.NewRecorder()
	payload := []byte(`{"model":"` + llm.Name + `","input":"ping","max_output_tokens":32}`)
	CreateResponse(rec, responsesRequest(http.MethodPost, "/v1/responses", bytes.NewReader(payload), userID))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Object string `json:"object"`
		Output []struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Object != "response" {
		t.Fatalf("object=%q", resp.Object)
	}
	found := false
	for _, o := range resp.Output {
		for _, c := range o.Content {
			if strings.Contains(c.Text, "hello") {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("expected mock text in output: %s", rec.Body.String())
	}
}

func TestCreateResponse_LLMStream_200(t *testing.T) {
	userID := testUserID(t)
	queries := db.New(db.Pool)
	llm := createTestLLM(t, queries, uuid.New().String()[:8])
	withMockBifrost(t, llmmock.WithResponse("streamed text"))

	rec := httptest.NewRecorder()
	payload := []byte(`{"model":"` + llm.Name + `","input":"ping","stream":true}`)
	CreateResponse(rec, responsesRequest(http.MethodPost, "/v1/responses", bytes.NewReader(payload), userID))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("content-type=%q", ct)
	}
	if !strings.Contains(rec.Body.String(), "response.completed") {
		t.Fatalf("expected SSE completed event, got %q", rec.Body.String())
	}
}
