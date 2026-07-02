package handlers

import (
	"encoding/json"
	"strings"
	"testing"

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

// parseOpenAITools covers the request-tools extraction used for routing.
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

type testErr struct{ msg string }

func (e *testErr) Error() string { return e.msg }

func TestNormalizeChatModelID(t *testing.T) {
	if got := normalizeChatModelID("agent:code-assistant"); got != "code-assistant" {
		t.Fatalf("got %q", got)
	}
	if got := normalizeChatModelID("  minimax-m3  "); got != "minimax-m3" {
		t.Fatalf("got %q", got)
	}
}

func TestPublicChatModelID(t *testing.T) {
	if got := publicChatModelID("code-assistant"); got != "code-assistant" {
		t.Fatalf("got %q", got)
	}
}
