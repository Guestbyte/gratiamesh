// Package sentry provides lightweight Sentry integration for GratiaMesh.
// It is a no-op unless SENTRY_DSN is configured.
package logging

import (
	"context"
	"log"
	"os"
	"sync"
	"time"

	"github.com/getsentry/sentry-go"
)

var (
	sentryEnabled bool
	sentryOnce    sync.Once
)

// setSentryEnabledForTest toggles the internal enabled flag. It is only
// intended for tests in this package; production code must never call it.
// The function also resets sentryOnce so initSentry can run again with the
// new environment, since sentryInit is normally idempotent for the
// lifetime of the process.
func setSentryEnabledForTest(enabled bool) {
	sentryEnabled = enabled
	sentryOnce = sync.Once{}
}

// initSentry initialises the Sentry SDK if SENTRY_DSN is set in the
// environment. Subsequent calls (from any goroutine) are no-ops thanks to
// the sentryOnce guard in sentryInit. The SDK is configured for the
// GratiaMesh service: a fixed release string, environment from
// GRATIA_ENV (default "development"), and server_name from GRATIA_HOSTNAME
// (default os.Hostname()).
func initSentry() {
	dsn := os.Getenv("SENTRY_DSN")
	if dsn == "" {
		return
	}
	env := os.Getenv("GRATIA_ENV")
	if env == "" {
		env = "development"
	}
	hostname, _ := os.Hostname()
	if v := os.Getenv("GRATIA_HOSTNAME"); v != "" {
		hostname = v
	}
	if err := sentry.Init(sentry.ClientOptions{
		Dsn:         dsn,
		Environment: env,
		ServerName:  hostname,
		// Capture errors at error level only; lower-level breadcrumbs
		// would need a separate tracer hook that is not wired today.
		// TracesSampleRate is left at 0 to avoid surprising the user
		// with sampling-based costs in dev.
		Release:          "gratiamesh@" + sentryRelease(),
		AttachStacktrace: true,
	}); err != nil {
		// We never want a misconfigured Sentry to crash the server.
		log.Printf("sentry: init failed: %v", err)
		return
	}
	sentryEnabled = true
}

// sentryRelease returns a short release identifier from the
// GRATIA_RELEASE env var (set by -ldflags at build time) or "dev" if not
// provided.
func sentryRelease() string {
	if v := os.Getenv("GRATIA_RELEASE"); v != "" {
		return v
	}
	return "dev"
}

func sentryInit() {
	sentryOnce.Do(initSentry)
}

// FlushSentry forwards any pending Sentry events to the server. Should be
// called on graceful shutdown (defer in main). Returns immediately when
// Sentry is not configured.
func FlushSentry() {
	if !sentryEnabled {
		return
	}
	// 2s is enough for a single in-flight HTTP POST to Sentry's intake
	// without blocking shutdown noticeably.
	sentry.Flush(2 * time.Second)
}

// captureError forwards an error to Sentry when SENTRY_DSN is set. The
// reqID and the caller's fields are attached as tags so the Sentry UI
// groups errors by request.
func captureError(err error, reqID string, fields map[string]string) {
	if err == nil {
		return
	}
	sentryInit()
	if !sentryEnabled {
		return
	}
	sentry.WithScope(func(scope *sentry.Scope) {
		if reqID != "" {
			scope.SetTag("req_id", reqID)
		}
		for k, v := range fields {
			scope.SetTag(k, v)
		}
		sentry.CaptureException(err)
	})
}

// CaptureMessage is exposed for callers that want to forward a non-error
// event to Sentry (e.g. a panic recovery, or a manual breadcrumb). It is
// safe to call when Sentry is not configured (no-op).
func CaptureMessage(msg string, fields map[string]string) {
	if msg == "" {
		return
	}
	sentryInit()
	if !sentryEnabled {
		return
	}
	sentry.WithScope(func(scope *sentry.Scope) {
		for k, v := range fields {
			scope.SetTag(k, v)
		}
		sentry.CaptureMessage(msg)
	})
}

// CaptureContext is a convenience for callers that already hold a
// context.Context. Currently it just delegates to captureError because
// Sentry's hub-in-context handling is only useful when a request scope is
// active. Kept as a separate function for forward-compatibility (e.g. when
// the OpenTelemetry bridge lands).
func CaptureContext(ctx context.Context, err error, fields map[string]string) {
	_ = ctx
	captureError(err, "", fields)
}
