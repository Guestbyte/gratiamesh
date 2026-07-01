package handlers

import (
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

func TestSanitizeOpenAIAgentMessages_dropsToolRole(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.User, Content: "hi"},
		{Role: schema.RoleType("tool"), Content: `{"ok":true}`},
	}
	got := sanitizeOpenAIAgentMessages(msgs)
	if len(got) != 1 || got[0].Content != "hi" {
		t.Fatalf("got %+v", got)
	}
}

func TestSanitizeOpenAIAgentMessages_promotesToolRoleUserMessage(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.User, Content: "<user_message>\ncuentame una historia alternativa de Abore y sus hijos de 2 paragrafos\n</user_message>"},
		{Role: schema.Assistant, Content: ""},
		{Role: schema.RoleType("tool"), Content: `{"result":"story"}`},
		{Role: schema.RoleType("tool"), Content: "<user_message>\nok... ahora dime un chiste de esa historia\n</user_message>\n<environment_details>\n# VSCode Visible Files\n</environment_details>"},
		{Role: schema.User, Content: "<environment_details>\n# VSCode Visible Files\n</environment_details>"},
	}
	got := sanitizeOpenAIAgentMessages(msgs)
	if len(got) != 3 {
		t.Fatalf("expected 3 messages, got %d: %+v", len(got), got)
	}
	if got[0].Content != "cuentame una historia alternativa de Abore y sus hijos de 2 paragrafos" {
		t.Fatalf("first user: %q", got[0].Content)
	}
	if got[1].Role != schema.Assistant {
		t.Fatalf("expected assistant boundary, got %s", got[1].Role)
	}
	if got[2].Content != "ok... ahora dime un chiste de esa historia" {
		t.Fatalf("promoted tool user: %q", got[2].Content)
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
