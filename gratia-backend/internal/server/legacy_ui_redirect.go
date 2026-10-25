package server

import "strings"

// legacyAdminUIRedirect maps retired admin UI paths to Gratia Console (/admin/…).
// Exact "/metrics" is Prometheus (handled elsewhere); only "/metrics/" hits this map
// after TrimSuffix → "/metrics".
func legacyAdminUIRedirect(path string) (string, bool) {
	if target, ok := legacyV2ToAdminRedirect(path); ok {
		return target, true
	}
	p := path
	if p != "/" {
		p = strings.TrimSuffix(p, "/")
	}
	target, ok := legacyAdminUIPaths[p]
	return target, ok
}

// legacyV2ToAdminRedirect preserves bookmarks from the retired /v2/ URL prefix.
func legacyV2ToAdminRedirect(path string) (string, bool) {
	clean := strings.TrimSuffix(path, "/")
	if clean == "/v2" {
		return "/admin/", true
	}
	if !strings.HasPrefix(clean, "/v2/") {
		return "", false
	}
	suffix := strings.TrimPrefix(clean, "/v2")
	if suffix == "/operate/dlq" {
		return "/admin/operate/jobs?status=failed", true
	}
	return "/admin" + suffix + "/", true
}

var legacyAdminUIPaths = map[string]string{
	"/login":           "/admin/login/",
	"/agents":          "/admin/build/agents/",
	"/llms":            "/admin/build/models/",
	"/tools":           "/admin/build/tools/",
	"/data-agents":     "/admin/build/data-agents/",
	"/playground":      "/admin/build/playground/",
	"/chat":            "/admin/build/playground/",
	"/admin/sandboxes": "/admin/build/sandboxes/",
	"/knowledge":       "/admin/discover/knowledge/",
	"/datasources":     "/admin/discover/datasources/",
	"/data-retrievers": "/admin/discover/data-retrievers/",
	"/admin/jobs":      "/admin/operate/jobs/",
	"/metrics":         "/admin/operate/metrics/",
	"/users":           "/admin/manage/users/",
	"/settings":        "/admin/manage/settings/",
}
