package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	platformaudit "gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/google/uuid"
)

func TestLoginHandler_RecordsAuditEventsAndKeepsChainValid(t *testing.T) {
	initDB(t)
	queries := db.New(db.Pool)
	ctx := context.Background()

	const password = "audit-login-password"
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	email := "login-audit-" + uuid.New().String()[:8] + "@example.com"
	user, err := queries.CreateUser(ctx, db.CreateUserParams{
		Email:        email,
		Name:         "Login Audit",
		PasswordHash: hash,
		Role:         "user",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() { _ = queries.DeleteUser(context.Background(), user.ID) })

	tokenSvc, err := auth.NewTokenService("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("token svc: %v", err)
	}

	// 1. Successful login -> auth.login.succeeded
	okBody, _ := json.Marshal(AuthRequest{Email: email, Password: password})
	recOK := httptest.NewRecorder()
	reqOK := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(okBody))
	LoginHandler(queries, tokenSvc)(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid login, got %d", recOK.Code)
	}

	// 2. Bad password -> auth.login.failed
	badBody, _ := json.Marshal(AuthRequest{Email: email, Password: "wrong-password"})
	recBad := httptest.NewRecorder()
	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(badBody))
	LoginHandler(queries, tokenSvc)(recBad, reqBad)
	if recBad.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on bad password, got %d", recBad.Code)
	}

	// 3. Verify both audit rows exist for this user
	var succeededCount, failedCount int
	if err := db.Pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM gratia.audit_events WHERE action = 'auth.login.succeeded' AND resource_id = $1",
		user.ID.String(),
	).Scan(&succeededCount); err != nil {
		t.Fatalf("query succeeded audit: %v", err)
	}
	if err := db.Pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM gratia.audit_events WHERE action = 'auth.login.failed' AND resource_id = $1",
		user.ID.String(),
	).Scan(&failedCount); err != nil {
		t.Fatalf("query failed audit: %v", err)
	}
	if succeededCount < 1 {
		t.Fatalf("expected auth.login.succeeded audit event for user %s, got %d", user.ID, succeededCount)
	}
	if failedCount < 1 {
		t.Fatalf("expected auth.login.failed audit event for user %s, got %d", user.ID, failedCount)
	}

	// 4. Verify hash chain integrity still passes
	res, err := platformaudit.VerifyChain(ctx, db.Pool)
	if err != nil {
		t.Fatalf("VerifyChain error: %v", err)
	}
	if !res.OK {
		t.Fatalf("VerifyChain failed: %+v", res)
	}
}
