package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/go-chi/chi/v5/middleware"
)

// chatRequestMeta carries the fields we surface in [chat] log lines. Parsed
// once from the OpenAI-compatible body in parseChatRequestMeta and reused by
// logChatStart/logChatSuccess/logChatFailure so every log line for a given
// request reports the same snapshot of parameters.
type chatRequestMeta struct {
	Model           string
	Stream          bool
	MessageCount    int
	ToolsCount      int
	HasTemperature  bool
	Temperature     float64
	HasMaxTokens    bool
	MaxTokens       int
	LastUserPreview string
	UserAgent       string
	ClientIP        string
}

func chatRequestID(ctx context.Context) string {
	if id := middleware.GetReqID(ctx); id != "" {
		return id
	}
	return "-"
}

func chatUserLabel(ctx context.Context) string {
	id, err := auth.CurrentUserID(ctx)
	if err != nil || id == "" {
		return "-"
	}
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func parseChatRequestMeta(rawBody []byte) chatRequestMeta {
	var req struct {
		Model       string            `json:"model"`
		Stream      bool              `json:"stream"`
		Messages    []json.RawMessage `json:"messages"`
		Tools       []json.RawMessage `json:"tools"`
		Temperature *float64          `json:"temperature"`
		MaxTokens   *int              `json:"max_tokens"`
	}
	_ = json.Unmarshal(rawBody, &req)

	meta := chatRequestMeta{
		Model:        strings.TrimSpace(req.Model),
		Stream:       req.Stream,
		MessageCount: len(req.Messages),
		ToolsCount:   len(req.Tools),
	}
	if req.Temperature != nil {
		meta.HasTemperature = true
		meta.Temperature = *req.Temperature
	}
	if req.MaxTokens != nil {
		meta.HasMaxTokens = true
		meta.MaxTokens = *req.MaxTokens
	}
	if preview, ok := lastUserTextFromRaw(req.Messages); ok {
		meta.LastUserPreview = preview
	}
	return meta
}

// enrichChatRequestMeta fills transport-level fields (UA, IP) on a parsed
// meta. Safe to call after the request body has been read.
func enrichChatRequestMeta(meta chatRequestMeta, ua, ip string) chatRequestMeta {
	meta.UserAgent = strings.TrimSpace(ua)
	meta.ClientIP = strings.TrimSpace(ip)
	return meta
}

func lastUserTextFromRaw(messages []json.RawMessage) (string, bool) {
	for i := len(messages) - 1; i >= 0; i-- {
		var m struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		}
		if err := json.Unmarshal(messages[i], &m); err != nil {
			continue
		}
		if strings.TrimSpace(m.Role) != "user" {
			continue
		}
		if len(m.Content) == 0 || string(m.Content) == "null" {
			continue
		}
		if m.Content[0] == '"' {
			var s string
			if err := json.Unmarshal(m.Content, &s); err == nil {
				s = strings.TrimSpace(s)
				if s != "" {
					return s, true
				}
			}
		}
		s := strings.TrimSpace(string(m.Content))
		if s != "" {
			return s, true
		}
	}
	return "", false
}

func truncateForLog(s string, max int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

// summarizeUpstreamError extracts a short message from Bifrost/OpenAI error JSON.
func summarizeUpstreamError(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var wrap struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &wrap); err == nil && wrap.Error.Message != "" {
		return truncateForLog(wrap.Error.Message, 240)
	}
	return truncateForLog(string(body), 240)
}

func logChatLine(ctx context.Context, parts ...string) {
	log.Printf("[chat] req_id=%s user=%s %s",
		chatRequestID(ctx),
		chatUserLabel(ctx),
		strings.Join(parts, " "),
	)
}

// chatMetaFields renders the request-parameter fields shared by all [chat]
// log lines for a given request. Keeps formatting consistent across start,
// success and failure paths.
func chatMetaFields(meta chatRequestMeta) []string {
	parts := make([]string, 0, 8)
	if meta.Model != "" {
		parts = append(parts, fmt.Sprintf("model=%q", meta.Model))
	}
	if meta.Stream {
		parts = append(parts, "stream=true")
	}
	if meta.MessageCount > 0 {
		parts = append(parts, fmt.Sprintf("messages=%d", meta.MessageCount))
	}
	if meta.ToolsCount > 0 {
		parts = append(parts, fmt.Sprintf("tools=%d", meta.ToolsCount))
	}
	if meta.HasTemperature {
		parts = append(parts, fmt.Sprintf("temp=%.2f", meta.Temperature))
	}
	if meta.HasMaxTokens {
		parts = append(parts, fmt.Sprintf("max_tokens=%d", meta.MaxTokens))
	}
	if meta.LastUserPreview != "" {
		parts = append(parts, fmt.Sprintf("user_msg=%q", truncateForLog(meta.LastUserPreview, 120)))
	}
	if meta.UserAgent != "" {
		parts = append(parts, fmt.Sprintf("ua=%q", truncateForLog(meta.UserAgent, 80)))
	}
	if meta.ClientIP != "" {
		parts = append(parts, fmt.Sprintf("ip=%q", meta.ClientIP))
	}
	return parts
}

// logChatStart emits a single [chat] start=... line at the very top of the
// handler so operators can correlate all subsequent log lines for a request
// even when routing fails early (before prepare / agent / upstream).
func logChatStart(ctx context.Context, meta chatRequestMeta) {
	parts := append([]string{"start=true"}, chatMetaFields(meta)...)
	logChatLine(ctx, strings.Join(parts, " "))
}

