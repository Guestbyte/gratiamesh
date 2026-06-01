package middleware

import (
	"net/http"

	"gratia/internal/observability"

	"go.opentelemetry.io/otel/attribute"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// HTTPTracing creates OTEL spans with the gratiamesh tracer scope (not otelhttp).
func HTTPTracing(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ShouldTraceHTTPRequest(r) {
			next.ServeHTTP(w, r)
			return
		}

		spanName := r.Method + " " + r.URL.Path
		ctx, span := observability.StartSpan(r.Context(), spanName,
			attribute.String("http.method", r.Method),
			attribute.String("http.route", r.URL.Path),
			attribute.String("langfuse.observation.type", "span"),
		)
		defer span.End()

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r.WithContext(ctx))
		span.SetAttributes(attribute.Int("http.status_code", rec.status))
	})
}
