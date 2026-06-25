package agentrun

import (
	"context"
	"strings"

	"github.com/cloudwego/eino/adk"
)

// defaultModelRetry returns a ModelRetryConfig that retries transient
// LLM failures (HTTP 429 rate limits, 5xx upstream) while skipping
// validation/auth errors that retrying would only repeat.
func defaultModelRetry() *adk.ModelRetryConfig {
	return &adk.ModelRetryConfig{
		MaxRetries: 2,
		IsRetryAble: func(_ context.Context, err error) bool {
			if err == nil {
				return false
			}
			msg := strings.ToLower(err.Error())
			// Retry on rate limit + transient upstream.
			if strings.Contains(msg, "429") || strings.Contains(msg, "rate limit") {
				return true
			}
			if strings.Contains(msg, "502") || strings.Contains(msg, "503") || strings.Contains(msg, "504") {
				return true
			}
			if strings.Contains(msg, "timeout") || strings.Contains(msg, "temporarily unavailable") {
				return true
			}
			return false
		},
	}
}
