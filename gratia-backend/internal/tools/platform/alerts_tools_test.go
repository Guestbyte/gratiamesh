package platform

import "testing"

func TestAlertActionsRegistered(t *testing.T) {
	want := []string{
		"alerts.status",
		"alerts.rules.list",
		"alerts.rules.update",
		"alerts.firings.list",
		"alerts.firings.get",
		"alerts.firings.bulk_delete",
		"alerts.test",
	}
	for _, a := range want {
		if !HasAction(a) {
			t.Fatalf("missing action %s", a)
		}
	}
}
