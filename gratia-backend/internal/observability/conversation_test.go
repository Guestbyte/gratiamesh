package observability

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/attribute"
)

func TestConversationFromRequest_Headers(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	r.Header.Set("X-Thread-Id", "thread-1")
	r.Header.Set("X-User-Id", "user-9")
	c := ConversationFromRequest(r, nil)
	if c.ThreadID != "thread-1" || c.SessionID != "thread-1" || c.UserID != "user-9" {
		t.Fatalf("got %+v", c)
	}
}

func TestConversationFromRequest_BodyFields(t *testing.T) {
	body := []byte(`{"model":"gpt","session_id":"sess-42","user":"ext-user"}`)
	r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	c := ConversationFromRequest(r, body)
	if c.ThreadID != "sess-42" || c.SessionID != "sess-42" || c.UserID != "ext-user" {
		t.Fatalf("got %+v", c)
	}
}

func TestConversationFromRequest_UserAsThreadFallback(t *testing.T) {
	body := []byte(`{"model":"gpt","user":"sticky-client"}`)
	c := ConversationFromRequest(httptest.NewRequest(http.MethodPost, "/", nil), body)
	if c.ThreadID != "sticky-client" || c.SessionID != "sticky-client" {
		t.Fatalf("got %+v", c)
	}
}

func TestConversationFromRequest_HeaderWinsOverBody(t *testing.T) {
	body := []byte(`{"thread_id":"from-body"}`)
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.Header.Set("X-Session-Id", "from-header")
	c := ConversationFromRequest(r, body)
	if c.ThreadID != "from-header" {
		t.Fatalf("thread=%q", c.ThreadID)
	}
}

func TestAttrsFromContext_ConversationAndResource(t *testing.T) {
	ctx := WithConversation(context.Background(), Conversation{
		ThreadID:  "t1",
		SessionID: "t1",
		UserID:    "u1",
	})
	ctx = WithResource(ctx, Resource{Kind: "knowledge", ID: "k1", Name: "docs"})
	attrs := attrsFromContext(ctx)
	got := map[string]string{}
	for _, a := range attrs {
		if a.Value.Type() == attribute.STRING {
			got[string(a.Key)] = a.Value.AsString()
		}
	}
	for _, key := range []string{
		"langsmith.metadata.thread_id",
		"langsmith.metadata.session_id",
		"langsmith.metadata.user_id",
		"langsmith.metadata.knowledge_id",
		"langsmith.metadata.resource_kind",
	} {
		if got[key] == "" {
			t.Fatalf("missing attr %s in %#v", key, got)
		}
	}
	if _, ok := got["langsmith.trace.session_id"]; ok {
		t.Fatal("langsmith.trace.session_id must not be set (causes LangSmith OTLP 404)")
	}
	if got["langsmith.metadata.thread_id"] != "t1" {
		t.Fatalf("thread_id=%q", got["langsmith.metadata.thread_id"])
	}
	if got["langsmith.metadata.knowledge_id"] != "k1" {
		t.Fatalf("knowledge_id=%q", got["langsmith.metadata.knowledge_id"])
	}
}

func TestResourceFromPath(t *testing.T) {
	kid := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	did := "11111111-2222-3333-4444-555555555555"
	cases := []struct {
		path     string
		wantKind string
		wantID   string
		ok       bool
	}{
		{"/api/v1/knowledge/" + kid, "knowledge", kid, true},
		{"/api/v1/knowledge/" + kid + "/reindex", "knowledge", kid, true},
		{"/api/v1/knowledge/" + kid + "/documents/" + did + "/retry", "document", did, true},
		{"/api/v1/datasources/" + kid + "/probe", "datasource", kid, true},
		{"/api/v1/agents/" + kid + "/run", "agent", kid, true},
		{"/api/v1/knowledge", "", "", false},
		{"/api/v1/knowledge/upload", "", "", false},
	}
	for _, tc := range cases {
		res, ok := resourceFromPath(tc.path)
		if ok != tc.ok {
			t.Fatalf("%s: ok=%v want %v", tc.path, ok, tc.ok)
		}
		if !tc.ok {
			continue
		}
		if res.Kind != tc.wantKind || !strings.EqualFold(res.ID, tc.wantID) {
			t.Fatalf("%s: got %+v want %s/%s", tc.path, res, tc.wantKind, tc.wantID)
		}
	}
}

func TestChatSessionIDFromPath(t *testing.T) {
	sid := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	if got := chatSessionIDFromPath("/api/v1/playground/sessions/" + sid + "/run"); got != sid {
		t.Fatalf("got %q", got)
	}
	if got := chatSessionIDFromPath("/api/v1/knowledge/" + sid); got != "" {
		t.Fatalf("unexpected session id %q", got)
	}
}

func TestApplyHTTPTraceContext(t *testing.T) {
	kid := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	r := httptest.NewRequest(http.MethodGet, "/api/v1/knowledge/"+kid+"/search", nil)
	r.Header.Set("X-Thread-Id", "ext-thread")
	ctx := ApplyHTTPTraceContext(context.Background(), r)
	c, ok := ConversationFromContext(ctx)
	if !ok || c.ThreadID != "ext-thread" {
		t.Fatalf("conversation=%+v ok=%v", c, ok)
	}
	res, ok := ResourceFromContext(ctx)
	if !ok || res.Kind != "knowledge" || res.ID != kid {
		t.Fatalf("resource=%+v ok=%v", res, ok)
	}
}
