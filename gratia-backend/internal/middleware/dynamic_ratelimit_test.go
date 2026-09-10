package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/db"
)

func TestExtractBearerOrCookie(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer token-123")
	if got := extractBearerOrCookie(req); got != "token-123" {
		t.Fatalf("expected bearer token, got %q", got)
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "gratia_access_token", Value: "cookie-123"})
	if got := extractBearerOrCookie(req); got != "cookie-123" {
		t.Fatalf("expected cookie token, got %q", got)
	}
}

func TestValidAuthTokenPresentRejectsInvalidBearer(t *testing.T) {
	prevPool := db.Pool
	db.Pool = nil
	defer func() { db.Pool = prevPool }()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer invalid")
	if validAuthTokenPresent(req) {
		t.Fatal("expected invalid bearer to not bypass rate limiting")
	}
}
