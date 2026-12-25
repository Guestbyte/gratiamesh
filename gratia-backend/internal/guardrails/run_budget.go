package guardrails

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Kind labels for per-run / post-response guardrails (Prometheus).
const (
	KindTokenQuota         = "token_quota"
	KindSpendCap           = "spend_cap"
	KindMaxRetries         = "max_retries"
	KindRequireRAGCitation = "require_rag_citation"
	KindDoomLoop           = "doom_loop"
	KindContentFilter      = "content_filter"
)

// DefaultDoomLoopThreshold is used when run_budget omits doom_loop_threshold (0 = off).
const DefaultDoomLoopThreshold = 0

// DefaultMaxToolRounds is used when run_budget omits max_tool_rounds (legacy leaf loop).
const DefaultMaxToolRounds = 10

// Default refusal / stop messages (English; presets may override via JSON message fields).
const (
	DefaultSpendCapMessage        = "This agent reached the token ceiling for this run. Reformulate the question or contact your platform admin."
	DefaultMaxRetriesMessage      = "This agent reached the maximum number of steps for this run. Reduce task complexity or raise the agent run budget."
	DefaultCitationMissingMessage = "No verified knowledge sources were retrieved for this answer. I cannot respond without a citable source."
	DefaultContentFilterMessage   = "I cannot fulfill this request because it violates safety and security policies."
)

// FormatMaxLLMCallsMessage names the LLM-call cap (used/limit).
func FormatMaxLLMCallsMessage(used, limit int64) string {
	return fmt.Sprintf(
		"This agent reached the maximum number of LLM calls (%d/%d). Reduce task complexity or raise max_llm_calls in the agent run budget.",
		used, limit,
	)
}

// FormatMaxToolRoundsMessage names the tool-round cap. One round = one model
// turn that may invoke several tools in parallel.
func FormatMaxToolRoundsMessage(used, limit int64) string {
	return fmt.Sprintf(
		"This agent reached the maximum number of tool rounds (%d/%d). One round is one model turn that may call several tools. Reduce task complexity or raise max_tool_rounds.",
		used, limit,
	)
}

// RunBudget is the JSON shape stored in agents.run_budget (G1.6).
// Zero / omitted fields mean unlimited for that dimension (except tool rounds
// which fall back to DefaultMaxToolRounds in the supervisor when unset).
type RunBudget struct {
	MaxTokensPerRun   int64  `json:"max_tokens_per_run,omitempty"`
	MaxLLMCalls       int    `json:"max_llm_calls,omitempty"`
	MaxToolRounds     int    `json:"max_tool_rounds,omitempty"`
	SpendCapMessage   string `json:"spend_cap_message,omitempty"`
	MaxRetriesMessage string `json:"max_retries_message,omitempty"`
	DoomLoopThreshold int    `json:"doom_loop_threshold,omitempty"`
	// ToolRoundsSet is true when max_tool_rounds was present in JSON (including 0).
	// Internal: not serialized; set by ParseRunBudget.
	ToolRoundsSet bool `json:"-"`
	// DoomLoopThresholdSet is true when doom_loop_threshold was present in JSON.
	DoomLoopThresholdSet bool `json:"-"`
}

// ParseRunBudget decodes JSONB. Empty/null → (nil, nil).
func ParseRunBudget(raw []byte) (*RunBudget, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, fmt.Errorf("parse run_budget: %w", err)
	}
	var b RunBudget
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("parse run_budget: %w", err)
	}
	_, b.ToolRoundsSet = probe["max_tool_rounds"]
	_, b.DoomLoopThresholdSet = probe["doom_loop_threshold"]
	b.SpendCapMessage = strings.TrimSpace(b.SpendCapMessage)
	b.MaxRetriesMessage = strings.TrimSpace(b.MaxRetriesMessage)
	return &b, nil
}

// NormalizeRunBudget clamps values. Nil stays nil. Empty object → nil (no caps).
func NormalizeRunBudget(b *RunBudget) (*RunBudget, error) {
	if b == nil {
		return nil, nil
	}
	out := &RunBudget{
		SpendCapMessage:      b.SpendCapMessage,
		MaxRetriesMessage:    b.MaxRetriesMessage,
		ToolRoundsSet:        b.ToolRoundsSet,
		DoomLoopThresholdSet: b.DoomLoopThresholdSet,
	}
	if b.MaxTokensPerRun < 0 {
		return nil, fmt.Errorf("max_tokens_per_run must be >= 0")
	}
	if b.MaxLLMCalls < 0 {
		return nil, fmt.Errorf("max_llm_calls must be >= 0")
	}
	if b.MaxToolRounds < 0 {
		return nil, fmt.Errorf("max_tool_rounds must be >= 0")
	}
	if b.DoomLoopThreshold < 0 {
		return nil, fmt.Errorf("doom_loop_threshold must be >= 0")
	}
	out.MaxTokensPerRun = b.MaxTokensPerRun
	out.MaxLLMCalls = b.MaxLLMCalls
	out.MaxToolRounds = b.MaxToolRounds
	out.DoomLoopThreshold = b.DoomLoopThreshold
	if out.MaxTokensPerRun == 0 && out.MaxLLMCalls == 0 && !out.ToolRoundsSet && !out.DoomLoopThresholdSet {
		return nil, nil
	}
	return out, nil
}

