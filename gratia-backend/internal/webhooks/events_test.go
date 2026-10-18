package webhooks

import "testing"

func TestValidateSubscriptionEvents(t *testing.T) {
	t.Parallel()
	if err := ValidateSubscriptionEvents(nil); err == nil {
		t.Fatal("empty events should fail")
	}
	if err := ValidateSubscriptionEvents([]string{EventBackgroundJobFailed, EventAuditRecorded, EventRbacDenied}); err != nil {
		t.Fatalf("new catalog events: %v", err)
	}
	if err := ValidateSubscriptionEvents([]string{"not.a.real.event"}); err == nil {
		t.Fatal("unknown event should fail")
	}
}
