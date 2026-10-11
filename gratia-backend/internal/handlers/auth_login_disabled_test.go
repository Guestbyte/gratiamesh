package handlers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"
)

func TestPasswordRehashCompareAndSwapDoesNotOverwriteConcurrentReset(t *testing.T) {
	initDB(t)
	queries := db.New(db.Pool)
	ctx := context.Background()
	staleHash, err := auth.HashPassword("old-password")
	if err != nil {
		t.Fatal(err)
	}
	resetHash, err := auth.HashPassword("new-password")
	if err != nil {
		t.Fatal(err)
	}
	user, err := queries.CreateUser(ctx, db.CreateUserParams{
		Email: "rehash-cas-" + uuid.New().String()[:8] + "@example.com", Name: "Rehash CAS",
		PasswordHash: resetHash, Role: "user",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = queries.DeleteUser(context.Background(), user.ID) })

	updated, err := updatePasswordHashIfCurrent(ctx, user.ID, staleHash, staleHash)
	if err != nil {
		t.Fatal(err)
	}
	if updated {
		t.Fatal("stale password rehash should not update the current password")
	}
	stored, err := queries.GetUserByID(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.PasswordHash != resetHash {
		t.Fatal("stale login rehash overwrote the concurrent password reset")
	}
}

func TestLoginHandler_RehashesLegacyPassword(t *testing.T) {
	initDB(t)
	queries := db.New(db.Pool)
	ctx := context.Background()
	const password = "legacy-login-password"
	legacyHash := legacyArgon2Hash(password)
	email := "legacy-login-" + uuid.New().String()[:8] + "@example.com"
	user, err := queries.CreateUser(ctx, db.CreateUserParams{
		Email:        email,
		Name:         "Legacy Login",
		PasswordHash: legacyHash,
		Role:         "user",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		_ = queries.DeleteUser(context.Background(), user.ID)
	})

	tokenSvc, err := auth.NewTokenService("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("token svc: %v", err)
	}
	body, _ := json.Marshal(AuthRequest{Email: email, Password: password})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	LoginHandler(queries, tokenSvc)(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status=%d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "$argon2id$") {
		t.Fatal("login response exposed a password hash")
	}

	updated, err := queries.GetUserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("read user after login: %v", err)
	}
	if updated.PasswordHash == legacyHash {
		t.Fatal("successful login did not upgrade the legacy password hash")
	}
	if !strings.Contains(updated.PasswordHash, ",t=2,") {
		t.Fatal("stored password hash does not use the current time cost")
	}
	valid, err := auth.VerifyPassword(password, updated.PasswordHash)
	if err != nil || !valid {
		t.Fatal("upgraded password hash does not verify")
	}
}

func legacyArgon2Hash(password string) string {
	salt := []byte("legacy-login-test")
	hash := argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, 32)
	return fmt.Sprintf("$argon2id$v=19$m=65536,t=1,p=4$%s$%s",
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	)
}

func TestLoginHandler_RejectsDisabledUser(t *testing.T) {
	initDB(t)
	queries := db.New(db.Pool)
	ctx := context.Background()

	hash, err := auth.HashPassword("correct-horse")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	email := "disabled-login-" + uuid.New().String()[:8] + "@example.com"
	user, err := queries.CreateUser(ctx, db.CreateUserParams{
		Email:        email,
		Name:         "Disabled Login",
		PasswordHash: hash,
		Role:         "user",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		_ = queries.DeleteUser(context.Background(), user.ID)
	})

	_, err = queries.UpdateUser(ctx, db.UpdateUserParams{
		ID:         user.ID,
		Name:       user.Name,
		Role:       user.Role,
		Enabled:    false,
		TokenQuota: user.TokenQuota,
	})
	if err != nil {
		t.Fatalf("disable user: %v", err)
	}

	tokenSvc, err := auth.NewTokenService("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("token svc: %v", err)
	}

	body, _ := json.Marshal(AuthRequest{Email: email, Password: "correct-horse"})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	LoginHandler(queries, tokenSvc)(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if cookies := rec.Result().Cookies(); len(cookies) > 0 {
		for _, c := range cookies {
			if c.Name == "gratia_access_token" && c.Value != "" && c.MaxAge != -1 {
				t.Fatalf("auth cookie must not be set for disabled user: %+v", c)
			}
		}
	}
}

func TestLoginHandler_AllowsEnabledUser(t *testing.T) {
	initDB(t)
	queries := db.New(db.Pool)
	ctx := context.Background()

	hash, err := auth.HashPassword("correct-horse")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	email := "enabled-login-" + uuid.New().String()[:8] + "@example.com"
	user, err := queries.CreateUser(ctx, db.CreateUserParams{
		Email:        email,
		Name:         "Enabled Login",
		PasswordHash: hash,
		Role:         "user",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		_ = queries.DeleteUser(context.Background(), user.ID)
	})

	tokenSvc, err := auth.NewTokenService("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("token svc: %v", err)
	}

	body, _ := json.Marshal(AuthRequest{Email: email, Password: "correct-horse"})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	LoginHandler(queries, tokenSvc)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	stored, err := queries.GetUserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("read user after login: %v", err)
	}
	if stored.PasswordHash != hash {
		t.Fatal("login rewrote a password hash already at current policy")
	}
}

func TestLoginHandler_DoesNotRehashInvalidPassword(t *testing.T) {
	initDB(t)
	queries := db.New(db.Pool)
	ctx := context.Background()
	const password = "legacy-login-password"
	legacyHash := legacyArgon2Hash(password)
	email := "invalid-login-" + uuid.New().String()[:8] + "@example.com"
	user, err := queries.CreateUser(ctx, db.CreateUserParams{
		Email:        email,
		Name:         "Invalid Login",
		PasswordHash: legacyHash,
		Role:         "user",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		_ = queries.DeleteUser(context.Background(), user.ID)
	})
	tokenSvc, err := auth.NewTokenService("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("token svc: %v", err)
	}
	body, _ := json.Marshal(AuthRequest{Email: email, Password: "wrong-password"})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	LoginHandler(queries, tokenSvc)(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("login status=%d", rec.Code)
	}
	stored, err := queries.GetUserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("read user after login: %v", err)
	}
	if stored.PasswordHash != legacyHash {
		t.Fatal("invalid password attempt changed the stored password hash")
	}
}

func TestNewDatasourceResponse_RedactsPassword(t *testing.T) {
	ds := db.GratiaDatasource{
		ID:     uuid.New(),
		Name:   "pg",
		Kind:   "postgres",
		Config: []byte(`{"host":"h","password":"leak-me","user":"u"}`),
		Status: "unknown",
	}
	resp := newDatasourceResponse(ds)
	var cfg map[string]any
	if err := json.Unmarshal(resp.Config, &cfg); err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg["password"]; ok {
		t.Fatalf("password leaked in response: %s", resp.Config)
	}
	if cfg["host"] != "h" {
		t.Fatalf("host: %v", cfg["host"])
	}
}
