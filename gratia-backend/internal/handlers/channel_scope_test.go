package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/auth"

	"github.com/google/uuid"
)

func TestEnforceChannelAgent(t *testing.T) {
	a := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	b := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	ch := uuid.MustParse("33333333-3333-3333-3333-333333333333")

	rec := httptest.NewRecorder()
	ctx := auth.ContextWithEmbedScope(context.Background(), ch, a)
	if !enforceChannelAgent(rec, ctx, a) {
		t.Fatal("same agent should pass")
	}
	rec = httptest.NewRecorder()
	if enforceChannelAgent(rec, ctx, b) {
		t.Fatal("other agent should fail")
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403 got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	if !enforceChannelAgent(rec, context.Background(), a) {
		t.Fatal("no scope should pass")
	}
}

func TestEmbedOriginAllowed(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/embed/x/session", nil)
	req.Host = "gratiamesh.local"
	req.Header.Set("Origin", "https://docs.example.com")
	if !embedOriginAllowed(req, nil) {
		t.Fatal("empty allowlist should allow")
	}
	if !embedOriginAllowed(req, []string{"https://docs.example.com"}) {
		t.Fatal("matching origin should allow")
	}
	if embedOriginAllowed(req, []string{"https://other.example.com"}) {
		t.Fatal("mismatch should deny")
	}
}
