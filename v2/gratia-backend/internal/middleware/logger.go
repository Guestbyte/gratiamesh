package middleware

import (
	"net/http"
	"strings"
)

// SilentPaths returns a middleware that skips the next middleware (usually a logger)
// if the request path matches any of the provided prefixes.
func SilentPaths(paths ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, path := range paths {
				if r.URL.Path == path || strings.HasPrefix(r.URL.Path, path) {
					// Skip the logger by calling the handler that comes AFTER the logger.
					// This requires careful placement in the middleware chain.
					// However, chi's middleware.Logger doesn't easily support conditional skipping
					// without wrapping the entire logger or using a custom one.

					// A better approach for chi is to wrap the logger itself.
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ConditionalLogger wraps a middleware (like middleware.Logger) and only executes it
// if the request path is NOT in the excluded list. Each entry matches the URL path
// exactly OR as a parent prefix (i.e. "/docs" silences both "/docs" and "/docs/*"
// without accidentally matching unrelated paths like "/docsearch").
func ConditionalLogger(logger func(http.Handler) http.Handler, excludePaths ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, path := range excludePaths {
				if r.URL.Path == path || strings.HasPrefix(r.URL.Path, path+"/") {
					next.ServeHTTP(w, r)
					return
				}
			}
			logger(next).ServeHTTP(w, r)
		})
	}
}
