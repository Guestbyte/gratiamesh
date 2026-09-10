package rbac

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/auth"

	"github.com/google/uuid"
)

func TestRequirePermissionAllows(t *testing.T) {
	uid := uuid.New()
	fq := &fakeQuerier{byUser: map[uuid.UUID][]string{
		uid: {"agents.create"},
	}}
	svc := New(fq)

	called := false
	h := RequirePermission(svc, nil, "agents.create")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/agents", nil)
	req = req.WithContext(auth.ContextWithUserID(req.Context(), uid))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || !called {
		t.Fatalf("status=%d called=%v body=%s", rec.Code, called, rec.Body.String())
	}
}

func TestRequirePermissionDenies(t *testing.T) {
	uid := uuid.New()
	fq := &fakeQuerier{byUser: map[uuid.UUID][]string{
		uid: {"agents.read"},
	}}
	svc := New(fq)

	h := RequirePermission(svc, nil, "agents.create")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler should not run")
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/agents", nil)
	req = req.WithContext(auth.ContextWithUserID(req.Context(), uid))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRequirePermissionUnauthorized(t *testing.T) {
	svc := New(&fakeQuerier{byUser: map[uuid.UUID][]string{}})
	h := RequirePermission(svc, nil, "agents.create")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler should not run")
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/agents", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", rec.Code)
	}
}
