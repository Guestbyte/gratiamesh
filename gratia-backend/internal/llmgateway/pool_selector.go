package llmgateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"sort"
	"strings"
	"time"
	"unicode"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const MaxSelectorQueryRunes = 500

// PoolSelectorTrace captures the System-1 selector decision for FinOps and run traces.
type PoolSelectorTrace struct {
	SelectorLLMID    string `json:"selector_llm_id,omitempty"`
	SelectorModel    string `json:"selector_model,omitempty"`
	SelectorProvider string `json:"selector_provider,omitempty"`
	ChosenLLMID      string `json:"chosen_llm_id,omitempty"`
	ChosenModel      string `json:"chosen_model,omitempty"`
	Reason           string `json:"reason,omitempty"`
	LatencyMs        int64  `json:"latency_ms,omitempty"`
	Fallback         bool   `json:"fallback"`
	FallbackReason   string `json:"fallback_reason,omitempty"`
	PromptTokens     int32  `json:"prompt_tokens,omitempty"`
	CompletionTokens int32  `json:"completion_tokens,omitempty"`
	Skipped          bool   `json:"skipped,omitempty"`
}

// PoolSelectorCallResult is returned by an upstream selector invocation (or test hook).
type PoolSelectorCallResult struct {
	Content          string
	PromptTokens     int32
	CompletionTokens int32
}

// PoolSelectorFunc invokes the selector LLM with a system prompt and truncated user query.
type PoolSelectorFunc func(ctx context.Context, systemPrompt, userPrompt string) (PoolSelectorCallResult, error)

func sanitizeSelectorQuery(q string) string {
	var b strings.Builder
	b.Grow(min(len(q), MaxSelectorQueryRunes*2))
	prevSpace := true
	runes := 0
	for _, r := range q {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			continue
		}
		if unicode.IsSpace(r) {
			if prevSpace {
				continue
			}
			b.WriteByte(' ')
			prevSpace = true
			runes++
		} else {
			b.WriteRune(r)
			prevSpace = false
			runes++
		}
		if runes >= MaxSelectorQueryRunes {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// ExtractLastUserMessageFromSchema extracts the last user message text from eino messages.
func ExtractLastUserMessageFromSchema(msgs []*schema.Message) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		m := msgs[i]
		if m == nil || m.Role != schema.User {
			continue
		}
		if s := sanitizeSelectorQuery(m.Content); s != "" {
			return s
		}
		var parts []string
		for _, p := range m.MultiContent {
			if p.Text != "" {
				parts = append(parts, p.Text)
			}
		}
		if s := sanitizeSelectorQuery(strings.Join(parts, " ")); s != "" {
			return s
		}
	}
	return ""
}

// ExtractLastUserMessageFromChatMessages extracts the last user message text from ChatMessage slices.
func ExtractLastUserMessageFromChatMessages(msgs []ChatMessage) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if !strings.EqualFold(msgs[i].Role, "user") {
			continue
		}
		if s := sanitizeSelectorQuery(extractTextFromAnyContent(msgs[i].Content)); s != "" {
			return s
		}
	}
	return ""
}

