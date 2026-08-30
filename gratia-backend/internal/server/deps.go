package server

import (
	"net/http"

	"gratia/internal/auth"
	"gratia/internal/db"
)

// routeDeps groups the runtime dependencies shared by every domain registrar.
//
// Building this struct once in setupRoutes avoids re-creating the DB queries
// handle and the auth middleware closures in every routes_*.go file.
type routeDeps struct {
	queries         *db.Queries
	tokenSvc        *auth.TokenService
	withAuth        func(http.Handler) http.Handler
	withAdmin       func(http.Handler) http.Handler
	withChatAuth    func(http.Handler) http.Handler
	withAPIKeyOnly  func(http.Handler) http.Handler
}

// newRouteDeps wires the DB-backed dependencies and the two middleware
// factories used across the router (regular Bearer JWT auth + the
// chat-completions auth that also accepts API keys).
func newRouteDeps(queries *db.Queries, tokenSvc *auth.TokenService) routeDeps {
	return routeDeps{
		queries:  queries,
		tokenSvc: tokenSvc,
		withAuth: func(h http.Handler) http.Handler {
			return tokenSvc.Middleware(queries)(h)
		},
		withAdmin: func(h http.Handler) http.Handler {
			return auth.AdminMiddleware(queries, tokenSvc)(h)
		},
		withChatAuth: func(h http.Handler) http.Handler {
			return auth.ChatAuthMiddleware(queries, tokenSvc)(h)
		},
		withAPIKeyOnly: func(h http.Handler) http.Handler {
			return auth.APIKeyOnlyMiddleware(queries)(h)
		},
	}
}
