package agentrun

import (
	"errors"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/llmgateway"

	"github.com/cloudwego/eino/schema"
)

// Shared runner-error handling for HTTP handlers that execute agents
// (chat completions and /v1/responses). Keeps the "empty completion"
// classification and the user-facing fallback message in one place so
// the three agent execution paths stay consistent.

// IsEmptyCompletionError reports whether the runner error maps to an empty /
// unusable upstream completion. These are converted to a 200 with a
// user-facing fallback (not a 5xx) so tool-driven callers do not loop on
// a failure.
func IsEmptyCompletionError(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, ErrEmptyCompletion) ||
		errors.Is(err, ErrLLMUpstream) ||
		errors.Is(err, llmgateway.ErrUpstreamEmptyCompletion) ||
		errors.Is(err, llmgateway.ErrNoChoices)
}

// BuildEmptyFallbackMessage renders the user-facing assistant reply used
// when the upstream model produced no usable completion. Kept in agentrun
// so /v1/chat/completions and /v1/responses render the same text.
func BuildEmptyFallbackMessage(agent db.GratiaAgent, err error) *schema.Message {
	name := strings.TrimSpace(agent.Name)
	if name == "" {
		name = strings.TrimSpace(agent.Indicator)
	}
	if name == "" {
		name = "this assistant"
	}
	cause := "the underlying language model returned an empty response"
	if err != nil {
		msg := strings.TrimSpace(err.Error())
		switch {
		case errors.Is(err, llmgateway.ErrNoChoices):
			cause = "the underlying language model returned no completion (likely context too long or content filter)"
		case errors.Is(err, llmgateway.ErrUpstreamEmptyCompletion):
			cause = "the upstream model returned finish_reason=error with an empty message (common with Gemini+tools; retry or switch model)"
		// ponytail: opaque upstream strings; sentinels only when providers expose typed errors
		case strings.Contains(msg, "context length"):
			cause = "the prompt exceeded the model's context length limit"
		case strings.Contains(msg, "rate limit"), strings.Contains(msg, "rate_limit"):
			cause = "the upstream provider rate-limited the request"
		case strings.Contains(msg, "timeout"), strings.Contains(msg, "deadline"):
			cause = "the upstream provider timed out"
		}
	}
	text := fmt.Sprintf("[%s could not answer] %s. Try a shorter question, fewer attached documents, or a different model.", name, cause)
	return &schema.Message{Role: schema.Assistant, Content: text}
}