// ExtractLastUserMessageFromPayload extracts the last user message text from an OpenAI
// /v1/chat/completions ("messages") or /v1/responses ("input") JSON payload.
func ExtractLastUserMessageFromPayload(payload map[string]any) string {
	if payload == nil {
		return ""
	}
	if msgs, ok := payload["messages"].([]any); ok {
		for i := len(msgs) - 1; i >= 0; i-- {
			m, _ := msgs[i].(map[string]any)
			if m == nil {
				continue
			}
			role, _ := m["role"].(string)
			if !strings.EqualFold(role, "user") {
				continue
			}
			if s := sanitizeSelectorQuery(extractTextFromAnyContent(m["content"])); s != "" {
				return s
			}
		}
	}
	if inp, ok := payload["input"]; ok {
		switch v := inp.(type) {
		case string:
			return sanitizeSelectorQuery(v)
		case []any:
			for i := len(v) - 1; i >= 0; i-- {
				m, _ := v[i].(map[string]any)
				if m == nil {
					continue
				}
				role, _ := m["role"].(string)
				if role != "" && !strings.EqualFold(role, "user") {
					continue
				}
				if s := sanitizeSelectorQuery(extractTextFromAnyContent(m["content"])); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

func extractTextFromAnyContent(content any) string {
	switch c := content.(type) {
	case string:
		return c
	case []any:
		var parts []string
		for _, item := range c {
			m, _ := item.(map[string]any)
			if m == nil {
				continue
			}
			if t, ok := m["text"].(string); ok && t != "" {
				parts = append(parts, t)
			}
		}
		return strings.Join(parts, " ")
	default:
		return ""
	}
}

func buildSelectorPrompt(candidates []PoolCandidate) string {
	var b strings.Builder
	b.WriteString("You are a fast model router. Pick the single best candidate index (1..")
	b.WriteString(fmt.Sprintf("%d", len(candidates)))
	b.WriteString(") for the user query.\n")
	b.WriteString("Reply ONLY with compact JSON: {\"choice\":<1..N>,\"reason\":\"<max 12 words>\"}\n")
	b.WriteString("Candidates:\n")
	for i, c := range candidates {
		b.WriteString(fmt.Sprintf("%d. %s", i+1, c.LLM.Name))
		if c.EffectiveEffort != "" {
			b.WriteString(" [effort:" + c.EffectiveEffort + "]")
		}
		desc := strings.TrimSpace(c.Member.Description)
		if desc == "" {
			desc = "general"
		}
		b.WriteString(" — " + desc + "\n")
	}
	return b.String()
}

func parseSelectorChoice(raw string, maxChoice int) (int, string, bool) {
	s := strings.TrimSpace(raw)
	fence := "```"
	if strings.HasPrefix(s, fence) {
		if idx := strings.Index(s, "\n"); idx >= 0 {
			s = s[idx+1:]
		}
		if end := strings.LastIndex(s, fence); end >= 0 {
			s = s[:end]
		}
		s = strings.TrimSpace(s)
	}
	if start := strings.IndexByte(s, '{'); start >= 0 {
		if end := strings.LastIndexByte(s, '}'); end > start {
			s = s[start : end+1]
		}
	}
	var parsed struct {
		Choice int    `json:"choice"`
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal([]byte(s), &parsed); err != nil {
		return 0, "", false
	}
	if parsed.Choice < 1 || parsed.Choice > maxChoice {
		return 0, "", false
	}
	reason := sanitizeSelectorQuery(parsed.Reason)
	if len([]rune(reason)) > 160 {
		reason = string([]rune(reason)[:160])
	}
	return parsed.Choice, reason, true
}

func sortByPriority(in []PoolCandidate) []PoolCandidate {
	out := make([]PoolCandidate, len(in))
	copy(out, in)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Index < out[j].Index
	})
	return out
}

// selectAutoCandidate runs the System-1 selector on already-filtered eligible candidates.
// On single candidate, empty query, timeout, upstream error, or invalid output it falls
// back cleanly to priority order without blocking the request.
func selectAutoCandidate(
	ctx context.Context,
	q *db.Queries,
	poolLLM db.GratiaLLM,
	cfg PoolRouteConfig,
	eligible []PoolCandidate,
	req PoolRequestRequirements,
) ([]PoolCandidate, *PoolSelectorTrace) {
	baseline := sortByPriority(eligible)
	if len(baseline) <= 1 {
		tr := &PoolSelectorTrace{
			SelectorLLMID: cfg.SelectorLLMID,
			Skipped:       true,
			Reason:        "single_candidate",
		}
		if len(baseline) == 1 {
			tr.ChosenLLMID = baseline[0].LLM.ID.String()
			tr.ChosenModel = EffectiveModelName(baseline[0].LLM.ModelName, baseline[0].LLM.Name)
		}
		return baseline, tr
	}

	query := sanitizeSelectorQuery(req.SelectorQuery)
	if query == "" {
		return baseline, &PoolSelectorTrace{
			SelectorLLMID:  cfg.SelectorLLMID,
			Skipped:        true,
			Fallback:       true,
			FallbackReason: "empty_query",
			ChosenLLMID:    baseline[0].LLM.ID.String(),
			ChosenModel:    EffectiveModelName(baseline[0].LLM.ModelName, baseline[0].LLM.Name),
		}
	}

	timeoutMs := cfg.SelectorTimeoutMs
	if timeoutMs <= 0 {
		timeoutMs = DefaultPoolSelectorTimeoutMs
	}
	tr := &PoolSelectorTrace{
		SelectorLLMID: cfg.SelectorLLMID,
	}

	var selectorRow db.GratiaLLM
	callFn := req.SelectorCall
	if callFn == nil {
		if q == nil || cfg.SelectorLLMID == "" {
			tr.Fallback = true
			tr.FallbackReason = "selector_unconfigured"
			tr.ChosenLLMID = baseline[0].LLM.ID.String()
			tr.ChosenModel = EffectiveModelName(baseline[0].LLM.ModelName, baseline[0].LLM.Name)
			return baseline, tr
		}
		sid, err := uuid.Parse(cfg.SelectorLLMID)
		if err != nil {
			tr.Fallback = true
			tr.FallbackReason = "invalid_selector_id"
			tr.ChosenLLMID = baseline[0].LLM.ID.String()
			tr.ChosenModel = EffectiveModelName(baseline[0].LLM.ModelName, baseline[0].LLM.Name)
			return baseline, tr
		}
		row, err := q.GetLLMByID(ctx, sid)
		if err != nil || !row.Enabled || IsPoolLLM(row) {
			tr.Fallback = true
			tr.FallbackReason = "selector_unavailable"
			tr.ChosenLLMID = baseline[0].LLM.ID.String()
			tr.ChosenModel = EffectiveModelName(baseline[0].LLM.ModelName, baseline[0].LLM.Name)
			return baseline, tr
		}
		selectorRow = row
		tr.SelectorModel = EffectiveModelName(row.ModelName, row.Name)
		tr.SelectorProvider = row.Provider
		callFn = func(selCtx context.Context, sysPrompt, usrPrompt string) (PoolSelectorCallResult, error) {
			return invokeSelectorLLM(selCtx, q, row, sysPrompt, usrPrompt)
		}
	}

	selCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()

	sysPrompt := buildSelectorPrompt(baseline)
	usrPrompt := "Query: " + query
	t0 := time.Now()
	res, err := callFn(selCtx, sysPrompt, usrPrompt)
	tr.LatencyMs = time.Since(t0).Milliseconds()
	tr.PromptTokens = res.PromptTokens
	tr.CompletionTokens = res.CompletionTokens

	if err != nil {
		tr.Fallback = true
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(selCtx.Err(), context.DeadlineExceeded) {
			tr.FallbackReason = "timeout"
		} else {
			tr.FallbackReason = "error"
		}
		tr.ChosenLLMID = baseline[0].LLM.ID.String()
		tr.ChosenModel = EffectiveModelName(baseline[0].LLM.ModelName, baseline[0].LLM.Name)
		recordSelectorUsageIfAny(ctx, q, poolLLM, selectorRow, tr)
		return baseline, tr
	}

	choice, reason, ok := parseSelectorChoice(res.Content, len(baseline))
	if !ok {
		tr.Fallback = true
		tr.FallbackReason = "invalid_response"
		tr.ChosenLLMID = baseline[0].LLM.ID.String()
		tr.ChosenModel = EffectiveModelName(baseline[0].LLM.ModelName, baseline[0].LLM.Name)
		recordSelectorUsageIfAny(ctx, q, poolLLM, selectorRow, tr)
		return baseline, tr
	}

	idx := choice - 1
	chosen := baseline[idx]
	tr.ChosenLLMID = chosen.LLM.ID.String()
	tr.ChosenModel = EffectiveModelName(chosen.LLM.ModelName, chosen.LLM.Name)
	tr.Reason = reason
	tr.Fallback = false

	ordered := make([]PoolCandidate, 0, len(baseline))
	ordered = append(ordered, chosen)
	for i, c := range baseline {
		if i != idx {
			ordered = append(ordered, c)
		}
	}
	recordSelectorUsageIfAny(ctx, q, poolLLM, selectorRow, tr)
	return ordered, tr
}

func invokeSelectorLLM(ctx context.Context, q *db.Queries, selectorRow db.GratiaLLM, sysPrompt, usrPrompt string) (PoolSelectorCallResult, error) {
	route, err := ResolveLLMUpstreamRoute(ctx, q, selectorRow)
	if err != nil {
		return PoolSelectorCallResult{}, err
	}
	temp := 0.0
	chatReq := ChatRequest{
		Model: route.ModelID,
		Messages: []ChatMessage{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: usrPrompt},
		},
		Stream:      false,
		Temperature: &temp,
	}
	if selectorRow.ReasoningEffort.Valid && strings.TrimSpace(selectorRow.ReasoningEffort.String) != "" {
		chatReq.Reasoning = &ChatReasoning{Effort: strings.TrimSpace(selectorRow.ReasoningEffort.String)}
	}
	body, err := route.Gateway.ChatCompletions(ctx, chatReq)
	if err != nil {
		return PoolSelectorCallResult{}, err
	}
	defer body.Close()
	raw, err := io.ReadAll(io.LimitReader(body, 64*1024))
	if err != nil {
		return PoolSelectorCallResult{}, err
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return PoolSelectorCallResult{}, err
	}
	content := ""
	if len(parsed.Choices) > 0 {
		content = parsed.Choices[0].Message.Content
	}
	inTok, outTok := parseUsageJSON(raw)
	return PoolSelectorCallResult{
		Content:          content,
		PromptTokens:     inTok,
		CompletionTokens: outTok,
	}, nil
}

// recordSelectorUsageIfAny logs the selector LLM's own token cost under its real llm_id
// without attaching the parent pool's resolution trace or polluting UsageAccumulator.
func recordSelectorUsageIfAny(ctx context.Context, q *db.Queries, poolLLM, selectorRow db.GratiaLLM, tr *PoolSelectorTrace) {
	if q == nil || selectorRow.ID == uuid.Nil || tr == nil {
		return
	}
	if tr.PromptTokens == 0 && tr.CompletionTokens == 0 {
		return
	}
	var actor uuid.UUID
	if s, err := auth.CurrentUserID(ctx); err == nil {
		actor, _ = uuid.Parse(s)
	}
	bgCtx := context.WithoutCancel(ctx)
	userID, err := q.GetIngestionUsageUser(bgCtx, actor, uuid.Nil)
	if err != nil {
		log.Printf("usage_log: pool selector user lookup failed: %v", err)
		return
	}
	meta, _ := json.Marshal(map[string]any{
		"role":            "pool_selector",
		"route_id":        poolLLM.ID.String(),
		"requested_model": poolLLM.Name,
		"chosen_llm_id":   tr.ChosenLLMID,
		"chosen_model":    tr.ChosenModel,
		"reason":          tr.Reason,
		"fallback":        tr.Fallback,
		"fallback_reason": tr.FallbackReason,
	})
	p := db.InsertUsageLogParams{
		UserID:     userID,
		LLMID:      uuid.NullUUID{UUID: selectorRow.ID, Valid: true},
		Model:      EffectiveModelName(selectorRow.ModelName, selectorRow.Name),
		Operation:  "chat",
		Source:     "raw",
		TokensIn:   tr.PromptTokens,
		TokensOut:  tr.CompletionTokens,
		LatencyMs:  pgtype.Int4{Int32: int32(tr.LatencyMs), Valid: true},
		StatusCode: pgtype.Int4{Int32: 200, Valid: true},
		Metadata:   meta,
	}
	if acc := UsageAccumulatorFromContext(ctx); acc != nil && acc.captured {
		if acc.runID != uuid.Nil {
			p.RunID = uuid.NullUUID{UUID: acc.runID, Valid: true}
		}
		if acc.agentID != uuid.Nil {
			p.AgentID = uuid.NullUUID{UUID: acc.agentID, Valid: true}
		}
	}
	// Pass context.Background() so RecordUsageLog never inherits or merges parent pool trace.
	if err := RecordUsageLog(context.Background(), q, p); err != nil {
		log.Printf("usage_log: pool selector record failed: %v", err)
	}
}
