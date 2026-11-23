package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gratia/internal/llmmock"

	"github.com/google/uuid"
)

func TestGetResponse_NoAuth_401(t *testing.T) {
	rec := httptest.NewRecorder()
	GetResponse(rec, responsesChiRequest(http.MethodGet, "/v1/responses/{id}", "resp_abc", nil, uuid.Nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestGetResponse_MissingID_400(t *testing.T) {
	rec := httptest.NewRecorder()
	GetResponse(rec, responsesChiRequest(http.MethodGet, "/v1/responses/{id}", "  ", nil, uuid.New()))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestGetResponse_BifrostPassthrough_200(t *testing.T) {
	withMockBifrost(t, llmmock.WithResponse("ignored"))
	userID := uuid.New()

	rec := httptest.NewRecorder()
	GetResponse(rec, responsesChiRequest(http.MethodGet, "/v1/responses/{id}", "mock_upstream_1", nil, userID))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["id"] != "mock_upstream_1" {
		t.Fatalf("id=%v", body["id"])
	}
}

func TestDeleteResponse_BifrostPassthrough_200(t *testing.T) {
	withMockBifrost(t)
	userID := uuid.New()

	rec := httptest.NewRecorder()
	DeleteResponse(rec, responsesChiRequest(http.MethodDelete, "/v1/responses/{id}", "mock_upstream_del", nil, userID))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"deleted":true`) {
		t.Fatalf("body=%s", rec.Body.String())
	}
}
