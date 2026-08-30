package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIKeyOnlyMiddleware_RejectsJWTShapedBearer(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := APIKeyOnlyMiddleware(nil)(next)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/t/x", nil)
	req.Header.Set("Authorization", "Bearer eyJhbGciOiJIUzI1NiJ9.xx.yy")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "api key required") {
		t.Fatalf("body=%s", rr.Body.String())
	}
}

func TestAPIKeyOnlyMiddleware_RejectsMissing(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := APIKeyOnlyMiddleware(nil)(next)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/t/x", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestAPIKeyOnlyMiddleware_RejectsWhsecPrefix(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := APIKeyOnlyMiddleware(nil)(next)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/t/x", nil)
	req.Header.Set("Authorization", "Bearer whsec_abc")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "api key required") {
		t.Fatalf("body=%s", rr.Body.String())
	}
}
