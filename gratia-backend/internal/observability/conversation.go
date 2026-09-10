package observability

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type conversationCtxKey struct{}
type resourceCtxKey struct{}

// Conversation groups multi-turn traces in LangSmith Threads.
// ThreadID is the canonical key (metadata.thread_id); SessionID is set to the
// same value unless callers need a distinct session label.
type Conversation struct {
	ThreadID  string
	SessionID string
	UserID    string
}

// Resource tags admin/API spans (knowledge, datasources, …) for LangSmith metadata.
type Resource struct {
	Kind string // knowledge | datasource | agent | llm | document | tool | …
	ID   string
	Name string
}

// WithConversation stores conversation ids for StartSpan / BindConversation.
func WithConversation(ctx context.Context, c Conversation) context.Context {
	c = normalizeConversation(c)
	if c.ThreadID == "" && c.SessionID == "" && c.UserID == "" {
		return ctx
	}
	return context.WithValue(ctx, conversationCtxKey{}, c)
}

// ConversationFromContext returns the bound conversation, if any.
func ConversationFromContext(ctx context.Context) (Conversation, bool) {
	c, ok := ctx.Value(conversationCtxKey{}).(Conversation)
	return c, ok && (c.ThreadID != "" || c.SessionID != "" || c.UserID != "")
}

// WithResource stores a domain resource id for StartSpan attribution.
func WithResource(ctx context.Context, r Resource) context.Context {
	r.Kind = strings.TrimSpace(strings.ToLower(r.Kind))
	r.ID = strings.TrimSpace(r.ID)
	r.Name = strings.TrimSpace(r.Name)
	if r.Kind == "" || r.ID == "" {
		return ctx
	}
	return context.WithValue(ctx, resourceCtxKey{}, r)
}

// ResourceFromContext returns the bound resource, if any.
func ResourceFromContext(ctx context.Context) (Resource, bool) {
	r, ok := ctx.Value(resourceCtxKey{}).(Resource)
	return r, ok && r.Kind != "" && r.ID != ""
}

func normalizeConversation(c Conversation) Conversation {
	c.ThreadID = strings.TrimSpace(c.ThreadID)
	c.SessionID = strings.TrimSpace(c.SessionID)
	c.UserID = strings.TrimSpace(c.UserID)
	if c.ThreadID == "" {
		c.ThreadID = c.SessionID
	}
	if c.SessionID == "" {
		c.SessionID = c.ThreadID
	}
	return c
}

// BindConversation attaches conversation ids to ctx and to the current span
// (so late-resolved playground session ids still land on the root run).
func BindConversation(ctx context.Context, c Conversation) context.Context {
	c = normalizeConversation(c)
	ctx = WithConversation(ctx, c)
	if span := trace.SpanFromContext(ctx); span != nil && span.IsRecording() {
		span.SetAttributes(conversationAttrs(c)...)
	}
	return ctx
}

// BindResource attaches resource metadata to ctx and the current span.
func BindResource(ctx context.Context, r Resource) context.Context {
	ctx = WithResource(ctx, r)
	if span := trace.SpanFromContext(ctx); span != nil && span.IsRecording() {
		span.SetAttributes(resourceAttrs(r)...)
	}
	return ctx
}

func conversationAttrs(c Conversation) []attribute.KeyValue {
	c = normalizeConversation(c)
	out := make([]attribute.KeyValue, 0, 8)
	if c.ThreadID != "" {
		// LangSmith Threads require metadata.thread_id / metadata.session_id.
		// Do NOT set langsmith.trace.session_id: that is LangSmith's project
		// tracer-session UUID; a chat UUID there causes OTLP 404
		// "tracer session not found" and drops the batch (no threads/tokens).
		out = append(out,
			attribute.String("langsmith.metadata.thread_id", c.ThreadID),
			attribute.String("langsmith.metadata.session_id", c.SessionID),
			attribute.String("langfuse.session.id", c.SessionID),
			attribute.String("session.id", c.SessionID),
		)
	}
	if c.UserID != "" {
		out = append(out,
			attribute.String("langsmith.metadata.user_id", c.UserID),
			attribute.String("langfuse.user.id", c.UserID),
		)
	}
	return out
}

func resourceAttrs(r Resource) []attribute.KeyValue {
	if r.Kind == "" || r.ID == "" {
		return nil
	}
	out := []attribute.KeyValue{
		attribute.String("langsmith.metadata.resource_kind", r.Kind),
		attribute.String("langsmith.metadata.resource_id", r.ID),
		attribute.String("langsmith.metadata."+r.Kind+"_id", r.ID),
	}
	if r.Name != "" {
		out = append(out, attribute.String("langsmith.metadata."+r.Kind+"_name", r.Name))
	}
	return out
}

func attrsFromContext(ctx context.Context) []attribute.KeyValue {
	var out []attribute.KeyValue
	if c, ok := ConversationFromContext(ctx); ok {
		out = append(out, conversationAttrs(c)...)
	}
	if r, ok := ResourceFromContext(ctx); ok {
		out = append(out, resourceAttrs(r)...)
	}
	return out
}

// ConversationFromRequest reads thread/session ids from common client headers
// and OpenAI-compatible body fields (session_id / thread_id / user).
func ConversationFromRequest(r *http.Request, body []byte) Conversation {
	c := Conversation{}
	if r != nil {
		c.ThreadID = firstNonEmpty(
			r.Header.Get("X-Thread-Id"),
			r.Header.Get("X-LangSmith-Thread-Id"),
			r.Header.Get("X-Session-Id"),
			r.Header.Get("X-Chat-Id"),
		)
		c.SessionID = firstNonEmpty(
			r.Header.Get("X-Session-Id"),
			r.Header.Get("X-Chat-Id"),
			c.ThreadID,
		)
		c.UserID = strings.TrimSpace(r.Header.Get("X-User-Id"))
	}
	if len(body) > 0 {
		if id := jsonStringField(body, "thread_id"); id != "" && c.ThreadID == "" {
			c.ThreadID = id
		}
		if id := jsonStringField(body, "session_id"); id != "" {
			if c.SessionID == "" {
				c.SessionID = id
			}
			if c.ThreadID == "" {
				c.ThreadID = id
			}
		}
		if u := jsonStringField(body, "user"); u != "" && c.UserID == "" {
			c.UserID = u
		}
		// If still no thread, use OpenAI "user" as a sticky client-side thread key.
		if c.ThreadID == "" && c.UserID != "" {
			c.ThreadID = c.UserID
			c.SessionID = c.UserID
		}
	}
	return normalizeConversation(c)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

// jsonStringField extracts a top-level JSON string field without requiring
// a typed request struct.
func jsonStringField(raw []byte, key string) string {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}
