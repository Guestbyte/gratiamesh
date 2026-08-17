package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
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
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader([]byte(`{`)))
	rec := httptest.NewRecorder()
	CreateResponse(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestCreateResponse_ModelRequired_400(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader([]byte(`{"input":"hi"}`)))
	rec := httptest.NewRecorder()
	CreateResponse(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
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
