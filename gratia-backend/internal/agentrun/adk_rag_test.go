package agentrun

import (
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestExtractLastUserContent_SkipsAssistant(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.User, Content: "first"},
		{Role: schema.Assistant, Content: "reply"},
		{Role: schema.User, Content: "second"},
	}
	got := extractLastUserContent(msgs)
	if got != "second" {
		t.Fatalf("expected %q, got %q", "second", got)
	}
}

func TestExtractLastUserContent_TrimsWhitespace(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.User, Content: "   hello world   \n"},
	}
	got := extractLastUserContent(msgs)
	if got != "hello world" {
		t.Fatalf("expected trimmed, got %q", got)
	}
}

func TestExtractLastUserContent_EmptyWhenNoUser(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.Assistant, Content: "hi"},
		{Role: schema.System, Content: "sys"},
	}
	got := extractLastUserContent(msgs)
	if got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
}

func TestExtractLastUserContent_NilEntriesAreSkipped(t *testing.T) {
	msgs := []*schema.Message{
		nil,
		{Role: schema.User, Content: "found"},
	}
	got := extractLastUserContent(msgs)
	if got != "found" {
		t.Fatalf("expected %q, got %q", "found", got)
	}
}

func TestFormatRetrievedContext_PrefixAndBullets(t *testing.T) {
	docs := []*schema.Document{
		{Content: "doc1"},
		{Content: "doc2"},
	}
	msg := buildRetrievedContextSystemMessage(docs)
	if msg == nil {
		t.Fatal("expected non-nil message")
	}
	if msg.Role != schema.System {
		t.Fatalf("expected system role, got %s", msg.Role)
	}
	if !strings.HasPrefix(msg.Content, "Retrieved context:\n- ") {
		t.Fatalf("missing prefix: %q", msg.Content)
	}
	if !strings.Contains(msg.Content, "doc1") || !strings.Contains(msg.Content, "doc2") {
		t.Fatalf("missing docs in content: %q", msg.Content)
	}
}

func TestFormatRetrievedContext_EmptyDocsReturnsNil(t *testing.T) {
	if msg := buildRetrievedContextSystemMessage(nil); msg != nil {
		t.Fatalf("expected nil for empty docs, got %+v", msg)
	}
}

func TestFormatRetrievedContext_SkipsNilDocs(t *testing.T) {
	docs := []*schema.Document{
		nil,
		{Content: "kept"},
	}
	msg := buildRetrievedContextSystemMessage(docs)
	if msg == nil {
		t.Fatal("expected non-nil message")
	}
	if !strings.Contains(msg.Content, "kept") {
		t.Fatalf("missing 'kept': %q", msg.Content)
	}
}
