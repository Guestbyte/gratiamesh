package middleware

import (
	"net/http/httptest"
	"testing"
)

func TestShouldTraceHTTPRequest(t *testing.T) {
	cases := []struct {
		method string
		path   string
		want   bool
	}{
		{"GET", "/health", false},
		{"GET", "/api/v1/knowledge", false}, // GETs skipped (UI noise)
		{"GET", "/api/v1/datasources", false},
		{"POST", "/api/v1/footer/status", false},
		{"POST", "/api/v1/auth/me", false},
		{"POST", "/api/v1/branding", false},
		{"POST", "/api/v1/llm", false},
		{"POST", "/api/v1/llm/abc", false},
		{"POST", "/api/v1/agents", false},
		{"POST", "/api/v1/agents/abc", false},
		{"POST", "/api/v1/agents/abc/run", false}, // handler owns root span (thread_id)
		{"POST", "/api/v1/admin/background-jobs", false},
		{"POST", "/api/v1/admin/background-jobs/123/retry", false},
		{"POST", "/api/v1/playground/sessions", false},
		{"POST", "/api/v1/playground/sessions/abc/messages", false},
		{"POST", "/api/v1/playground/sessions/abc/run", false},
		{"POST", "/v1/chat/completions", false},
		{"POST", "/api/v1/knowledge", true},
		{"POST", "/api/v1/datasources", true},
		{"POST", "/api/v1/knowledge/abc/search", true},
	}
	for _, tc := range cases {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		if got := ShouldTraceHTTPRequest(r); got != tc.want {
			t.Errorf("%s %s: got %v want %v", tc.method, tc.path, got, tc.want)
		}
	}
}
