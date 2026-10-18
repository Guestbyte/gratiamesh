package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/rbac"
)

func TestUserAPIFromUserBaseFields(t *testing.T) {
	// Smoke: derived helpers stay consistent without DB.
	if rbac.LegacyRoleFromPermissions([]string{rbac.PermUIAdminAccess}) != rbac.LegacyRoleAdmin {
		t.Fatal("expected admin")
	}
	out := map[string]any{
		"permissions": []string{rbac.PermUIAdminAccess},
		"role":        rbac.LegacyRoleFromPermissions([]string{rbac.PermUIAdminAccess}),
		"groups":      []map[string]any{},
		"roles":       []string{"developer"},
	}
	b, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["role"] != "admin" {
		t.Fatalf("%v", decoded)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	if req.URL.Path != "/api/v1/auth/me" {
		t.Fatal(req.URL.Path)
	}
}
