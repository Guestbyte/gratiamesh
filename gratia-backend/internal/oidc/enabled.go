package oidc

import (
	"os"
	"strings"

	"gratia/internal/alerts"
)

// SSOEnabled is the incident kill switch. Unset = enabled (providers still
// need enabled=true). GRATIA_OIDC_ENABLED=0|false|no|off force-disables SSO.
func SSOEnabled() bool {
	v := strings.TrimSpace(os.Getenv("GRATIA_OIDC_ENABLED"))
	if v == "" {
		return true
	}
	switch strings.ToLower(v) {
	case "0", "false", "no", "off":
		return false
	default:
		return true
	}
}

// DefaultRedirectURI is the single ACS registered at every IdP.
func DefaultRedirectURI() string {
	base := strings.TrimRight(alerts.PublicBaseURL(), "/")
	return base + "/api/v1/auth/oidc/callback"
}

// PublicBaseURL is the instance origin used for login error redirects.
func PublicBaseURL() string {
	return strings.TrimRight(alerts.PublicBaseURL(), "/")
}
