package auth

import (
	"context"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/httpx"
)

// APIKeyOnlyMiddleware exige Bearer sl_* (rechaza JWT/cookie de sesión).
// Usado por Function URL POST /api/v1/t/{id} (docs/PLAN_TOOL_EXTERNAL_ACCESS.md D14).
func APIKeyOnlyMiddleware(queries *db.Queries) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := strings.TrimSpace(extractTokenFromRequest(r))
			if token == "" {
				httpx.WriteError(w, http.StatusUnauthorized, "missing api key")
				return
			}
			if !strings.HasPrefix(token, UserAPIKeyPrefix) {
				httpx.WriteError(w, http.StatusUnauthorized, "api key required")
				return
			}
			user, err := UserFromAPIKey(r.Context(), queries, token)
			if err != nil {
				httpx.WriteErrorFromErr(w, http.StatusUnauthorized, err)
				return
			}
			ctx := context.WithValue(r.Context(), userIDContextKey, user.ID.String())
			ctx = context.WithValue(ctx, emailContextKey, user.Email)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
