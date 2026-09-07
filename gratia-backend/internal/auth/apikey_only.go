package auth

import (
	"context"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/google/uuid"
)

// APIKeyOnlyMiddleware exige Bearer sl_* o tk_* (rechaza JWT/cookie de sesión).
// Usado por Function URL POST /api/v1/t/{id} (docs/PLAN_TOOL_EXTERNAL_ACCESS.md D14 / §4.1).
func APIKeyOnlyMiddleware(queries *db.Queries) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := strings.TrimSpace(extractTokenFromRequest(r))
			if token == "" {
				httpx.WriteError(w, http.StatusUnauthorized, "missing api key")
				return
			}
			ctx := r.Context()
			switch {
			case strings.HasPrefix(token, UserAPIKeyPrefix):
				user, err := UserFromAPIKey(ctx, queries, token)
				if err != nil {
					httpx.WriteErrorFromErr(w, http.StatusUnauthorized, err)
					return
				}
				ctx = context.WithValue(ctx, userIDContextKey, user.ID.String())
				ctx = context.WithValue(ctx, emailContextKey, user.Email)
			case strings.HasPrefix(token, ToolHTTPKeyPrefix):
				authz, err := ResolveToolHTTPKey(ctx, queries, token)
				if err != nil {
					httpx.WriteErrorFromErr(w, http.StatusUnauthorized, err)
					return
				}
				if authz.UserID != uuid.Nil {
					ctx = context.WithValue(ctx, userIDContextKey, authz.UserID.String())
				} else {
					ctx = context.WithValue(ctx, userIDContextKey, uuid.Nil.String())
				}
				ctx = WithToolHTTPKeyID(ctx, authz.Key.ID)
				ctx = WithToolHTTPEndpointID(ctx, authz.EndpointID)
			default:
				httpx.WriteError(w, http.StatusUnauthorized, "api key required")
				return
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

type toolHTTPEndpointContextKey struct{}

// WithToolHTTPEndpointID stores the endpoint bound to a tk_* key.
func WithToolHTTPEndpointID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, toolHTTPEndpointContextKey{}, id)
}

// ToolHTTPEndpointIDFromContext returns the endpoint id when auth was via tk_*.
func ToolHTTPEndpointIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(toolHTTPEndpointContextKey{}).(uuid.UUID)
	return id, ok && id != uuid.Nil
}
