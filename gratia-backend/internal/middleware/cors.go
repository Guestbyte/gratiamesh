package middleware

import (
	"context"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"gratia/internal/db"
)

const corsOriginCacheTTL = 30 * time.Second

var (
	corsMu        sync.RWMutex
	corsDBOrigins map[string]bool
	corsDBExp     time.Time
)

// InvalidateCORSOriginsCache clears the cached oauth_clients.allowed_origins set.
func InvalidateCORSOriginsCache() {
	corsMu.Lock()
	corsDBOrigins = nil
	corsDBExp = time.Time{}
	corsMu.Unlock()
}

func normalizeOrigin(origin string) string {
	return strings.TrimRight(strings.ToLower(strings.TrimSpace(origin)), "/")
}

func envAllowedOrigins() map[string]bool {
	out := map[string]bool{}
	raw := strings.TrimSpace(os.Getenv("GRATIA_CORS_ALLOWED_ORIGINS"))
	if raw == "" {
		return out
	}
	for _, part := range strings.Split(raw, ",") {
		o := normalizeOrigin(part)
		if o != "" && o != "*" {
			out[o] = true
		}
	}
	return out
}

func dbAllowedOrigins(ctx context.Context) map[string]bool {
	if db.Pool == nil {
		return nil
	}
	corsMu.RLock()
	if corsDBOrigins != nil && time.Now().Before(corsDBExp) {
		cp := corsDBOrigins
		corsMu.RUnlock()
		return cp
	}
	corsMu.RUnlock()

	rows, err := db.Pool.Query(ctx, "SELECT allowed_origins FROM gratia.oauth_clients WHERE enabled = true")
	if err != nil {
		return nil
	}
	defer rows.Close()
	loaded := map[string]bool{}
	for rows.Next() {
		var list []string
		if err := rows.Scan(&list); err != nil {
			continue
		}
		for _, o := range list {
			if no := normalizeOrigin(o); no != "" && no != "*" {
				loaded[no] = true
			}
		}
	}
	corsMu.Lock()
	corsDBOrigins = loaded
	corsDBExp = time.Now().Add(corsOriginCacheTTL)
	corsMu.Unlock()
	return loaded
}

// IsOriginAllowed reports whether origin is in the explicit CORS allowlist
// (GRATIA_CORS_ALLOWED_ORIGINS union enabled oauth_clients.allowed_origins).
func IsOriginAllowed(ctx context.Context, origin string) bool {
	no := normalizeOrigin(origin)
	if no == "" || no == "*" {
		return false
	}
	if envAllowedOrigins()[no] {
		return true
	}
	if dbSet := dbAllowedOrigins(ctx); dbSet != nil && dbSet[no] {
		return true
	}
	return false
}

// CORS enforces explicit origin allowlisting for external SPAs and MCP clients.
// Never emits Access-Control-Allow-Origin: * with credentials.
func CORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin == "" {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Add("Vary", "Origin")
		if !IsOriginAllowed(r.Context(), origin) {
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, If-Match, Mcp-Session-Id")
		w.Header().Set("Access-Control-Expose-Headers", "ETag, X-Request-Id, Mcp-Session-Id")
		w.Header().Set("Access-Control-Max-Age", "600")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
