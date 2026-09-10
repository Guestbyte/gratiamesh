package server

import "testing"

func TestLegacyAdminUIRedirect(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"/", "/v2/", true},
		{"/agents", "/v2/build/agents/", true},
		{"/agents/", "/v2/build/agents/", true},
		{"/login/", "/v2/login/", true},
		{"/admin/jobs", "/v2/operate/jobs/", true},
		{"/v2/operate/dlq", "/v2/operate/jobs?status=failed", true},
		{"/v2/operate/dlq/", "/v2/operate/jobs?status=failed", true},
		{"/chat", "/v2/build/playground/", true},
		{"/metrics/", "/v2/operate/metrics/", true},
		{"/v2/build/agents", "", false},
		{"/app/", "", false},
		{"/lib/agents/page.js", "", false},
		{"/api/v1/agents", "", false},
	}
	for _, tc := range cases {
		got, ok := legacyAdminUIRedirect(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("legacyAdminUIRedirect(%q) = (%q, %v); want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}
