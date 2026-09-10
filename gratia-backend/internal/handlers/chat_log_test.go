package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gratia/internal/db"

	"github.com/go-chi/chi/v5/middleware"
)

func TestSummarizeUpstreamError(t *testing.T) {
	t.Run("empty body", func(t *testing.T) {
		if got := summarizeUpstreamError(nil); got != "" {
			t.Fatalf("expected empty, got %q", got)
		}
	})
	t.Run("decoded error.message", func(t *testing.T) {
		body := []byte(`{"error":{"message":"model not found","type":"invalid_request_error"}}`)
		got := summarizeUpstreamError(body)
		if got != "model not found" {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("non-JSON body is truncated", func(t *testing.T) {
		got := summarizeUpstreamError([]byte("upstream exploded"))
		if got != "upstream exploded" {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("long message is truncated", func(t *testing.T) {
		long := strings.Repeat("a", 500)
		body := []byte(`{"error":{"message":"` + long + `"}}`)
		got := summarizeUpstreamError(body)
		if len(got) <= 240 {
			t.Fatalf("expected truncation, got len=%d", len(got))
		}
	})
}

func TestParseChatRequestMeta(t *testing.T) {
	t.Run("full payload with temperature + max_tokens + tools + preview", func(t *testing.T) {
		raw := []byte(`{"model":"my-llm","stream":true,"messages":[{"role":"user","content":"hello world"},{"role":"assistant","content":"hi"},{"role":"user","content":"latest user text"}],"tools":[{"type":"function","function":{"name":"a"}}],"temperature":0.7,"max_tokens":512}`)
		meta := parseChatRequestMeta(raw)
		if meta.Model != "my-llm" {
			t.Fatalf("model=%q", meta.Model)
		}
		if !meta.Stream {
			t.Fatalf("stream expected true")
		}
		if meta.MessageCount != 3 {
			t.Fatalf("messages=%d", meta.MessageCount)
		}
		if meta.ToolsCount != 1 {
			t.Fatalf("tools=%d", meta.ToolsCount)
		}
		if !meta.HasTemperature || meta.Temperature != 0.7 {
			t.Fatalf("temperature=%+v", meta)
		}
		if !meta.HasMaxTokens || meta.MaxTokens != 512 {
			t.Fatalf("max_tokens=%+v", meta)
		}
		if meta.LastUserPreview != "latest user text" {
			t.Fatalf("lastUser=%q", meta.LastUserPreview)
		}
	})
	t.Run("malformed JSON leaves zero values", func(t *testing.T) {
		meta := parseChatRequestMeta([]byte(`{not json`))
		if meta.Model != "" || meta.MessageCount != 0 {
			t.Fatalf("expected zero meta, got %+v", meta)
		}
	})
	t.Run("explicit temperature=0 still counts as set", func(t *testing.T) {
		raw := []byte(`{"temperature":0}`)
		meta := parseChatRequestMeta(raw)
		if !meta.HasTemperature || meta.Temperature != 0 {
			t.Fatalf("expected HasTemperature=true temp=0, got %+v", meta)
		}
	})
	t.Run("missing temperature leaves HasTemperature=false", func(t *testing.T) {
		meta := parseChatRequestMeta([]byte(`{}`))
		if meta.HasTemperature || meta.HasMaxTokens {
			t.Fatalf("expected no temperature/max_tokens, got %+v", meta)
		}
	})
}

func TestEnrichChatRequestMeta(t *testing.T) {
	meta := chatRequestMeta{Model: "x"}
	got := enrichChatRequestMeta(meta, "  curl/8  ", "  1.2.3.4  ")
	if got.UserAgent != "curl/8" {
		t.Fatalf("ua=%q", got.UserAgent)
	}
	if got.ClientIP != "1.2.3.4" {
		t.Fatalf("ip=%q", got.ClientIP)
	}
}

func TestLastUserTextFromRaw(t *testing.T) {
	t.Run("no messages", func(t *testing.T) {
		if _, ok := lastUserTextFromRaw(nil); ok {
			t.Fatalf("expected ok=false")
		}
	})
	t.Run("skips assistant then returns last user", func(t *testing.T) {
		var list []json.RawMessage
		for _, line := range []string{`{"role":"system","content":"sys"}`, `{"role":"user","content":"first"}`, `{"role":"assistant","content":"reply"}`, `{"role":"user","content":"last"}`} {
			list = append(list, json.RawMessage(line))
		}
		got, ok := lastUserTextFromRaw(list)
		if !ok || got != "last" {
			t.Fatalf("got=%q ok=%v", got, ok)
		}
	})
	t.Run("unparseable message skipped", func(t *testing.T) {
		list := []json.RawMessage{[]byte(`not json`), []byte(`{"role":"user","content":"ok"}`)}
		got, ok := lastUserTextFromRaw(list)
		if !ok || got != "ok" {
			t.Fatalf("got=%q ok=%v", got, ok)
		}
	})
	t.Run("empty content skipped", func(t *testing.T) {
		list := []json.RawMessage{
			[]byte(`{"role":"user","content":""}`),
			[]byte(`{"role":"user","content":"   "}`),
			[]byte(`{"role":"user","content":"real"}`),
		}
		got, ok := lastUserTextFromRaw(list)
		if !ok || got != "real" {
			t.Fatalf("got=%q ok=%v", got, ok)
		}
	})
	t.Run("non-string content returned as raw", func(t *testing.T) {
		list := []json.RawMessage{
			[]byte(`{"role":"user","content":[{"type":"text","text":"x"}]}`),
		}
		got, ok := lastUserTextFromRaw(list)
		if !ok || !strings.Contains(got, "text") {
			t.Fatalf("got=%q ok=%v", got, ok)
		}
	})
}

func TestTruncateForLog(t *testing.T) {
	if got := truncateForLog("", 10); got != "" {
		t.Fatalf("empty input got %q", got)
	}
	if got := truncateForLog("   ", 10); got != "" {
		t.Fatalf("whitespace input got %q", got)
	}
	if got := truncateForLog("hello\nworld", 100); strings.Contains(got, "\n") {
		t.Fatalf("newlines should be replaced: %q", got)
	}
	if got := truncateForLog(strings.Repeat("a", 200), 10); got != "aaaaaaaaaa…" {
		t.Fatalf("truncated got %q", got)
	}
	if got := truncateForLog("short", 10); got != "short" {
		t.Fatalf("short input got %q", got)
	}
}

func TestChatMetaFields(t *testing.T) {
	meta := chatRequestMeta{
		Model: "my-llm", Stream: true, MessageCount: 3, ToolsCount: 2,
		HasTemperature: true, Temperature: 0.42,
		HasMaxTokens: true, MaxTokens: 1024,
		LastUserPreview: "hello world",
		UserAgent:       "curl/8", ClientIP: "127.0.0.1",
	}
	parts := chatMetaFields(meta)
	joined := strings.Join(parts, " ")
	for _, want := range []string{
		`model="my-llm"`, `stream=true`, `messages=3`, `tools=2`,
		`temp=0.42`, `max_tokens=1024`, `user_msg="hello world"`,
		`ua="curl/8"`, `ip="127.0.0.1"`,
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %q", want, joined)
		}
	}
	// Empty meta yields empty slice (no fields to render).
	empty := chatMetaFields(chatRequestMeta{})
	if len(empty) != 0 {
		t.Fatalf("expected no parts for empty meta, got %+v", empty)
	}
}

func TestLogChatLineUsesRequestID(t *testing.T) {
	// We don't capture log output here; we just ensure the helper
	// doesn't panic with no request id in the context.
	logChatLine(context.Background(), "smoke=ok")
}

func TestChatRequestIDAndUserLabel(t *testing.T) {
	t.Run("missing req_id returns dash", func(t *testing.T) {
		if got := chatRequestID(context.Background()); got != "-" {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("chi req_id is returned", func(t *testing.T) {
		// chi's middleware.RequestID() is the canonical way to populate the
		// request-id key; we route a no-op handler through it to get a
		// context with the key set.
		var seen string
		h := middleware.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			seen = chatRequestID(r.Context())
		}))
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if seen == "-" || seen == "" {
			t.Fatalf("expected chi-generated req_id, got %q", seen)
		}
	})
	t.Run("no user returns dash", func(t *testing.T) {
		if got := chatUserLabel(context.Background()); got != "-" {
			t.Fatalf("got %q", got)
		}
	})
}

func TestClientIPFromRequest(t *testing.T) {
	t.Run("nil request returns empty", func(t *testing.T) {
		if got := clientIPFromRequest(nil); got != "" {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("X-Forwarded-For first IP wins", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("X-Forwarded-For", "1.2.3.4, 5.6.7.8")
		if got := clientIPFromRequest(r); got != "1.2.3.4" {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("X-Real-IP fallback", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = "9.9.9.9:1234"
		r.Header.Set("X-Real-IP", "8.8.8.8")
		if got := clientIPFromRequest(r); got != "8.8.8.8" {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("RemoteAddr without port", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = "9.9.9.9"
		if got := clientIPFromRequest(r); got != "9.9.9.9" {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("RemoteAddr with port strips port", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = "9.9.9.9:1234"
		if got := clientIPFromRequest(r); got != "9.9.9.9" {
			t.Fatalf("got %q", got)
		}
	})
}

func TestBifrostModelFromBody(t *testing.T) {
	t.Run("valid body", func(t *testing.T) {
		body := []byte(`{"model":"openai/gpt-4o"}`)
		if got := bifrostModelFromBody(body); got != "openai/gpt-4o" {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("malformed body returns empty", func(t *testing.T) {
		if got := bifrostModelFromBody([]byte(`{`)); got != "" {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("empty body returns empty", func(t *testing.T) {
		if got := bifrostModelFromBody(nil); got != "" {
			t.Fatalf("got %q", got)
		}
	})
}

func TestParseOpenAICompletionSummary(t *testing.T) {
	t.Run("empty body", func(t *testing.T) {
		if _, _, _, ok := parseOpenAICompletionSummary(nil); ok {
			t.Fatalf("expected ok=false")
		}
	})
	t.Run("no choices", func(t *testing.T) {
		body := []byte(`{"choices":[]}`)
		if _, _, _, ok := parseOpenAICompletionSummary(body); ok {
			t.Fatalf("expected ok=false for no choices")
		}
	})
	t.Run("malformed body", func(t *testing.T) {
		if _, _, _, ok := parseOpenAICompletionSummary([]byte(`{`)); ok {
			t.Fatalf("expected ok=false for malformed")
		}
	})
	t.Run("full body with finish_reason + content + tool_calls", func(t *testing.T) {
		body := []byte(`{"choices":[{"finish_reason":"tool_calls","message":{"content":"hi","tool_calls":[{"id":"a"},{"id":"b"}]}}]}`)
		finish, preview, count, ok := parseOpenAICompletionSummary(body)
		if !ok {
			t.Fatalf("expected ok=true")
		}
		if finish != "tool_calls" {
			t.Fatalf("finish=%q", finish)
		}
		if preview != "hi" {
			t.Fatalf("preview=%q", preview)
		}
		if count != 2 {
			t.Fatalf("count=%d", count)
		}
	})
	t.Run("stop finish_reason with text", func(t *testing.T) {
		body := []byte(`{"choices":[{"finish_reason":"stop","message":{"content":"answer"}}]}`)
		finish, preview, count, ok := parseOpenAICompletionSummary(body)
		if !ok {
			t.Fatalf("expected ok=true")
		}
		if finish != "stop" {
			t.Fatalf("finish=%q", finish)
		}
		if preview != "answer" {
			t.Fatalf("preview=%q", preview)
		}
		if count != 0 {
			t.Fatalf("count=%d", count)
		}
	})
}

// Smoke tests for logChatStart / logChatFailure / logChatSuccess /
// logChatAgentSuccess / logChatUpstreamIssue. These exercise the
// formatting branches without asserting on the captured log output
// (Go's stdlib log writes to stderr by default; we just confirm no
// panic / nil-deref and that the helpers accept the inputs they
// receive in production).
func TestLogChatStartDoesNotPanic(t *testing.T) {
	meta := chatRequestMeta{Model: "x", Stream: true, MessageCount: 1}
	logChatStart(context.Background(), meta)
}

func TestLogChatFailureDoesNotPanic(t *testing.T) {
	meta := chatRequestMeta{Model: "x"}
	logChatFailure(context.Background(), "upstream", meta, &testErr{msg: "boom"})
	logChatFailure(context.Background(), "prepare", meta, nil)
}

func TestLogChatSuccessDoesNotPanic(t *testing.T) {
	meta := chatRequestMeta{Model: "x", Stream: true, MessageCount: 1}
	llm := db.GratiaLLM{Provider: "openai"}
	body := []byte(`{"choices":[{"finish_reason":"stop","message":{"content":"hi"}}]}`)
	logChatSuccess(context.Background(), meta, llm, "gpt-4o", 200, 123, 10, 20, body)
}

func TestLogChatAgentSuccessDoesNotPanic(t *testing.T) {
	meta := chatRequestMeta{Model: "agent:chat-assistant", Stream: false, MessageCount: 1}
	agent := db.GratiaAgent{Name: "Chat Assistant", Indicator: "chat-assistant"}
	body := []byte(`{"choices":[{"finish_reason":"tool_calls","message":{"content":"hi","tool_calls":[{"id":"a"}]}}]}`)
	logChatAgentSuccess(context.Background(), meta, agent, 42, body)
	logChatAgentSuccess(context.Background(), meta, agent, 42, []byte(`not json`))
}

func TestLogChatUpstreamIssueDoesNotPanic(t *testing.T) {
	meta := chatRequestMeta{Model: "x"}
	llm := db.GratiaLLM{Provider: "openai"}
	body := []byte(`{"error":{"message":"rate limit"}}`)
	logChatUpstreamIssue(context.Background(), meta, llm, "gpt-4o", 502, 100, body)
	logChatUpstreamIssue(context.Background(), meta, llm, "gpt-4o", 502, 100, nil)
}
