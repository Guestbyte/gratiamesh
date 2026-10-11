package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestHashPasswordUsesCurrentTimeCost(t *testing.T) {
	hash, err := HashPassword("time-cost-test")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	params, _, _, err := decodePHCString(hash)
	if err != nil {
		t.Fatalf("decode generated hash: %v", err)
	}
	if params.Time < 2 {
		t.Fatalf("generated Argon2id time cost = %d, want at least 2", params.Time)
	}
}

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("secret-value")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	ok, err := VerifyPassword("secret-value", hash)
	if err != nil {
		t.Fatalf("verify password: %v", err)
	}
	if !ok {
		t.Fatal("expected password to verify")
	}

	ok, err = VerifyPassword("wrong", hash)
	if err != nil {
		t.Fatalf("verify wrong password: %v", err)
	}
	if ok {
		t.Fatal("expected verification to fail with wrong password")
	}
}

func TestTokenMiddleware(t *testing.T) {
	svc, err := NewTokenService("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("new token service: %v", err)
	}
	access, err := svc.GenerateToken(uuid.New(), "user@example.com", "user", time.Hour)
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+access)
	rr := httptest.NewRecorder()

	called := false
	t.Skip("requires database for enabled-user check on JWT middleware")
	handler := svc.Middleware(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		id, err := CurrentUserID(r.Context())
		if err != nil {
			t.Fatalf("current user id: %v", err)
		}
		if id == "" {
			t.Fatal("user id empty")
		}
	}))

	handler.ServeHTTP(rr, req)

	if !called {
		t.Fatal("expected handler to be called")
	}
}

func TestCurrentUserIDMissing(t *testing.T) {
	if _, err := CurrentUserID(context.Background()); err == nil {
		t.Fatal("expected error when context has no user id")
	}
}

func TestNewTokenServiceRejectsWeakSecrets(t *testing.T) {
	tests := []string{
		"",
		"short-secret",
		"gratia-dev-secret",
		"dev-secret-change-in-prod-xxxxxxxxxx",
		"prod-local-change-me-before-real-deploy",
		"example-production-signing-secret-value",
	}
	for _, secret := range tests {
		if _, err := NewTokenService(secret); err == nil {
			t.Fatalf("expected secret %q to be rejected", secret)
		}
	}
}

func TestGenerateTokenHonorsTTL(t *testing.T) {
	svc, err := NewTokenService("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("new token service: %v", err)
	}
	token, err := svc.GenerateToken(uuid.New(), "user@example.com", "user", 15*time.Minute)
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	claims, err := svc.parseToken(token)
	if err != nil {
		t.Fatalf("parse token: %v", err)
	}
	got := claims.ExpiresAt.Time.Sub(claims.IssuedAt.Time)
	if got < 14*time.Minute || got > 16*time.Minute {
		t.Fatalf("expected ttl around 15m, got %v", got)
	}
}

func TestRefreshTokenRoundTrip(t *testing.T) {
	svc, err := NewTokenService("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	uid := uuid.New()
	ref, err := svc.GenerateRefreshToken(uid, "a@b.c", "admin")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := svc.ParseRefreshToken(ref)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != uid.String() || claims.Email != "a@b.c" {
		t.Fatalf("%+v", claims)
	}
	if _, err := svc.ParseAccessToken(ref); err == nil {
		t.Fatal("refresh must not parse as access")
	}
}
