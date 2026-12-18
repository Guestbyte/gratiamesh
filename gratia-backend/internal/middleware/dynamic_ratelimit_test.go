package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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

func TestRateLimitDisabledByEnv(t *testing.T) {
	t.Setenv("GRATIA_RATE_LIMIT_ENABLED", "false")
	if !rateLimitDisabledByEnv() {
		t.Fatal("expected false env to disable")
	}
	t.Setenv("GRATIA_RATE_LIMIT_ENABLED", "true")
	if rateLimitDisabledByEnv() {
		t.Fatal("expected true env to keep enabled path")
	}
}

func TestValidAuthTokenPresentRejectsInvalidBearer(t *testing.T) {
	prevPool := db.Pool
	db.Pool = nil
	defer func() { db.Pool = prevPool }()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer invalid")
	if validAuthTokenPresent(req) {
		t.Fatal("expected invalid bearer to stay on the anonymous bucket")
	}
}

func TestAuthenticatedPerMinuteFloor(t *testing.T) {
	if got := authenticatedPerMinute(250); got != 1000 {
		t.Fatalf("default anon 250 should yield auth 1000, got %d", got)
	}
	if got := authenticatedPerMinute(400); got != 1600 {
		t.Fatalf("anon 400 should yield auth 1600, got %d", got)
	}
}

func TestMiddlewareLimitsValidSessionAndExemptsHealth(t *testing.T) {
	d := &DynamicRateLimiter{
		anon:    NewRateLimiter(2, time.Minute),
		authLim: NewRateLimiter(2, time.Minute),
		cfg:     dynamicRateConfig{enabled: true, perMinute: 2, authPerMinute: 2},
		resolve: func(r *http.Request) (string, bool) {
			if r.Header.Get("Authorization") == "Bearer good" {
				return "user-1", true
			}
			return "", false
		},
	}
	h := d.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	hit := func(path, auth string) int {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "203.0.113.10:1234"
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	if hit("/api/v1/version", "") != 200 || hit("/api/v1/version", "") != 200 {
		t.Fatal("anonymous requests under the limit should pass")
	}
	if hit("/api/v1/version", "") != http.StatusTooManyRequests {
		t.Fatal("anonymous request over the limit should be 429")
	}
	if hit("/health", "") != 200 {
		t.Fatal("health must stay exempt")
	}
	if hit("/api/v1/auth/me", "Bearer good") != 200 || hit("/api/v1/auth/me", "Bearer good") != 200 {
		t.Fatal("authenticated requests under the user ceiling should pass")
	}
	if hit("/api/v1/auth/me", "Bearer good") != http.StatusTooManyRequests {
		t.Fatal("valid session must no longer bypass the limiter")
	}
	if hit("/api/v1/version", "Bearer bad") != http.StatusTooManyRequests {
		t.Fatal("invalid bearer stays on the exhausted anonymous bucket")
	}
}
