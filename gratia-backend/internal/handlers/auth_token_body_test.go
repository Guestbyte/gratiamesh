package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/db"
)

func TestWantTokenInBody(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	if wantTokenInBody(r) {
		t.Fatal("default should be cookie-only")
	}
	r.Header.Set("X-Gratia-Token-In-Body", "1")
	if !wantTokenInBody(r) {
		t.Fatal("header should opt in")
	}
	r2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login?include_token=1", nil)
	if !wantTokenInBody(r2) {
		t.Fatal("query should opt in")
	}
}

func TestBuildAuthResponseOmitsTokensByDefault(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	resp := buildAuthResponse(r, db.GratiaUser{Email: "a@b.c"}, "tok", "ref")
	if resp.AccessToken != "" || resp.RefreshToken != "" {
		t.Fatalf("tokens leaked: %+v", resp)
	}
	r.Header.Set("X-Gratia-Token-In-Body", "1")
	resp = buildAuthResponse(r, db.GratiaUser{Email: "a@b.c"}, "tok", "ref")
	if resp.AccessToken != "tok" || resp.RefreshToken != "ref" {
		t.Fatalf("expected tokens: %+v", resp)
	}
}
