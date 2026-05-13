package middleware

import (
	"net/http"
	"strings"

	"github.com/CAFxX/httpcompression"
)

func NewCompressionMiddleware() func(http.Handler) http.Handler {
	adapter, err := httpcompression.DefaultAdapter()
	if err != nil {
		return func(next http.Handler) http.Handler { return next }
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if skipCompression(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			adapter(next).ServeHTTP(w, r)
		})
	}
}

func skipCompression(path string) bool {
	if strings.HasPrefix(path, "/raw/v1/chat/completions") {
		return true
	}
	if strings.Contains(path, "/stream") {
		return true
	}
	return false
}
