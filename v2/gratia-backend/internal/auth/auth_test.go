package auth

import (
    "context"
    "net/http"
    "net/http/httptest"
    "testing"
    "time"

    "github.com/google/uuid"
)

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
    svc := NewTokenService("test-secret")
    access, err := svc.GenerateToken(uuid.New(), "user@example.com", "user", time.Hour)
    if err != nil {
        t.Fatalf("generate token: %v", err)
    }

    req := httptest.NewRequest(http.MethodGet, "/", nil)
    req.Header.Set("Authorization", "Bearer "+access)
    rr := httptest.NewRecorder()

    called := false
    handler := svc.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
