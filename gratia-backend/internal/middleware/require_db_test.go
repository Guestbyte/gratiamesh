package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"gratia/internal/db"
)

func TestRequireDatabase_AllowsLivezWithoutPool(t *testing.T) {
	prev := db.Pool
	db.Pool = nil
	t.Cleanup(func() { db.Pool = prev })

	called := false
	h := RequireDatabase(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/livez", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.True(t, called)
}

func TestRequireDatabase_BlocksAPIWithoutPool(t *testing.T) {
	prev := db.Pool
	db.Pool = nil
	t.Cleanup(func() { db.Pool = prev })

	h := RequireDatabase(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler should not run")
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil))
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
}
