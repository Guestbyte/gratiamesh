package server

import (
	"net/http"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/handlers"
	"gratia/internal/rbac"
)

// routeDeps groups the runtime dependencies shared by every domain registrar.
//
// Building this struct once in setupRoutes avoids re-creating the DB queries
// handle and the auth middleware closures in every routes_*.go file.
type routeDeps struct {
	queries        *db.Queries
	tokenSvc       *auth.TokenService
	rbac           *rbac.Service
	withAuth       func(http.Handler) http.Handler
	withAdmin      func(http.Handler) http.Handler
	withPerm       func(permission string) func(http.Handler) http.Handler
	withChatAuth   func(http.Handler) http.Handler
	withChatPerm   func(permission string) func(http.Handler) http.Handler
	withAPIKeyOnly func(http.Handler) http.Handler
}

// newRouteDeps wires the DB-backed dependencies and authz middleware factories.
func newRouteDeps(queries *db.Queries, tokenSvc *auth.TokenService, rbacSvc *rbac.Service) routeDeps {
	if rbacSvc == nil {
		rbacSvc = rbac.Shared(queries)
	}
	withAuth := func(h http.Handler) http.Handler {
		return tokenSvc.Middleware(queries)(h)
	}
	withPerm := func(permission string) func(http.Handler) http.Handler {
		return func(h http.Handler) http.Handler {
			return withAuth(rbac.RequirePermission(rbacSvc, queries, permission)(handlers.GuardResourcePath(h)))
		}
	}
	return routeDeps{
		queries:  queries,
		tokenSvc: tokenSvc,
		rbac:     rbacSvc,
		withAuth: withAuth,
		// withAdmin kept as ui.admin_access for gradual migration / shell-only gates.
		withAdmin: withPerm(rbac.PermUIAdminAccess),
		withPerm:  withPerm,
		withChatAuth: func(h http.Handler) http.Handler {
			return auth.ChatAuthMiddleware(queries, tokenSvc)(h)
		},
		withChatPerm: func(permission string) func(http.Handler) http.Handler {
			return func(h http.Handler) http.Handler {
				authorized := rbac.RequirePermission(rbacSvc, queries, permission)(handlers.GuardResourcePath(h))
				return auth.ChatAuthMiddleware(queries, tokenSvc)(authorized)
			}
		},
		withAPIKeyOnly: func(h http.Handler) http.Handler {
			return auth.APIKeyOnlyMiddleware(queries)(h)
		},
	}
}
