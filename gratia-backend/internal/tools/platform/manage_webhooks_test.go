package platform

import (
	"testing"
)

func TestWebhookActionsRegistered(t *testing.T) {
	want := []string{
		"webhooks.summary",
		"webhooks.triggers.list",
		"webhooks.triggers.get",
		"webhooks.triggers.create",
		"webhooks.subscriptions.list",
		"webhooks.subscriptions.test",
		"webhooks.emit",
		"webhooks.events.list",
		"webhooks.outbound.retry",
	}
	for _, a := range want {
		if !HasAction(a) {
			t.Fatalf("missing action %s", a)
		}
	}
}

func TestValidateEmitEventType(t *testing.T) {
	if err := validateEmitEventType("agent_run.completed"); err != nil {
		t.Fatal(err)
	}
	if err := validateEmitEventType("webhook.test"); err != nil {
		t.Fatal(err)
	}
	if err := validateEmitEventType("not.a.real.event"); err == nil {
		t.Fatal("expected error")
	}
}
