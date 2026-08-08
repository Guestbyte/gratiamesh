package observability

import (
	"context"
	"net/http"
	"regexp"
	"strings"
)

// UUID-ish segment used to pull resource ids from URL paths in global HTTP
// middleware (chi.URLParam is empty before route matching).
var pathUUID = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ApplyHTTPTraceContext binds LangSmith conversation/resource context from
// request headers and URL path segments onto ctx.
func ApplyHTTPTraceContext(ctx context.Context, r *http.Request) context.Context {
	if r == nil {
		return ctx
	}
	if c := ConversationFromRequest(r, nil); c.ThreadID != "" || c.UserID != "" {
		ctx = WithConversation(ctx, c)
	}
	if sid := chatSessionIDFromPath(r.URL.Path); sid != "" {
		ctx = WithConversation(ctx, Conversation{ThreadID: sid, SessionID: sid})
	}
	if res, ok := resourceFromPath(r.URL.Path); ok {
		ctx = WithResource(ctx, res)
	}
	return ctx
}

func chatSessionIDFromPath(path string) string {
	// /api/v1/playground/sessions/{id}/… and /api/v1/chat/sessions/{id}/…
	for _, marker := range []string{"/playground/sessions/", "/chat/sessions/"} {
		if i := strings.Index(path, marker); i >= 0 {
			rest := path[i+len(marker):]
			id, _, _ := strings.Cut(rest, "/")
			if pathUUID.MatchString(id) {
				return id
			}
		}
	}
	return ""
}

func resourceFromPath(path string) (Resource, bool) {
	type rule struct {
		prefix string
		kind   string
	}
	rules := []rule{
		{"/api/v1/knowledge/", "knowledge"},
		{"/api/v1/datasources/", "datasource"},
		{"/api/v1/data-retrievers/", "data_retriever"},
		{"/api/v1/agents/", "agent"},
		{"/api/v1/tools/", "tool"},
		{"/api/v1/llm/", "llm"},
		{"/api/v1/llms/", "llm"},
		{"/api/v1/users/", "user"},
	}
	for _, rule := range rules {
		if !strings.Contains(path, rule.prefix) {
			continue
		}
		ids := uuidSegmentsAfter(path, rule.prefix)
		if len(ids) == 0 {
			continue
		}
		// knowledge/{id}/documents/{docId}
		if rule.kind == "knowledge" && strings.Contains(path, "/documents/") && len(ids) >= 2 {
			return Resource{Kind: "document", ID: ids[1]}, true
		}
		return Resource{Kind: rule.kind, ID: ids[0]}, true
	}
	return Resource{}, false
}

func uuidSegmentsAfter(path, prefix string) []string {
	i := strings.Index(path, prefix)
	if i < 0 {
		return nil
	}
	rest := path[i+len(prefix):]
	var out []string
	for _, seg := range strings.Split(rest, "/") {
		if pathUUID.MatchString(seg) {
			out = append(out, seg)
		}
	}
	return out
}
