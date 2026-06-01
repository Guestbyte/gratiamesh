package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/go-chi/chi/v5/middleware"
)

type chatRequestMeta struct {
	Model        string
	Stream       bool
	MessageCount int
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
		Model    string            `json:"model"`
		Stream   bool              `json:"stream"`
		Messages []json.RawMessage `json:"messages"`
	}
	_ = json.Unmarshal(rawBody, &req)
	return chatRequestMeta{
		Model:        strings.TrimSpace(req.Model),
		Stream:       req.Stream,
		MessageCount: len(req.Messages),
	}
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

func logChatFailure(ctx context.Context, stage string, meta chatRequestMeta, err error) {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	extra := fmt.Sprintf("stage=%s", stage)
	if meta.Model != "" {
		extra += fmt.Sprintf(" model_requested=%q", meta.Model)
	}
	if meta.Stream {
		extra += " stream=true"
	}
	if meta.MessageCount > 0 {
		extra += fmt.Sprintf(" messages=%d", meta.MessageCount)
	}
	if msg != "" {
		extra += fmt.Sprintf(" error=%q", msg)
	}
	logChatLine(ctx, extra)
}

func logChatSuccess(ctx context.Context, meta chatRequestMeta, llm db.GratiaLLM, bifrostModel string, statusCode int, latencyMs int, tokensIn, tokensOut int32) {
	parts := []string{
		fmt.Sprintf("status=%d", statusCode),
		fmt.Sprintf("latency_ms=%d", latencyMs),
		fmt.Sprintf("tokens_in=%d", tokensIn),
		fmt.Sprintf("tokens_out=%d", tokensOut),
	}
	if meta.Model != "" {
		parts = append(parts, fmt.Sprintf("model_requested=%q", meta.Model))
	}
	if bifrostModel != "" {
		parts = append(parts, fmt.Sprintf("bifrost_model=%q", bifrostModel))
	}
	parts = append(parts, fmt.Sprintf("llm_id=%s", llm.ID))
	parts = append(parts, fmt.Sprintf("provider=%q", llm.Provider))
	if meta.Stream {
		parts = append(parts, "stream=true")
	}
	if meta.MessageCount > 0 {
		parts = append(parts, fmt.Sprintf("messages=%d", meta.MessageCount))
	}
	logChatLine(ctx, strings.Join(parts, " "))
}

func logChatUpstreamIssue(ctx context.Context, meta chatRequestMeta, llm db.GratiaLLM, bifrostModel string, statusCode int, latencyMs int, body []byte) {
	parts := []string{
		fmt.Sprintf("upstream_status=%d", statusCode),
		fmt.Sprintf("latency_ms=%d", latencyMs),
	}
	if meta.Model != "" {
		parts = append(parts, fmt.Sprintf("model_requested=%q", meta.Model))
	}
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
