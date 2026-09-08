package handlers

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"

	"gratia/internal/chatprotocol"
	"gratia/internal/db"
)

func TestRewriteSSEChunkModel(t *testing.T) {
	t.Run("rewrites model field", func(t *testing.T) {
		in := []byte("data: {\"id\":\"x\",\"model\":\"gpt-4o\",\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n")
		out := rewriteSSEChunkModel(in, "code-assistant")
		if !strings.Contains(string(out), `"model":"code-assistant"`) {
			t.Fatalf("missing public model: %s", out)
		}
		if strings.Contains(string(out), "gpt-4o") {
			t.Fatalf("upstream model leaked: %s", out)
		}
	})
	t.Run("preserves done sentinel", func(t *testing.T) {
		in := []byte("data: [DONE]\n\n")
		out := rewriteSSEChunkModel(in, "code-assistant")
		if string(out) != string(in) {
			t.Fatalf("done altered: %q", out)
		}
	})
	t.Run("preserves non-data lines", func(t *testing.T) {
		in := []byte("event: ping\ndata: {\"model\":\"x\"}\n\n")
		out := rewriteSSEChunkModel(in, "code-assistant")
		if !strings.HasPrefix(string(out), "event: ping\n") {
			t.Fatalf("event lost: %q", out)
		}
	})
}

func TestUpstreamModelRewriter_Stream(t *testing.T) {
	input := "data: {\"id\":\"x\",\"model\":\"gpt-4o\",\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\n\n" +
		"data: {\"id\":\"x\",\"model\":\"gpt-4o\",\"choices\":[{\"delta\":{\"content\":\"b\"}}]}\n\n" +
		"data: [DONE]\n\n"
	r, err := newUpstreamModelRewriter(strings.NewReader(input), "code-assistant")
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	if strings.Contains(s, "gpt-4o") {
		t.Fatalf("upstream model leaked: %s", s)
	}
	if !strings.Contains(s, `"model":"code-assistant"`) {
		t.Fatalf("public model missing: %s", s)
	}
	if !strings.Contains(s, "[DONE]") {
		t.Fatalf("done missing: %s", s)
	}
}

func TestUpstreamModelRewriter_NoPublicModel(t *testing.T) {
	input := "data: {\"model\":\"gpt-4o\"}\n\n"
	r, _ := newUpstreamModelRewriter(strings.NewReader(input), "")
	got, _ := io.ReadAll(r)
	if !strings.Contains(string(got), "gpt-4o") {
		t.Fatalf("expected passthrough: %s", got)
	}
}

// TestPrepareToolDeclaringClientMessages_EmptyCompaction verifies that a
// transcript which compacts to nothing (e.g. an automated retry scaffold
// after attempt_completion) does NOT yield an empty message list that
// would trigger a 400 "empty message list" upstream. The passthrough
// build path then injects a closing user turn so the LLM can call
// attempt_completion and end the client's tool loop.
func TestPrepareToolDeclaringClientMessages_EmptyCompaction(t *testing.T) {
	// Transcript: client retried with only an automated scaffold and
	// the embedded ask was already empty.
	msgs := []*schema.Message{
		{Role: schema.User, Content: "[ERROR] You did not use a tool in your previous response!\n# Next Steps\nIf you have completed the user's task, use the attempt_completion tool."},
	}
	got := chatprotocol.PrepareToolDeclaringClientMessages(msgs)
	if got == nil {
		// Compact produced nil; the passthrough build path must
		// then supply toolClientClosingUserMessage.
		if toolClientClosingUserMessage == "" {
			t.Fatal("toolClientClosingUserMessage must be set")
		}
		return
	}
	// If compaction produced something, it must not be empty.
	if len(got) == 0 || strings.TrimSpace(got[0].Content) == "" {
		t.Fatalf("expected non-empty compaction, got %+v", got)
	}
}

func TestEnsureAgentCompletionTool_AddsWhenMissing(t *testing.T) {
	out := ensureAgentCompletionTool(nil)
	if len(out) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(out))
	}
	fn, _ := out[0]["function"].(map[string]interface{})
	if name, _ := fn["name"].(string); name != "attempt_completion" {
		t.Fatalf("expected attempt_completion, got %q", name)
	}
}

func TestEnsureAgentCompletionTool_KeepsWhenPresent(t *testing.T) {
	original := []map[string]interface{}{
		{"type": "function", "function": map[string]interface{}{"name": "attempt_completion"}},
	}
	out := ensureAgentCompletionTool(original)
	if len(out) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(out))
	}
}

func TestEnsureAgentCompletionTool_KeepsCaseInsensitive(t *testing.T) {
	original := []map[string]interface{}{
		{"type": "function", "function": map[string]interface{}{"name": "Attempt_Completion"}},
	}
	out := ensureAgentCompletionTool(original)
	if len(out) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(out))
	}
}

func TestEnsureAgentCompletionTool_AppendsAlongsideOthers(t *testing.T) {
	original := []map[string]interface{}{
		{"type": "function", "function": map[string]interface{}{"name": "read_file"}},
		{"type": "function", "function": map[string]interface{}{"name": "write_to_file"}},
	}
	out := ensureAgentCompletionTool(original)
	if len(out) != 3 {
		t.Fatalf("expected 3 tools, got %d", len(out))
	}
}

func buildChatRequestBody(t *testing.T, messages []map[string]interface{}, tools []map[string]interface{}) []byte {
	t.Helper()
	payload := map[string]interface{}{
		"model":    "code-assistant",
		"messages": messages,
		"stream":   false,
	}
	if len(tools) > 0 {
		payload["tools"] = tools
	}
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Ensure the unused imports stay referenced.
var (
	_ = context.Background
	_ = io.EOF
	_ = json.Marshal
	_ = db.GratiaAgent{}
	_ = uuid.Nil
)
