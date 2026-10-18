//go:build integration

package handlers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/handlers"
)

// TestHealthHandler requires the full boot environment (Bifrost + Tika +
// SeaweedFS reachable, db.Pool initialized by the suite). Marked with
// build tag 'integration'; run with:
//
//	go test -tags=integration ./internal/handlers/...
//
// or short-circuit at the unit level with `go test -short`.
func TestHealthHandler(t *testing.T) {
	if testing.Short() {
		t.Skip("requires external services (bifrost, tika)")
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rr := httptest.NewRecorder()

	handlers.Health(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["status"] != "ok" {
		t.Fatalf("expected status ok, got %v", resp["status"])
	}
}
