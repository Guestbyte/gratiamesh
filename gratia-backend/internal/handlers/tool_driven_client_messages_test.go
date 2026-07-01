package handlers

import (
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestCleanToolClientUserContent_extractsTask(t *testing.T) {
	in := "[ERROR] You did not use a tool in your previous response! Please retry with a tool use.\n\n# Reminder\n\nTool use is mandatory.\n\ncuentame una historia de 4 paragrafos sobre un perro desarrollador"
	got := cleanToolClientUserContent(in)
	want := "cuentame una historia de 4 paragrafos sobre un perro desarrollador"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestCompactMessagesForToolDrivenClient_skipsRetryBlob(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.User, Content: "cuentame una historia de 4 paragrafos sobre un perro desarrollador"},
		{Role: schema.Assistant, Content: "Once upon a time..."},
		{Role: schema.User, Content: "[ERROR] You did not use a tool in your previous response! Please retry with a tool use.\n\n# Reminder\n\ncuentame una historia de 4 paragrafos sobre un perro desarrollador"},
	}
	got := compactMessagesForToolDrivenClient(sanitizeOpenAIAgentMessages(msgs))
	if len(got) != 1 {
		t.Fatalf("expected 1 message, got %d", len(got))
	}
	if got[0].Content != "cuentame una historia de 4 paragrafos sobre un perro desarrollador" {
		t.Fatalf("got %q", got[0].Content)
	}
}

// TestSanitizeOpenAIAgentMessages_preservesRealToolPayload documents the
// post-fix semantics: tool-role messages with substantive payload (file
// contents the client fetched on the user's behalf) are PRESERVED, not
// dropped, so compactMessagesForToolDrivenClient can re-emit them as
// user-visible context. The previous behaviour dropped them, which caused
// file attachments routed through tool-declaring clients (RooCode, etc.)
// to be silently lost when the agent was invoked.
func TestSanitizeOpenAIAgentMessages_preservesRealToolPayload(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.User, Content: "hi"},
		{Role: schema.RoleType("tool"), Content: `{"ok":true}`},
	}
	got := sanitizeOpenAIAgentMessages(msgs)
	if len(got) != 2 {
		t.Fatalf("expected 2 messages (user + preserved tool), got %d: %+v", len(got), got)
	}
	if got[0].Content != "hi" {
		t.Fatalf("user: %q", got[0].Content)
	}
	if string(got[1].Role) != "tool" {
		t.Fatalf("expected preserved tool role, got %s", got[1].Role)
	}
	if got[1].Content != `{"ok":true}` {
		t.Fatalf("tool payload not preserved: %q", got[1].Content)
	}
}

// TestSanitizeOpenAIAgentMessages_promotesToolRoleUserMessage keeps the
// retry-scaffold promotion behaviour (tool message with <user_message>
// block -> user role) and verifies that real tool payloads (no
// <user_message> envelope) survive alongside the promotion.
func TestSanitizeOpenAIAgentMessages_promotesToolRoleUserMessage(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.User, Content: "<user_message>\ncuentame una historia alternativa de Abore y sus hijos de 2 paragrafos\n</user_message>"},
		{Role: schema.Assistant, Content: ""},
		{Role: schema.RoleType("tool"), Content: `{"result":"story"}`},
		{Role: schema.RoleType("tool"), Content: "<user_message>\nok... ahora dime un chiste de esa historia\n</user_message>\n<environment_details>\n# VSCode Visible Files\n</environment_details>"},
		{Role: schema.User, Content: "<environment_details>\n# VSCode Visible Files\n</environment_details>"},
	}
	got := sanitizeOpenAIAgentMessages(msgs)
	// user, assistant, tool (preserved), user (promoted from tool user_message)
	if len(got) != 4 {
		t.Fatalf("expected 4 messages, got %d: %+v", len(got), got)
	}
	if got[0].Content != "cuentame una historia alternativa de Abore y sus hijos de 2 paragrafos" {
		t.Fatalf("first user: %q", got[0].Content)
	}
	if got[1].Role != schema.Assistant {
		t.Fatalf("expected assistant boundary, got %s", got[1].Role)
	}
	if string(got[2].Role) != "tool" {
		t.Fatalf("expected preserved tool at idx 2, got %s", got[2].Role)
	}
	if got[2].Content != `{"result":"story"}` {
		t.Fatalf("preserved tool payload: %q", got[2].Content)
	}
	if got[3].Content != "ok... ahora dime un chiste de esa historia" {
		t.Fatalf("promoted tool user: %q", got[3].Content)
	}
}