// RunBudgetToJSON returns JSONB bytes, or nil for SQL NULL.
func RunBudgetToJSON(b *RunBudget) ([]byte, error) {
	norm, err := NormalizeRunBudget(b)
	if err != nil {
		return nil, err
	}
	if norm == nil {
		return nil, nil
	}
	payload := map[string]any{}
	if norm.MaxTokensPerRun > 0 {
		payload["max_tokens_per_run"] = norm.MaxTokensPerRun
	}
	if norm.MaxLLMCalls > 0 {
		payload["max_llm_calls"] = norm.MaxLLMCalls
	}
	if norm.ToolRoundsSet {
		payload["max_tool_rounds"] = norm.MaxToolRounds
	}
	if norm.DoomLoopThresholdSet {
		payload["doom_loop_threshold"] = norm.DoomLoopThreshold
	}
	if norm.SpendCapMessage != "" {
		payload["spend_cap_message"] = norm.SpendCapMessage
	}
	if norm.MaxRetriesMessage != "" {
		payload["max_retries_message"] = norm.MaxRetriesMessage
	}
	if len(payload) == 0 {
		return nil, nil
	}
	return json.Marshal(payload)
}

// EffectiveMaxToolRounds returns the tool-round cap for a run.
// Explicit 0 in JSON means "no tool rounds allowed". Unset → DefaultMaxToolRounds.
func EffectiveMaxToolRounds(b *RunBudget) int {
	if b != nil && b.ToolRoundsSet {
		return b.MaxToolRounds
	}
	return DefaultMaxToolRounds
}

// EffectiveDoomLoopThreshold returns consecutive identical tool-call cap (0 = disabled).
func EffectiveDoomLoopThreshold(b *RunBudget) int {
	if b != nil && b.DoomLoopThresholdSet {
		return b.DoomLoopThreshold
	}
	return DefaultDoomLoopThreshold
}

// CheckSpendCap returns a blocking Decision when used tokens reach the cap.
func CheckSpendCap(b *RunBudget, usedTokens int64) Decision {
	if b == nil || b.MaxTokensPerRun <= 0 {
		return Decision{Allow: true}
	}
	if usedTokens < b.MaxTokensPerRun {
		return Decision{
			Allow:   true,
			Subject: SubjectAgent,
			Used:    usedTokens,
			Limit:   b.MaxTokensPerRun,
		}
	}
	msg := b.SpendCapMessage
	if msg == "" {
		msg = DefaultSpendCapMessage
	}
	return Decision{
		Allow:   false,
		Subject: SubjectAgent,
		Message: msg,
		Used:    usedTokens,
		Limit:   b.MaxTokensPerRun,
	}
}

// CheckMaxLLMCalls blocks when the next call would exceed the cap.
// llmCallsSoFar is the count of Generate calls already completed.
func CheckMaxLLMCalls(b *RunBudget, llmCallsSoFar int) Decision {
	if b == nil || b.MaxLLMCalls <= 0 {
		return Decision{Allow: true}
	}
	if llmCallsSoFar < b.MaxLLMCalls {
		return Decision{Allow: true, Subject: SubjectAgent, Used: int64(llmCallsSoFar), Limit: int64(b.MaxLLMCalls)}
	}
	used := int64(llmCallsSoFar)
	limit := int64(b.MaxLLMCalls)
	msg := b.MaxRetriesMessage
	if msg == "" {
		msg = FormatMaxLLMCallsMessage(used, limit)
	}
	return Decision{
		Allow:   false,
		Subject: SubjectAgent,
		Message: msg,
		Used:    used,
		Limit:   limit,
	}
}

// CheckMaxToolRounds blocks when the next tool round would exceed the cap.
// toolRoundsSoFar is completed tool batches; nextRound is toolRoundsSoFar+1.
func CheckMaxToolRounds(b *RunBudget, toolRoundsSoFar int) Decision {
	max := EffectiveMaxToolRounds(b)
	if max < 0 {
		return Decision{Allow: true}
	}
	if toolRoundsSoFar < max {
		return Decision{Allow: true, Subject: SubjectAgent, Used: int64(toolRoundsSoFar), Limit: int64(max)}
	}
	used := int64(toolRoundsSoFar)
	limit := int64(max)
	msg := FormatMaxToolRoundsMessage(used, limit)
	if b != nil && b.MaxRetriesMessage != "" {
		msg = b.MaxRetriesMessage
	}
	return Decision{
		Allow:   false,
		Subject: SubjectAgent,
		Message: msg,
		Used:    used,
		Limit:   limit,
	}
}
