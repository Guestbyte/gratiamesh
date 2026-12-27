package llmgateway

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type poolAttemptKey struct{}

// WithPoolAttempt marks ctx as a single attempt inside a Model Pool so
// BifrostClient skips its 90s internal backoff and global circuit breaker
// (the pool's per-model breaker + 429 cooldown owns retries).
func WithPoolAttempt(ctx context.Context) context.Context {
	return context.WithValue(ctx, poolAttemptKey{}, true)
}

func isPoolAttempt(ctx context.Context) bool {
	v, _ := ctx.Value(poolAttemptKey{}).(bool)
	return v
}

// UpstreamHTTPError preserves HTTP status and Retry-After from an LLM upstream.
type UpstreamHTTPError struct {
	StatusCode int
	RetryAfter time.Duration
	Body       string
	Op         string
}

func (e *UpstreamHTTPError) Error() string {
	op := e.Op
	if op == "" {
		op = "chat completions"
	}
	return fmt.Sprintf("%s: status %d: %s", op, e.StatusCode, e.Body)
}

// ParseRetryAfter parses an HTTP Retry-After header (seconds or HTTP-date).
// Returns 0 if missing or invalid.
func ParseRetryAfter(header string, now time.Time) time.Duration {
	h := strings.TrimSpace(header)
	if h == "" {
		return 0
	}
	if secs, err := strconv.Atoi(h); err == nil {
		if secs <= 0 {
			return 0
		}
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(h); err == nil {
		d := t.Sub(now)
		if d > 0 {
			return d
		}
	}
	return 0
}

// IsRetryableUpstreamError reports whether a pool should fail over to the next
// candidate model. Client cancellations, 400/401/403/404/422, content filters,
// and user/agent quota errors are never retried.
func IsRetryableUpstreamError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrCircuitOpen) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var httpErr *UpstreamHTTPError
	if errors.As(err, &httpErr) {
		return httpErr.StatusCode == http.StatusTooManyRequests ||
			httpErr.StatusCode == http.StatusRequestTimeout ||
			httpErr.StatusCode >= http.StatusInternalServerError
	}
	var netErr net.Error
	return errors.As(err, &netErr)
}

// UpstreamErrorReason returns a short diagnostic code for trace metadata.
func UpstreamErrorReason(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(err, ErrCircuitOpen) {
		return "circuit_open"
	}
	var httpErr *UpstreamHTTPError
	if errors.As(err, &httpErr) {
		return strconv.Itoa(httpErr.StatusCode)
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return "network_error"
	}
	return "error"
}