func TestCompactMessagesForToolDrivenClient_toolRoleFollowUp(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.User, Content: "<user_message>\ncuentame una historia alternativa de Abore y sus hijos de 2 paragrafos\n</user_message>"},
		{Role: schema.Assistant, Content: ""},
		{Role: schema.RoleType("tool"), Content: `{"result":"story"}`},
		{Role: schema.RoleType("tool"), Content: "<user_message>\nok... ahora dime un chiste de esa historia\n</user_message>\n<environment_details>\n# VSCode Visible Files\n</environment_details>"},
		{Role: schema.User, Content: "<environment_details>\n# VSCode Visible Files\n</environment_details>"},
	}
	got := compactMessagesForToolDrivenClient(sanitizeOpenAIAgentMessages(msgs))
	if len(got) != 1 {
		t.Fatalf("expected 1 message, got %d", len(got))
	}
	if got[0].Content != "ok... ahora dime un chiste de esa historia" {
		t.Fatalf("got %q", got[0].Content)
	}
}

func TestExtractWrappedUserIntent_userMessageTag(t *testing.T) {
	in := "<user_message>\ncuentame una historia alternativa de Miuká y su padre de 4 paragrafos\n</user_message>"
	got := extractWrappedUserIntent(in)
	want := "cuentame una historia alternativa de Miuká y su padre de 4 paragrafos"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestCompactMessagesForToolDrivenClient_skipsEnvironmentDetails(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.User, Content: "<user_message>\ncuentame una historia de 4 paragrafos sobre un perro desarrollador\n</user_message>"},
		{Role: schema.Assistant, Content: "Once upon a time..."},
		{Role: schema.User, Content: "<user_message>\ncuentame una historia alternativa de Miuká y su padre de 4 paragrafos\n</user_message>"},
		{Role: schema.User, Content: "<environment_details>\n# VSCode Visible Files\n\n# VSCode Open Tabs\nAGENTS.md\n</environment_details>"},
	}
	got := compactMessagesForToolDrivenClient(sanitizeOpenAIAgentMessages(msgs))
	if len(got) != 1 {
		t.Fatalf("expected 1 message, got %d", len(got))
	}
	want := "cuentame una historia alternativa de Miuká y su padre de 4 paragrafos"
	if got[0].Content != want {
		t.Fatalf("got %q want %q", got[0].Content, want)
	}
}

func TestCompactMessagesForToolDrivenClient_noNewTurnAfterAssistant(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.User, Content: "<user_message>\ncuentame una historia alternativa de Abore y sus hijos de 4 paragrafos\n</user_message>"},
		{Role: schema.Assistant, Content: "En un bosque lejano..."},
		{Role: schema.User, Content: "<environment_details>\n# VSCode Visible Files\n</environment_details>"},
	}
	got := compactMessagesForToolDrivenClient(sanitizeOpenAIAgentMessages(msgs))
	if len(got) != 0 {
		t.Fatalf("expected no new user turn, got %+v", got)
	}
}

