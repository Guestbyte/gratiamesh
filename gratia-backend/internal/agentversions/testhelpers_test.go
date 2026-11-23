package agentversions

import (
	"context"
	"os"
	"testing"
)

// testCtx returns a plain background context (tests are short-lived).
func testCtx(t *testing.T) context.Context {
	t.Helper()
	return context.Background()
}

func osGetenv(key string) string { return os.Getenv(key) }
