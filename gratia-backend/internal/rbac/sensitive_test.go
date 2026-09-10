package rbac

import "testing"

func TestIsSensitiveDenial(t *testing.T) {
	cases := []struct {
		perm, method string
		want         bool
	}{
		{"agents.create", "POST", true},
		{"agents.read", "GET", false},
		{"users.read", "GET", true},
		{"rbac.manage", "GET", true},
		{"sandboxes.security", "GET", true},
		{"providers.manage", "GET", true},
		{"ui.admin_access", "GET", true},
		{"jobs.read", "GET", false},
		{"knowledge.read", "HEAD", false},
	}
	for _, tc := range cases {
		if got := IsSensitiveDenial(tc.perm, tc.method); got != tc.want {
			t.Fatalf("%s %s: got %v want %v", tc.method, tc.perm, got, tc.want)
		}
	}
}

func TestResourceTypeFromPermission(t *testing.T) {
	if ResourceTypeFromPermission("agents.create") != "agents" {
		t.Fatal(ResourceTypeFromPermission("agents.create"))
	}
	if ResourceTypeFromPermission("") != "rbac" {
		t.Fatal("empty")
	}
}
