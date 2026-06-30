package handlers

import (
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestCleanRooCodeUserContent_extractsTask(t *testing.T) {
	in := "[ERROR] You did not use a tool in your previous response! Please retry with a tool use.\n\n# Reminder\n\nTool use is mandatory.\n\ncuentame una historia de 4 paragrafos sobre un perro desarrollador"
	got := cleanRooCodeUserContent(in)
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