// logChatAgentSuccess emits a success line for the agent-target path
// (runAgentChatCompletions), which doesn't go through Bifrost and therefore
// has no LLM/provider to log — only the agent indicator + body-derived
// summary.
func logChatAgentSuccess(ctx context.Context, meta chatRequestMeta, agent db.GratiaAgent, latencyMs int, body []byte) {
	parts := []string{
		"status=200",
		"path=agent",
		fmt.Sprintf("latency_ms=%d", latencyMs),
	}
	parts = append(parts, chatMetaFields(meta)...)
	parts = append(parts, fmt.Sprintf("agent_id=%s", agent.ID))
	parts = append(parts, fmt.Sprintf("agent_indicator=%q", agent.Indicator))
	if finish, preview, tcount, ok := parseOpenAICompletionSummary(body); ok {
		if finish != "" {
			parts = append(parts, fmt.Sprintf("finish_reason=%q", finish))
		}
		if tcount > 0 {
			parts = append(parts, fmt.Sprintf("response_tool_calls=%d", tcount))
		}
		if preview != "" {
			parts = append(parts, fmt.Sprintf("response_preview=%q", truncateForLog(preview, 160)))
		}
	}
	logChatLine(ctx, strings.Join(parts, " "))
}

func logChatFailure(ctx context.Context, stage string, meta chatRequestMeta, err error) {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	parts := []string{fmt.Sprintf("stage=%s", stage)}
	parts = append(parts, chatMetaFields(meta)...)
	if msg != "" {
		parts = append(parts, fmt.Sprintf("error=%q", truncateForLog(msg, 240)))
	}
	logChatLine(ctx, strings.Join(parts, " "))
}

// parseOpenAICompletionSummary extracts finish_reason + content preview from
// an OpenAI-compatible chat completion body. Returns ok=false if the body is
// not parseable (e.g. an SSE stream we buffered as raw text).
func parseOpenAICompletionSummary(body []byte) (finishReason string, contentPreview string, toolCallsCount int, ok bool) {
	if len(body) == 0 {
		return "", "", 0, false
	}
	var resp struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content   string            `json:"content"`
				ToolCalls []json.RawMessage `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &resp); err != nil || len(resp.Choices) == 0 {
		return "", "", 0, false
	}
	c := resp.Choices[0]
	return c.FinishReason, c.Message.Content, len(c.Message.ToolCalls), true
}

func logChatSuccess(ctx context.Context, meta chatRequestMeta, llm db.GratiaLLM, bifrostModel string, statusCode int, latencyMs int, tokensIn, tokensOut int32, body []byte) {
	parts := []string{
		fmt.Sprintf("status=%d", statusCode),
		fmt.Sprintf("latency_ms=%d", latencyMs),
		fmt.Sprintf("tokens_in=%d", tokensIn),
		fmt.Sprintf("tokens_out=%d", tokensOut),
	}
	parts = append(parts, chatMetaFields(meta)...)
	if bifrostModel != "" {
		parts = append(parts, fmt.Sprintf("bifrost_model=%q", bifrostModel))
	}
	parts = append(parts, fmt.Sprintf("llm_id=%s", llm.ID))
	parts = append(parts, fmt.Sprintf("provider=%q", llm.Provider))
	if finish, preview, tcount, ok := parseOpenAICompletionSummary(body); ok {
		if finish != "" {
			parts = append(parts, fmt.Sprintf("finish_reason=%q", finish))
		}
		if tcount > 0 {
			parts = append(parts, fmt.Sprintf("response_tool_calls=%d", tcount))
		}
		if preview != "" {
			parts = append(parts, fmt.Sprintf("response_preview=%q", truncateForLog(preview, 160)))
		}
	}
	logChatLine(ctx, strings.Join(parts, " "))
}

func logChatUpstreamIssue(ctx context.Context, meta chatRequestMeta, llm db.GratiaLLM, bifrostModel string, statusCode int, latencyMs int, body []byte) {
	parts := []string{
		fmt.Sprintf("upstream_status=%d", statusCode),
		fmt.Sprintf("latency_ms=%d", latencyMs),
	}
	parts = append(parts, chatMetaFields(meta)...)
	if bifrostModel != "" {
		parts = append(parts, fmt.Sprintf("bifrost_model=%q", bifrostModel))
	}
	parts = append(parts, fmt.Sprintf("llm_id=%s", llm.ID))
	if detail := summarizeUpstreamError(body); detail != "" {
		parts = append(parts, fmt.Sprintf("upstream_error=%q", detail))
	}
	logChatLine(ctx, strings.Join(parts, " "))
}

func bifrostModelFromBody(body []byte) string {
	var req struct {
		Model string `json:"model"`
	}
	_ = json.Unmarshal(body, &req)
	return req.Model
}

// clientIPFromRequest returns the best-effort client IP for logging. We prefer
// chi's RealIP middleware (already mounted) and fall back to RemoteAddr.
func clientIPFromRequest(r *http.Request) string {
	if r == nil {
		return ""
	}
	if v := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); v != "" {
		if idx := strings.Index(v, ","); idx > 0 {
			v = v[:idx]
		}
		return strings.TrimSpace(v)
	}
	if v := strings.TrimSpace(r.Header.Get("X-Real-IP")); v != "" {
		return v
	}
	host := r.RemoteAddr
	if idx := strings.LastIndex(host, ":"); idx > 0 {
		host = host[:idx]
	}
	return strings.TrimSpace(host)
}
