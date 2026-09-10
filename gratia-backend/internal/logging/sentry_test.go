package logging

import (
	"errors"
	"testing"
)

func TestCaptureError_NilIsNoop(t *testing.T) {
	// captureError with nil err must not panic, must not enable Sentry.
	setSentryEnabledForTest(false)
	captureError(nil, "req-1", map[string]string{"k": "v"})
	if sentryEnabled {
		t.Fatalf("sentryEnabled flipped to true after nil err")
	}
}

func TestCaptureError_DisabledDoesNotPanic(t *testing.T) {
	// When Sentry is disabled, captureError must return without sending
	// anything to the network. We assert only that it doesn't panic and
	// leaves the disabled state untouched.
	setSentryEnabledForTest(false)
	captureError(errors.New("boom"), "req-1", map[string]string{"k": "v"})
	if sentryEnabled {
		t.Fatalf("sentryEnabled flipped to true after disabled capture")
	}
}

func TestFlushSentry_DisabledIsNoop(t *testing.T) {
	// FlushSentry on a disabled Sentry must not block or panic. This is
	// the path that the server's graceful-shutdown defer takes when no
	// SENTRY_DSN is configured.
	setSentryEnabledForTest(false)
	FlushSentry()
}

func TestCaptureMessage_EmptyIsNoop(t *testing.T) {
	setSentryEnabledForTest(false)
	CaptureMessage("", map[string]string{"k": "v"})
	if sentryEnabled {
		t.Fatalf("sentryEnabled flipped to true after empty message")
	}
}

func TestCaptureContext_NilIsNoop(t *testing.T) {
	setSentryEnabledForTest(false)
	CaptureContext(t.Context(), nil, map[string]string{"k": "v"})
	if sentryEnabled {
		t.Fatalf("sentryEnabled flipped to true after nil context err")
	}
}

func TestSentryRelease_DefaultsToDev(t *testing.T) {
	// SentR_RELEASE falls back to "dev" when the build-time -ldflags
	// did not inject a value. This keeps Sentry events from a dev run
	// clearly labelled in the UI.
	t.Setenv("GRATIA_RELEASE", "")
	if got := sentryRelease(); got != "dev" {
		t.Fatalf("sentryRelease() = %q, want %q", got, "dev")
	}
}

func TestSentryRelease_PicksUpEnv(t *testing.T) {
	t.Setenv("GRATIA_RELEASE", "v0.0.1-test")
	if got := sentryRelease(); got != "v0.0.1-test" {
		t.Fatalf("sentryRelease() = %q, want injected value", got)
	}
}
