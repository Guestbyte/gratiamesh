package handlers

import (
	"encoding/json"
	"strings"
	"testing"

	"gratia/internal/agentrun"
	"gratia/internal/db"

	"github.com/cloudwego/eino/schema"
)

// openAIContentToMultiParts covers the OpenAI vision-shape parser that turns
// multimodal `content` arrays into eino UserInputMultiContent so the
// BifrostChatModel can forward images to the LLM.
func TestOpenAIContentToMultiParts(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		wantNil  bool
		wantKind int // number of parts returned
		wantImg  bool
		wantMime string
		wantURL  string
	}{
		{
			name:    "nil content",
			raw:     "",
			wantNil: true,
		},
		{
			name:    "string content (text only)",
			raw:     `"hello"`,
			wantNil: true,
		},
		{
			name:    "plain text message object (not array)",
			raw:     `{"role":"user"}`,
			wantNil: true,
		},
		{
			name:     "text + image_url base64 png",
			raw:      `[{"type":"text","text":"describe"},{"type":"image_url","image_url":{"url":"data:image/png;base64,iVBORw0KGgo="}}]`,
			wantKind: 2,
			wantImg:  true,
			wantMime: "image/png",
		},
		{
			name:     "image_url http",
			raw:      `[{"type":"image_url","image_url":{"url":"https://example.com/x.png"}}]`,
			wantKind: 1,
			wantImg:  true,
			wantURL:  "https://example.com/x.png",
		},
		{
			name:     "image_url jpeg base64",
			raw:      `[{"type":"image_url","image_url":{"url":"data:image/jpeg;base64,/9j/4AAQ"}}]`,
			wantKind: 1,
			wantImg:  true,
			wantMime: "image/jpeg",
		},
		{
			name:     "image_url with empty URL is skipped",
			raw:      `[{"type":"image_url","image_url":{"url":""}},{"type":"text","text":"hi"}]`,
			wantKind: 1,
			wantImg:  false,
		},
		{
			name:     "image_url with nil inner object is skipped",
			raw:      `[{"type":"image_url"},{"type":"text","text":"hi"}]`,
			wantKind: 1,
			wantImg:  false,
		},
		{
			name:     "text with empty string is skipped",
			raw:      `[{"type":"text","text":"   "},{"type":"text","text":"keep"}]`,
			wantKind: 1,
			wantImg:  false,
		},
		{
			name:    "array with no recognised types returns nil",
			raw:     `[{"type":"foo","x":1},{"type":"bar","y":2}]`,
			wantNil: true,
		},
		{
			name:    "malformed JSON returns nil",
			raw:     `[{"type":"text"`,
			wantNil: true,
		},
		{
			name:     "base64 with non-standard casing",
			raw:      `[{"type":"image_url","image_url":{"url":"data:image/webp;BASE64,UklGR"}}]`,
			wantKind: 1,
			wantImg:  true,
			wantMime: "image/webp",
		},
		{
			name:     "data URL without ;base64 segment keeps URL",
			raw:      `[{"type":"image_url","image_url":{"url":"data:image/png,rawbytes"}}]`,
			wantKind: 1,
			wantImg:  true,
			wantURL:  "data:image/png,rawbytes",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parts := openAIContentToMultiParts(json.RawMessage(tc.raw))
			if tc.wantNil {
				if len(parts) != 0 {
					t.Fatalf("expected nil/empty, got %d parts", len(parts))
				}
				return
			}
			if len(parts) != tc.wantKind {
				t.Fatalf("expected %d parts, got %d", tc.wantKind, len(parts))
			}
			if !tc.wantImg {
				return
			}
			// Find image part
			var found bool
			for _, p := range parts {
				if p.Type != schema.ChatMessagePartTypeImageURL {
					continue
				}
				found = true
				if p.Image == nil {
					t.Fatalf("image part has nil Image")
				}
				if tc.wantMime != "" {
					if p.Image.MIMEType != tc.wantMime {
						t.Fatalf("mime=%q want %q", p.Image.MIMEType, tc.wantMime)
					}
				}
				if tc.wantURL != "" {
					if p.Image.URL == nil || *p.Image.URL != tc.wantURL {
						t.Fatalf("url=%v want %q", p.Image.URL, tc.wantURL)
					}
				}
			}
			if !found {
				t.Fatalf("expected image_url part")
			}
		})
	}
}

