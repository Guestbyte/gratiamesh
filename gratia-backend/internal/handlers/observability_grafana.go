package handlers

import (
	"net/http"
	"os"
	"strings"

	"gratia/internal/httpx"
)

// GrafanaObservabilityStatus is admin-facing access info for the bundled Grafana.
type GrafanaObservabilityStatus struct {
	Enabled        bool   `json:"enabled"`
	URL            string `json:"url,omitempty"`
	AdminUser      string `json:"admin_user,omitempty"`
	AdminPassword  string `json:"admin_password,omitempty"`
	PasswordSource string `json:"password_source,omitempty"`
	ResetHint      string `json:"reset_hint,omitempty"`
}

// GetGrafanaObservability returns Grafana URL + admin credentials from env
// (Helm Secret GF_SECURITY_ADMIN_PASSWORD). Requires settings.manage.
func GetGrafanaObservability(w http.ResponseWriter, r *http.Request) {
	url := strings.TrimSpace(os.Getenv("GRATIA_GRAFANA_PUBLIC_URL"))
	pass := strings.TrimSpace(os.Getenv("GF_SECURITY_ADMIN_PASSWORD"))
	user := strings.TrimSpace(os.Getenv("GF_SECURITY_ADMIN_USER"))
	if user == "" {
		user = "admin"
	}
	out := GrafanaObservabilityStatus{
		Enabled: url != "",
		URL:     url,
		PasswordSource: "Helm values: observability.grafana.adminPassword " +
			"(Secret key GF_SECURITY_ADMIN_PASSWORD). Set on install/upgrade; do not commit real passwords.",
		ResetHint: "Change observability.grafana.adminPassword and re-run make observability-up, " +
			"or: make observability-grafana-reset-password (syncs Secret → Grafana DB).",
	}
	if url != "" {
		out.AdminUser = user
		out.AdminPassword = pass
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
