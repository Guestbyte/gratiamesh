package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestAPIKeyOnlyMiddleware_RejectsJWTShape(t *testing.T) {
	h := APIKeyOnlyMiddleware(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("should not reach handler")
	}))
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

func TestAPIKeyOnlyMiddleware_MissingKey(t *testing.T) {
	h := APIKeyOnlyMiddleware(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("should not reach handler")
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/t/x", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestToolHTTPKeyContextRoundtrip(t *testing.T) {
	id := uuid.MustParse("aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee")
	ep := uuid.MustParse("11111111-2222-3333-4444-555555555555")
	ctx := WithToolHTTPKeyID(context.Background(), id)
	ctx = WithToolHTTPEndpointID(ctx, ep)
	got, ok := ToolHTTPKeyIDFromContext(ctx)
	if !ok || got != id {
		t.Fatalf("key id=%v ok=%v", got, ok)
	}
	gotEP, ok := ToolHTTPEndpointIDFromContext(ctx)
	if !ok || gotEP != ep {
		t.Fatalf("endpoint=%v ok=%v", gotEP, ok)
	}
}
