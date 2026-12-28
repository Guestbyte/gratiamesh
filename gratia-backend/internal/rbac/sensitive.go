package rbac

import (
	"strings"
)

// IsSensitiveDenial reports whether a 403 for required permission should be
// persisted to audit_events (and EventRbacDenied). Always log via slog.
func IsSensitiveDenial(permission, method string) bool {
	method = strings.ToUpper(strings.TrimSpace(method))
	if method != "GET" && method != "HEAD" && method != "OPTIONS" {
		return true
	}
	switch permission {
	case PermUIAdminAccess, "providers.manage", "import_export.manage",
		"sandboxes.deploy", "sandboxes.commands", "sandboxes.security", PermSandboxesAgentEnable:
		return true
	}
	if strings.HasPrefix(permission, "rbac.") || strings.HasPrefix(permission, "users.") {
		return true
	}
	return false
}

// ResourceTypeFromPermission maps permission code domain to audit resource_type.
func ResourceTypeFromPermission(permission string) string {
	if permission == "" {
		return "rbac"
	}
	if i := strings.IndexByte(permission, '.'); i > 0 {
		return permission[:i]
	}
	return permission
}