// openAIContentToString covers the text-only fallback for non-multimodal
// requests so the same parser path works for OpenAI clients that send
// content as a plain string.
func TestOpenAIContentToString(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"empty", "", ""},
		{"null", "null", ""},
		{"plain string", `"hello world"`, "hello world"},
		{"non-string object", `{"role":"user"}`, `{"role":"user"}`},
		{"whitespace stripped", "  trimmed  ", "trimmed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := openAIContentToString(json.RawMessage(tc.raw))
			if got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

// parseOpenAIChatMessages covers the entry point that converts an
// OpenAI-compatible request body into eino schema.Message entries and
// also picks up multimodal content.
func TestParseOpenAIChatMessages(t *testing.T) {
	t.Run("invalid JSON returns error", func(t *testing.T) {
		_, _, err := parseOpenAIChatMessages([]byte(`{not json`))
		if err == nil {
			t.Fatalf("expected error")
		}
	})
	t.Run("plain text messages preserve text content", func(t *testing.T) {
		body := []byte(`{"model":"x","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
		msgs, stream, err := parseOpenAIChatMessages(body)
		if err != nil {
			t.Fatalf("err=%v", err)
		}
		if !stream {
			t.Fatalf("expected stream=true")
		}
		if len(msgs) != 1 || msgs[0].Content != "hi" {
			t.Fatalf("got %+v", msgs)
		}
		if len(msgs[0].UserInputMultiContent) != 0 {
			t.Fatalf("expected no multimodal parts, got %d", len(msgs[0].UserInputMultiContent))
		}
	})
	t.Run("multimodal messages propagate UserInputMultiContent", func(t *testing.T) {
		body := []byte(`{"messages":[{"role":"user","content":[{"type":"text","text":"hi"},{"type":"image_url","image_url":{"url":"data:image/png;base64,AAA"}}]}]}`)
		msgs, _, err := parseOpenAIChatMessages(body)
		if err != nil {
			t.Fatalf("err=%v", err)
		}
		if len(msgs) != 1 {
			t.Fatalf("expected 1 msg, got %d", len(msgs))
		}
		if len(msgs[0].UserInputMultiContent) != 2 {
			t.Fatalf("expected 2 multimodal parts, got %d", len(msgs[0].UserInputMultiContent))
		}
	})
	t.Run("empty role is skipped", func(t *testing.T) {
		body := []byte(`{"messages":[{"role":"  ","content":"x"},{"role":"user","content":"y"}]}`)
		msgs, _, err := parseOpenAIChatMessages(body)
		if err != nil {
			t.Fatalf("err=%v", err)
		}
		if len(msgs) != 1 || msgs[0].Content != "y" {
			t.Fatalf("got %+v", msgs)
		}
	})
}

// extractAgentCompletionToolCalls extracts tool_calls from a non-stream
// agent body so the streaming SSE path can forward them to the client.
func TestExtractAgentCompletionToolCalls(t *testing.T) {
	t.Run("empty body returns nil", func(t *testing.T) {
		if got := extractAgentCompletionToolCalls(nil); got != nil {
			t.Fatalf("expected nil")
		}
	})
	t.Run("body with no choices returns nil", func(t *testing.T) {
		body := []byte(`{"choices":[]}`)
		if got := extractAgentCompletionToolCalls(body); got != nil {
			t.Fatalf("expected nil, got %+v", got)
		}
	})
	t.Run("body with valid tool_calls returns them", func(t *testing.T) {
		body := []byte(`{"choices":[{"message":{"tool_calls":[{"id":"c1","type":"function","function":{"name":"lookup","arguments":"{}"}}]}}]}`)
		got := extractAgentCompletionToolCalls(body)
		if len(got) != 1 {
			t.Fatalf("expected 1 tool call, got %d", len(got))
		}
		if got[0].Function.Name != "lookup" {
			t.Fatalf("got %+v", got[0])
		}
	})
	t.Run("tool_calls with empty function name are skipped", func(t *testing.T) {
		body := []byte(`{"choices":[{"message":{"tool_calls":[{"id":"c1","function":{"name":"   ","arguments":""}},{"id":"c2","function":{"name":"kept","arguments":"{}"}}]}}]}`)
		got := extractAgentCompletionToolCalls(body)
		if len(got) != 1 || got[0].Function.Name != "kept" {
			t.Fatalf("expected only kept, got %+v", got)
		}
	})
	t.Run("malformed JSON returns nil", func(t *testing.T) {
		if got := extractAgentCompletionToolCalls([]byte(`{`)); got != nil {
			t.Fatalf("expected nil for malformed JSON")
		}
	})
}

// parseAgentCompletionUsage extracts prompt/completion tokens from the
// non-stream agent body so the SSE path can echo them in a final usage
// chunk.
func TestParseAgentCompletionUsage(t *testing.T) {
	t.Run("empty body returns nil", func(t *testing.T) {
		if got := parseAgentCompletionUsage(nil); got != nil {
			t.Fatalf("expected nil")
		}
	})
	t.Run("missing usage returns nil", func(t *testing.T) {
		body := []byte(`{"choices":[{"message":{"content":"hi"}}]}`)
		if got := parseAgentCompletionUsage(body); got != nil {
			t.Fatalf("expected nil")
		}
	})
	t.Run("zero usage returns nil", func(t *testing.T) {
		body := []byte(`{"usage":{"prompt_tokens":0,"completion_tokens":0}}`)
		if got := parseAgentCompletionUsage(body); got != nil {
			t.Fatalf("expected nil for zero usage")
		}
	})
	t.Run("non-zero usage is returned", func(t *testing.T) {
		body := []byte(`{"usage":{"prompt_tokens":123,"completion_tokens":45}}`)
		got := parseAgentCompletionUsage(body)
		if got == nil {
			t.Fatalf("expected non-nil")
		}
		if got.PromptTokens != 123 || got.CompletionTokens != 45 {
			t.Fatalf("got %+v", got)
		}
	})
	t.Run("malformed JSON returns nil", func(t *testing.T) {
		if got := parseAgentCompletionUsage([]byte(`{`)); got != nil {
			t.Fatalf("expected nil")
		}
	})
}

// buildAttemptCompletionToolCall wraps the agent's text response in a
// synthetic attempt_completion function call so tool-driven OpenAI
// clients treat the agent as having finished the task.
func TestBuildAttemptCompletionToolCall(t *testing.T) {
	t.Run("empty content returns nil", func(t *testing.T) {
		if got := buildAttemptCompletionToolCall(""); got != nil {
			t.Fatalf("expected nil")
		}
		if got := buildAttemptCompletionToolCall("   "); got != nil {
			t.Fatalf("expected nil for whitespace")
		}
	})
	t.Run("non-empty content produces one attempt_completion call", func(t *testing.T) {
		got := buildAttemptCompletionToolCall("hello world")
		if len(got) != 1 {
			t.Fatalf("expected 1 tool call, got %d", len(got))
		}
		if got[0].Function.Name != "attempt_completion" {
			t.Fatalf("name=%q", got[0].Function.Name)
		}
		if !strings.HasPrefix(got[0].ID, "attempt_completion_") {
			t.Fatalf("id=%q", got[0].ID)
		}
		var args map[string]string
		if err := json.Unmarshal([]byte(got[0].Function.Arguments), &args); err != nil {
			t.Fatalf("args not json: %v", err)
		}
		if args["result"] != "hello world" {
			t.Fatalf("result=%q want hello world", args["result"])
		}
	})
	t.Run("content is trimmed", func(t *testing.T) {
		got := buildAttemptCompletionToolCall("  trimmed  ")
		var args map[string]string
		_ = json.Unmarshal([]byte(got[0].Function.Arguments), &args)
		if args["result"] != "trimmed" {
			t.Fatalf("result=%q want trimmed", args["result"])
		}
	})
}

// buildAgentEmptyFallback produces a user-facing fallback when the LLM
// returns an empty response; the message varies by upstream cause so
// callers can understand whether it was context length, rate limit or
// timeout.
func TestBuildAgentEmptyFallback(t *testing.T) {
	cases := []struct {
		name        string
		agentName   string
		indicator   string
		errMsg      string
		mustContain string
	}{
		{
			name:        "uses agent name when present",
			agentName:   "Chat Assistant",
			indicator:   "chat-assistant",
			errMsg:      "",
			mustContain: "[Chat Assistant could not answer]",
		},
		{
			name:        "falls back to indicator when name empty",
			agentName:   "",
			indicator:   "support-rag",
			errMsg:      "",
			mustContain: "[support-rag could not answer]",
		},
		{
			name:        "no choices error",
			agentName:   "X",
			indicator:   "x",
			errMsg:      "model generate: no choices in completion response",
			mustContain: "no completion (likely context too long or content filter)",
		},
		{
			name:        "context length error",
			agentName:   "X",
			indicator:   "x",
			errMsg:      "context length exceeded",
			mustContain: "prompt exceeded the model's context length",
		},
		{
			name:        "rate limit error",
			agentName:   "X",
			indicator:   "x",
			errMsg:      "provider rate_limit exceeded",
			mustContain: "rate-limited",
		},
		{
			name:        "timeout error",
			agentName:   "X",
			indicator:   "x",
			errMsg:      "context deadline exceeded",
			mustContain: "timed out",
		},
		{
			name:        "unknown error uses generic cause",
			agentName:   "X",
			indicator:   "x",
			errMsg:      "some random failure",
			mustContain: "returned an empty response",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			if tc.errMsg != "" {
				err = &testErr{msg: tc.errMsg}
			}
			agent := db.GratiaAgent{Name: tc.agentName, Indicator: tc.indicator}
			msg := buildAgentEmptyFallback(agent, err)
			if !strings.Contains(msg, tc.mustContain) {
				t.Fatalf("missing %q in %q", tc.mustContain, msg)
			}
		})
	}
}

// extractToolCallsFromMessage covers the small filter that strips tool
// calls with empty function names from a message.
func TestExtractToolCallsFromMessage(t *testing.T) {
	if got := extractToolCallsFromMessage(nil); got != nil {
		t.Fatalf("expected nil for nil msg")
	}
	msg := &schema.Message{
		ToolCalls: []schema.ToolCall{
			{Function: schema.FunctionCall{Name: ""}},
			{Function: schema.FunctionCall{Name: "   "}},
			{Function: schema.FunctionCall{Name: "kept"}},
		},
	}
	got := extractToolCallsFromMessage(msg)
	if len(got) != 1 || got[0].Function.Name != "kept" {
		t.Fatalf("expected only kept, got %+v", got)
	}
}

// extractLastUserText covers the helper used to feed RAG and the
// fallback tool call.
func TestExtractLastUserText(t *testing.T) {
	if got := extractLastUserText(nil); got != "" {
		t.Fatalf("expected empty")
	}
	msgs := []*schema.Message{
		{Role: schema.System, Content: "sys"},
		{Role: schema.User, Content: "first"},
		{Role: schema.Assistant, Content: "ok"},
		{Role: schema.User, Content: "second"},
	}
	if got := extractLastUserText(msgs); got != "second" {
		t.Fatalf("got %q want second", got)
	}
	if got := extractLastUserText([]*schema.Message{{Role: schema.Assistant, Content: "x"}}); got != "" {
		t.Fatalf("expected empty for no user")
	}
	if got := extractLastUserText([]*schema.Message{{Role: schema.User, Content: "  "}}); got != "" {
		t.Fatalf("expected empty for whitespace user")
	}
	if got := extractLastUserText([]*schema.Message{nil, {Role: schema.User, Content: "ok"}}); got != "ok" {
		t.Fatalf("expected skip nil")
	}
}

// buildFallbackToolCall covers the original "Model Response Incomplete"
// fix: when the agent emits no text and the caller declared tools we
// pick the first declared tool and synthesise a call with the last user
// text as the `query` argument.
func TestBuildFallbackToolCall(t *testing.T) {
	t.Run("no tools returns nil", func(t *testing.T) {
		if got := buildFallbackToolCall(nil, "hi"); got != nil {
			t.Fatalf("expected nil")
		}
	})
	t.Run("tool without function returns nil", func(t *testing.T) {
		if got := buildFallbackToolCall([]map[string]interface{}{{"name": "x"}}, "hi"); got != nil {
			t.Fatalf("expected nil")
		}
	})
	t.Run("function without name returns nil", func(t *testing.T) {
		tools := []map[string]interface{}{{"function": map[string]interface{}{"name": "   "}}}
		if got := buildFallbackToolCall(tools, "hi"); got != nil {
			t.Fatalf("expected nil")
		}
	})
	t.Run("valid tool + empty query", func(t *testing.T) {
		tools := []map[string]interface{}{
			{"function": map[string]interface{}{"name": "search_kb"}},
		}
		got := buildFallbackToolCall(tools, "")
		if len(got) != 1 {
			t.Fatalf("expected 1, got %d", len(got))
		}
		if got[0].Function.Name != "search_kb" {
			t.Fatalf("name=%q", got[0].Function.Name)
		}
		var args map[string]interface{}
		_ = json.Unmarshal([]byte(got[0].Function.Arguments), &args)
		if _, ok := args["query"]; ok {
			t.Fatalf("expected no query key when empty, got %+v", args)
		}
	})
	t.Run("valid tool + non-empty query", func(t *testing.T) {
		tools := []map[string]interface{}{
			{"function": map[string]interface{}{"name": "search_kb"}},
		}
		got := buildFallbackToolCall(tools, "what is RAG?")
		if len(got) != 1 {
			t.Fatalf("expected 1")
		}
		var args map[string]interface{}
		_ = json.Unmarshal([]byte(got[0].Function.Arguments), &args)
		if args["query"] != "what is RAG?" {
			t.Fatalf("got %+v", args)
		}
		if !strings.HasPrefix(got[0].ID, "fallback_") {
			t.Fatalf("id=%q", got[0].ID)
		}
	})
	t.Run("prefers read_file over attempt_completion", func(t *testing.T) {
		tools := []map[string]interface{}{
			{"function": map[string]interface{}{"name": "attempt_completion"}},
			{"function": map[string]interface{}{"name": "read_file"}},
		}
		got := buildFallbackToolCall(tools, "leer el todo.md y resumir")
		if len(got) != 1 {
			t.Fatalf("expected 1, got %d", len(got))
		}
		if got[0].Function.Name != "read_file" {
			t.Fatalf("name=%q want read_file", got[0].Function.Name)
		}
		var args map[string]interface{}
		_ = json.Unmarshal([]byte(got[0].Function.Arguments), &args)
		if args["fileKey"] != "todo.md" {
			t.Fatalf("fileKey=%v", args["fileKey"])
		}
	})
}

func TestExtractFilePathFromUserText(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"leer el todo.md y resumir", "todo.md"},
		{`read "Makefile" please`, "Makefile"},
		{"listar comandos del fichero makefile", "makefile"},
		{"hola mundo", ""},
	}
	for _, tc := range cases {
		if got := extractFilePathFromUserText(tc.in); got != tc.want {
			t.Fatalf("extractFilePathFromUserText(%q)=%q want %q", tc.in, got, tc.want)
		}
	}
}

// TestResolveAgentCompletionToolCalls_noSyntheticAttemptCompletion documents
// the post-fix semantics: we never wrap free-text agent output in a synthetic
// `attempt_completion` tool call, regardless of whether the caller declared
// that tool. The previous behaviour produced a synthetic wrapper for any
// caller that declared `attempt_completion` (e.g. RooCode) which turned
// assistant prose like "please paste the file contents" into a tool call,
// making the response unreadable in clients that surface `tool_call.result`
// as the only visible output. The agent emits `attempt_completion` itself
// when it intends to; otherwise the text is the answer.
func TestResolveAgentCompletionToolCalls_noSyntheticAttemptCompletion(t *testing.T) {
	t.Run("declared attempt_completion -> text only, no wrapper", func(t *testing.T) {
		result := agentrun.Result{Message: &schema.Message{Role: schema.Assistant, Content: "done"}}
		tools := []map[string]interface{}{{"function": map[string]interface{}{"name": "attempt_completion"}}}
		tcs, reason := resolveAgentCompletionToolCalls("done", result, tools, "hi")
		if reason != "stop" {
			t.Fatalf("expected finish_reason=stop, got %q", reason)
		}
		if len(tcs) != 0 {
			t.Fatalf("expected no synthetic tool_calls, got %+v", tcs)
		}
	})
	t.Run("not declared -> text only, no wrapper", func(t *testing.T) {
		result := agentrun.Result{Message: &schema.Message{Role: schema.Assistant, Content: "done"}}
		tools := []map[string]interface{}{{"function": map[string]interface{}{"name": "read_file"}}}
		tcs, reason := resolveAgentCompletionToolCalls("done", result, tools, "hi")
		if reason != "stop" || len(tcs) != 0 {
			t.Fatalf("expected reason=stop and no tool_calls, got reason=%q tcs=%+v", reason, tcs)
		}
	})
}

func TestSplitStreamReplay(t *testing.T) {
	parts := splitStreamReplay("hello world")
	if len(parts) < 1 {
		t.Fatal("expected parts")
	}
	joined := strings.Join(parts, "")
	if joined != "hello world" {
		t.Fatalf("got %q", joined)
	}
}

// extractAgentCompletionContent covers the streaming fallback that reads
// content[0] from a non-stream body when the SSE handler needs the
// pre-baked text.
func TestExtractAgentCompletionContent(t *testing.T) {
	if got := extractAgentCompletionContent(nil); got != "" {
		t.Fatalf("expected empty")
	}
	body := []byte(`{"choices":[{"message":{"content":"hello"}}]}`)
	if got := extractAgentCompletionContent(body); got != "hello" {
		t.Fatalf("got %q", got)
	}
	bodyNoChoices := []byte(`{"choices":[]}`)
	if got := extractAgentCompletionContent(bodyNoChoices); strings.TrimSpace(got) != `{"choices":[]}` {
		t.Fatalf("expected fallback to trimmed body, got %q", got)
	}
}

// parseOpenAITools covers the request-tools extraction that feeds
// buildAttemptCompletionToolCall / buildFallbackToolCall decisions.
func TestParseOpenAITools(t *testing.T) {
	t.Run("no tools field", func(t *testing.T) {
		got := parseOpenAITools([]byte(`{}`))
		if len(got) != 0 {
			t.Fatalf("expected empty")
		}
	})
	t.Run("malformed JSON returns empty slice", func(t *testing.T) {
		got := parseOpenAITools([]byte(`{`))
		if len(got) != 0 {
			t.Fatalf("expected empty for malformed JSON")
		}
	})
	t.Run("valid tools", func(t *testing.T) {
		body := []byte(`{"tools":[{"type":"function","function":{"name":"a"}},{"type":"function","function":{"name":"b"}}]}`)
		got := parseOpenAITools(body)
		if len(got) != 2 {
			t.Fatalf("expected 2, got %d", len(got))
		}
	})
	t.Run("nil tool entries are skipped", func(t *testing.T) {
		body := []byte(`{"tools":[null,{"type":"function","function":{"name":"a"}}]}`)
		got := parseOpenAITools(body)
		if len(got) != 1 {
			t.Fatalf("expected 1, got %d", len(got))
		}
	})
}

// schemaUserToolsHint covers the system message appended to the agent
// prompt so it knows which tool names the caller declared.
func TestSchemaUserToolsHint(t *testing.T) {
	t.Run("no tools returns nil", func(t *testing.T) {
		if got := schemaUserToolsHint(nil); got != nil {
			t.Fatalf("expected nil")
		}
	})
	t.Run("tools without function name skipped", func(t *testing.T) {
		tools := []map[string]interface{}{{"name": "x"}, {"function": map[string]interface{}{"name": "  "}}}
		if got := schemaUserToolsHint(tools); got != nil {
			t.Fatalf("expected nil when nothing valid")
		}
	})
	t.Run("valid tools produce system message", func(t *testing.T) {
		tools := []map[string]interface{}{
			{"function": map[string]interface{}{"name": "search_kb"}},
			{"function": map[string]interface{}{"name": "lookup_user"}},
		}
		msg := schemaUserToolsHint(tools)
		if msg == nil || msg.Role != schema.System {
			t.Fatalf("expected system message, got %+v", msg)
		}
		if !strings.Contains(msg.Content, "search_kb") || !strings.Contains(msg.Content, "lookup_user") {
			t.Fatalf("missing names in %q", msg.Content)
		}
	})
}

// requestToolsInclude reports whether the caller actually declared a tool
// with the given function name. resolveAgentCompletionToolCalls uses this to
// decide whether to wrap the agent's free-text answer in a synthetic
// attempt_completion call. Wrapping when the client did not declare
// attempt_completion (e.g. ChatBoxAI with read_file / search_file_content
// only) causes the client to reject the call as "unavailable tool" and
// degrade into malformed retries (e.g. read_file {}).
func TestRequestToolsInclude(t *testing.T) {
	t.Run("empty list", func(t *testing.T) {
		if got := requestToolsInclude(nil, "attempt_completion"); got {
			t.Fatalf("expected false for nil")
		}
	})
	t.Run("name not present", func(t *testing.T) {
		tools := []map[string]interface{}{
			{"function": map[string]interface{}{"name": "read_file"}},
			{"function": map[string]interface{}{"name": "search_file_content"}},
		}
		if got := requestToolsInclude(tools, "attempt_completion"); got {
			t.Fatalf("expected false for ChatBoxAI-like toolset")
		}
	})
	t.Run("name present", func(t *testing.T) {
		tools := []map[string]interface{}{
			{"function": map[string]interface{}{"name": "read_file"}},
			{"function": map[string]interface{}{"name": "attempt_completion"}},
		}
		if got := requestToolsInclude(tools, "attempt_completion"); !got {
			t.Fatalf("expected true for RooCode-like toolset")
		}
	})
	t.Run("malformed entries are skipped", func(t *testing.T) {
		tools := []map[string]interface{}{
			{"no_function": "x"},
			{"function": map[string]interface{}{"name": "read_file"}},
		}
		if got := requestToolsInclude(tools, "attempt_completion"); got {
			t.Fatalf("expected false when function map missing")
		}
	})
}

// resolveAgentCompletionToolCalls must NOT wrap the answer in
// attempt_completion when the client declared tools but did not declare
// attempt_completion. This is the ChatBoxAI regression: emitting the
// synthetic tool call when ChatBoxAI did not declare it caused
// "Model tried to call unavailable tool 'attempt_completion'".
func TestResolveAgentCompletionToolCalls_ChatBoxAI(t *testing.T) {
	result := agentrun.Result{Message: &schema.Message{Content: "hello"}}
	tools := []map[string]interface{}{
		{"function": map[string]interface{}{"name": "read_file"}},
		{"function": map[string]interface{}{"name": "search_file_content"}},
	}
	calls, finish := resolveAgentCompletionToolCalls("hello", result, tools, "user prompt")
	if len(calls) != 0 {
		t.Fatalf("expected no tool_calls (attempt_completion not declared), got %d", len(calls))
	}
	if finish != "stop" {
		t.Fatalf("expected finish_reason=stop, got %q", finish)
	}
}

// When the client declares attempt_completion (RooCode case) but the agent
// emits plain text, we still pass the text through unmodified. RooCode
// receives finish_reason=stop and the assistant text, which it surfaces as
// a normal assistant message. We do NOT wrap the text in a synthetic
// attempt_completion tool call (see TestResolveAgentCompletionToolCalls_noSyntheticAttemptCompletion).
func TestResolveAgentCompletionToolCalls_RooCode(t *testing.T) {
	result := agentrun.Result{Message: &schema.Message{Content: "hello"}}
	tools := []map[string]interface{}{
		{"function": map[string]interface{}{"name": "attempt_completion"}},
	}
	calls, finish := resolveAgentCompletionToolCalls("hello", result, tools, "user prompt")
	if len(calls) != 0 {
		t.Fatalf("expected no synthetic wrapper, got %d: %+v", len(calls), calls)
	}
	if finish != "stop" {
		t.Fatalf("expected finish_reason=stop, got %q", finish)
	}
}

// --- helpers below ---

// testErr is a minimal error type that returns a fixed message so we can
// test the cause-classification branches in buildAgentEmptyFallback.
type testErr struct{ msg string }

func (e *testErr) Error() string { return e.msg }

// fakeAgent removed in favour of using db.GratiaAgent directly with just
// the two fields buildAgentEmptyFallback reads.
