package middleware

import (
	"net/http"
	"os"
	"strings"
)

// SecurityHeaders adds baseline browser hardening headers on every response.
//
// CSP is limited to frame-ancestors: the Astro UI relies on inline <script>
// blocks, so a strict script-src would break the embedded admin. Clickjacking
// is covered by frame-ancestors + X-Frame-Options. HSTS is set only when the
// request is known to be HTTPS (TLS or X-Forwarded-Proto).
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		if requestIsHTTPS(r) {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func requestIsHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	proto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))
	if strings.EqualFold(proto, "https") {
		return true
	}
	// Opt-in for local TLS terminators that do not set Forwarded headers.
	return strings.EqualFold(strings.TrimSpace(os.Getenv("GRATIA_FORCE_HSTS")), "1")
}
