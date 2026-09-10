package handlers

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"gratia/internal/db"
)

// noopLoader satisfies dataagent.Loader without a real DB; the
// registry is empty after LoadAll.
type noopLoader struct{}

func (noopLoader) ListEnabledDataAgents(ctx context.Context) ([]db.GratiaDataAgent, error) {
	return nil, nil
}
func (noopLoader) UpdateDataAgentStatus(ctx context.Context, arg db.UpdateDataAgentStatusParams) (db.GratiaDataAgent, error) {
	return db.GratiaDataAgent{}, nil
}
func (noopLoader) UpsertDataAgentSchema(ctx context.Context, arg db.UpsertDataAgentSchemaParams) (db.GratiaDataAgentSchema, error) {
	return db.GratiaDataAgentSchema{}, nil
}

// contextWithUserID attaches a uuid.UUID under both the typed key
// (userIDContextKey{}) and the string "user_id" key. The handler's
// userIDFromContext checks both.
func contextWithUserID(parent context.Context, id uuid.UUID) context.Context {
	return WithUserID(parent, id)
}

// chiRouterRequest builds a request with a chi URLParam populated
// for the path key "id" with a fresh uuid. This is the minimum we
// need so that chi.URLParam(r, "id") inside the handler returns a
// valid uuid string.
func chiRouterRequest(method, path string, body io.Reader) *http.Request {
	r := httptest.NewRequest(method, path, body)
	r.Header.Set("Content-Type", "application/json")
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", uuid.New().String())
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}
