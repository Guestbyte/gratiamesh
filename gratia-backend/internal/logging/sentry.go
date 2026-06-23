// Package sentry provides lightweight Sentry integration for GratiaMesh.
// It is a no-op unless SENTRY_DSN is configured.
package logging

import (
	"os"
	"sync"
)

var (
	sentryEnabled bool
	sentryOnce    sync.Once
)

func initSentry() {
	dsn := os.Getenv("SENTRY_DSN")
	sentryEnabled = dsn != ""
	// If sentry-go SDK is vendored later, initialise it here:
	// sentry.Init(sentry.ClientOptions{Dsn: dsn})
}

func sentryInit() {
	sentryOnce.Do(initSentry)
}

// captureError forwards an error to Sentry when SENTRY_DSN is set.
// Currently a stub; wire sentry.CaptureException when the SDK is added.
func captureError(err error, reqID string, fields map[string]string) {
	sentryInit()
	if !sentryEnabled {
		return
	}
	// TODO: sentry.CaptureException(err) with scope tags from fields + reqID.
	_ = reqID
	_ = fields
}
