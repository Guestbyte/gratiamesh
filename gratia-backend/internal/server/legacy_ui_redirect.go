package server

import "strings"

// legacyAdminUIRedirect maps retired admin UI paths to Gratia Console (/v2/…).
// Exact "/metrics" is Prometheus (handled elsewhere); only "/metrics/" hits this map
// after TrimSuffix → "/metrics".
func legacyAdminUIRedirect(path string) (string, bool) {
	p := path
	if p != "/" {
		p = strings.TrimSuffix(p, "/")
	}
	target, ok := legacyAdminUIPaths[p]
	return target, ok
}

var legacyAdminUIPaths = map[string]string{
	"/":                "/v2/",
	"/login":           "/v2/login/",
	"/agents":          "/v2/build/agents/",
	"/llms":            "/v2/build/models/",
	"/tools":           "/v2/build/tools/",
	"/data-agents":     "/v2/build/data-agents/",
	"/playground":      "/v2/build/playground/",
	"/chat":            "/v2/build/playground/",
	"/admin/sandboxes": "/v2/build/sandboxes/",
	"/knowledge":       "/v2/discover/knowledge/",
	"/datasources":     "/v2/discover/datasources/",
	"/data-retrievers": "/v2/discover/data-retrievers/",
	"/admin/jobs":      "/v2/operate/jobs/",
	// Retired v2 DLQ page (folded into Jobs with the failed filter).
	"/v2/operate/dlq":  "/v2/operate/jobs?status=failed",
	"/metrics":         "/v2/operate/metrics/",
	"/users":           "/v2/manage/users/",
	"/settings":        "/v2/manage/settings/",
}
