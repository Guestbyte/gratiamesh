package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/google/uuid"
)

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
