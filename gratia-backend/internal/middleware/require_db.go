package middleware

import (
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/httpx"
)

// RequireDatabase returns 503 for application API routes when Postgres is
// unavailable. Health/livez/ready/version/docs/static stay reachable so the
// process can advertise degraded status without dying.
func RequireDatabase(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if dbExemptPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/v1/") {
			next.ServeHTTP(w, r)
			return
		}
		if !db.Available(r.Context()) {
			httpx.WriteError(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func dbExemptPath(path string) bool {
	switch path {
	case "/health", "/livez", "/api/v1/ready", "/api/v1/version",
		"/openapi.json", "/.well-known/security.txt",
		"/api/v1/branding", "/api/v1/branding/avatar":
		return true
	}
	if strings.HasPrefix(path, "/docs") {
		return true
	}
	return false
}
