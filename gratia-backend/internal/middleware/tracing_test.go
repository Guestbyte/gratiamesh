package middleware

import (
	"net/http/httptest"
	"testing"
)

func TestShouldTraceHTTPRequest(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"/health", false},
		{"/api/v1/footer/status", false},
		{"/api/v1/auth/me", false},
		{"/api/v1/branding", false},
		{"/api/v1/branding/avatar", false},
		{"/api/v1/llm", false},
		{"/api/v1/llm/abc", false},
		{"/api/v1/agents", false},
		{"/api/v1/agents/abc", false},
		{"/api/v1/agents/abc/run", true},
		{"/api/v1/admin/background-jobs", false},
		{"/api/v1/admin/background-jobs/123/retry", false},
		{"/api/v1/playground/sessions", false},
		{"/api/v1/playground/sessions/abc/messages", false},
		{"/api/v1/playground/sessions/abc/run", true},
		{"/v1/chat/completions", false},
		{"/api/v1/knowledge", true},
	}
	for _, tc := range cases {
		r := httptest.NewRequest("GET", tc.path, nil)
		if got := ShouldTraceHTTPRequest(r); got != tc.want {
			t.Errorf("path %q: got %v want %v", tc.path, got, tc.want)
		}
	}
}
