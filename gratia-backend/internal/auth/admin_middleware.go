package auth

import (
	"net/http"

	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/google/uuid"
)

// AdminMiddleware requires a valid authenticated user whose role is admin.
func AdminMiddleware(queries *db.Queries, tokenSvc *TokenService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return tokenSvc.Middleware(queries)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, err := CurrentUserID(r.Context())
			if err != nil {
				httpx.WriteError(w, http.StatusUnauthorized, "Unauthorized")
				return
			}
			id, err := uuid.Parse(userID)
			if err != nil {
				httpx.WriteError(w, http.StatusUnauthorized, "Unauthorized")
				return
			}
			user, err := queries.GetUserByID(r.Context(), id)
			if err != nil {
				httpx.WriteError(w, http.StatusUnauthorized, "Unauthorized")
				return
			}
			if user.Role != "admin" {
				httpx.WriteError(w, http.StatusForbidden, "admin required")
				return
			}
			next.ServeHTTP(w, r)
		}))
	}
}