func TestCompactMessagesForToolDrivenClient_picksFollowUpQuestion(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.User, Content: "<user_message>\ncuentame una historia alternativa de Abore y sus hijos de 4 paragrafos\n</user_message>"},
		{Role: schema.Assistant, Content: "En un bosque lejano..."},
		{Role: schema.User, Content: "<user_message>\nque agente eres?\n</user_message>"},
		{Role: schema.User, Content: "<environment_details>\n# VSCode Visible Files\n</environment_details>"},
	}
	got := compactMessagesForToolDrivenClient(sanitizeOpenAIAgentMessages(msgs))
	if len(got) != 1 {
		t.Fatalf("expected 1 message, got %d", len(got))
	}
	if got[0].Content != "que agente eres?" {
		t.Fatalf("got %q", got[0].Content)
	}
}

// TestCompactMessagesForToolDrivenClient_preservesToolLoopAttachment covers
// the RooCode flow: the client closed a tool loop locally (read_file) and
// re-sent the transcript to the backend. The user request that triggered
// the loop must be kept and the tool result (file contents) must be
// attached so the agent sees the file. Without this, file attachments that
// flow through tool-declaring clients were silently dropped.
func TestCompactMessagesForToolDrivenClient_preservesToolLoopAttachment(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.User, Content: "lee el fichero STATUS.md y dime qué fases están pendientes"},
		{
			Role:    schema.Assistant,
			Content: "",
			ToolCalls: []schema.ToolCall{{
				ID:       "call_abc",
				Type:     "function",
				Function: schema.FunctionCall{Name: "read_file", Arguments: `{"fileKey":"STATUS.md"}`},
			}},
		},
		{
			Role:       schema.RoleType("tool"),
			Name:       "read_file",
			ToolCallID: "call_abc",
			Content:    "# Status\n\n## Pending\n- Workflows + sandboxes + Docker images",
		},
	}
	got := compactMessagesForToolDrivenClient(sanitizeOpenAIAgentMessages(msgs))
	if len(got) != 1 {
		t.Fatalf("expected 1 message, got %d: %+v", len(got), got)
	}
	if got[0].Role != schema.User {
		t.Fatalf("expected user role, got %s", got[0].Role)
	}
	if !strings.Contains(got[0].Content, "lee el fichero STATUS.md") {
		t.Fatalf("originating user ask not preserved: %q", got[0].Content)
	}
	if !strings.Contains(got[0].Content, "Workflows + sandboxes + Docker images") {
		t.Fatalf("tool payload not attached: %q", got[0].Content)
	}
	if !strings.Contains(got[0].Content, "Contenido del adjunto") {
		t.Fatalf("expected attachment prefix, got %q", got[0].Content)
	}
}

// TestTrailingToolLoop covers the loop detector directly.
func TestTrailingToolLoop(t *testing.T) {
	t.Run("detects simple loop", func(t *testing.T) {
		msgs := []*schema.Message{
			{Role: schema.User, Content: "q"},
			{Role: schema.Assistant, Content: "", ToolCalls: []schema.ToolCall{{ID: "1", Function: schema.FunctionCall{Name: "x"}}}},
			{Role: schema.RoleType("tool"), Content: "result", ToolCallID: "1"},
		}
		loop := trailingToolLoop(msgs)
		if loop == nil {
			t.Fatalf("expected loop")
		}
		if loop.originatingIdx != 0 || loop.toolStart != 2 {
			t.Fatalf("got %+v", loop)
		}
	})
	t.Run("returns nil without assistant tool_call", func(t *testing.T) {
		msgs := []*schema.Message{
			{Role: schema.User, Content: "q"},
			{Role: schema.Assistant, Content: "plain text reply"},
		}
		if loop := trailingToolLoop(msgs); loop != nil {
			t.Fatalf("expected nil, got %+v", loop)
		}
	})
	t.Run("returns nil without trailing tool message", func(t *testing.T) {
		msgs := []*schema.Message{
			{Role: schema.User, Content: "q"},
		}
		if loop := trailingToolLoop(msgs); loop != nil {
			t.Fatalf("expected nil, got %+v", loop)
		}
	})
}
