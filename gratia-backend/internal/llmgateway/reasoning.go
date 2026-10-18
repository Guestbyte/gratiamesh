package llmgateway

import (
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
)

// Canonical reasoning effort levels (Bifrost / OpenRouter).
const (
	ReasoningEffortNone    = "none"
	ReasoningEffortMinimal = "minimal"
	ReasoningEffortLow     = "low"
	ReasoningEffortMedium  = "medium"
	ReasoningEffortHigh    = "high"
	ReasoningEffortXHigh   = "xhigh"
)

var allowedReasoningEfforts = map[string]struct{}{
	ReasoningEffortNone:    {},
	ReasoningEffortMinimal: {},
	ReasoningEffortLow:     {},
	ReasoningEffortMedium:  {},
	ReasoningEffortHigh:    {},
	ReasoningEffortXHigh:   {},
}

// NormalizeReasoningEffort trims and lowercases s. Empty → ("", true) meaning unset.
// Unknown values → ("", false).
func NormalizeReasoningEffort(s string) (string, bool) {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" {
		return "", true
	}
	if _, ok := allowedReasoningEfforts[v]; !ok {
		return "", false
	}
	return v, true
}

// ReasoningEffortField turns an optional API string into pgtype.Text.
// nil or blank → NULL (inherit / omit). Invalid values return Valid:false and ok=false.
func ReasoningEffortField(s *string) (pgtype.Text, bool) {
	if s == nil {
		return pgtype.Text{}, true
	}
	v, ok := NormalizeReasoningEffort(*s)
	if !ok {
		return pgtype.Text{}, false
	}
	if v == "" {
		return pgtype.Text{}, true
	}
	return pgtype.Text{String: v, Valid: true}, true
}

// EffectiveReasoningEffort: agent override when set, else LLM, else nil (omit upstream).
func EffectiveReasoningEffort(agent, llm pgtype.Text) *string {
	if agent.Valid {
		v := strings.TrimSpace(agent.String)
		if v != "" {
			return &v
		}
	}
	if llm.Valid {
		v := strings.TrimSpace(llm.String)
		if v != "" {
			return &v
		}
	}
	return nil
}

// ResolveChatReasoning gives a caller-provided reasoning object precedence over
// the agent/LLM defaults. When the caller omits the object, it resolves the
// configured agent override followed by the linked LLM default; nil means omit.
func ResolveChatReasoning(agent, llm pgtype.Text, requested *ChatReasoning) *ChatReasoning {
	if requested != nil {
		resolved := *requested
		if requested.MaxTokens != nil {
			maxTokens := *requested.MaxTokens
			resolved.MaxTokens = &maxTokens
		}
		return &resolved
	}
	if effort := EffectiveReasoningEffort(agent, llm); effort != nil {
		return &ChatReasoning{Effort: *effort}
	}
	return nil
}

// InjectReasoningIfAbsent adds reasoning.effort to an OpenAI-compatible payload
// when the client did not already supply a reasoning object.
func InjectReasoningIfAbsent(payload map[string]any, effort *string) {
	if effort == nil || payload == nil {
		return
	}
	if _, ok := payload["reasoning"]; ok {
		return
	}
	v := strings.TrimSpace(*effort)
	if v == "" {
		return
	}
	payload["reasoning"] = map[string]any{"effort": v}
}
