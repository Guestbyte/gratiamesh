package server

import "testing"

func TestLegacyAdminUIRedirect(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"/agents", "/admin/build/agents/", true},
		{"/agents/", "/admin/build/agents/", true},
		{"/login/", "/admin/login/", true},
		{"/admin/jobs", "/admin/operate/jobs/", true},
		{"/v2/operate/dlq", "/admin/operate/jobs?status=failed", true},
		{"/v2/operate/dlq/", "/admin/operate/jobs?status=failed", true},
		{"/v2/", "/admin/", true},
		{"/v2/build/agents", "/admin/build/agents/", true},
		{"/chat", "/admin/build/playground/", true},
		{"/metrics/", "/admin/operate/metrics/", true},
		{"/admin/build/agents", "", false},
		{"/admin/", "", false},
		{"/", "", false},
	}
	for _, c := range cases {
		got, ok := legacyAdminUIRedirect(c.in)
		if ok != c.ok || got != c.want {
			t.Fatalf("%q → (%q,%v) want (%q,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}
