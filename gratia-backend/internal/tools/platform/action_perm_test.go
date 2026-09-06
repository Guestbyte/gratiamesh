package platform

import "testing"

func TestActionRequiredPerm(t *testing.T) {
	cases := map[string]string{
		"agents.list":           "agents.read",
		"agents.create":         "agents.update",
		"knowledge.list":        "knowledge.read",
		"knowledge.reindex":     "knowledge.reindex",
		"users.list":            "users.read",
		"users.create":          "users.manage",
		"settings.get":          "settings.read",
		"settings.update":       "settings.manage",
		"eval.datasets.list":    "eval.read",
		"eval.suites.run":       "eval.manage",
		"alerts.status":              "settings.read",
		"alerts.rules.list":          "settings.read",
		"alerts.firings.list":        "settings.read",
		"alerts.firings.get":         "settings.read",
		"alerts.rules.update":        "settings.manage",
		"alerts.firings.bulk_delete": "settings.manage",
		"alerts.test":                "settings.manage",
		"platform.actions":      "ui.admin_access",
		"unknown.thing":         "ui.admin_access",
	}
	for action, want := range cases {
		if got := actionRequiredPerm(action); got != want {
			t.Errorf("%s: got %q want %q", action, got, want)
		}
	}
}
