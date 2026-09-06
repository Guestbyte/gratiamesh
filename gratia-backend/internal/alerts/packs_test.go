package alerts

import (
	"testing"
	"time"
)

func TestPackThresholds(t *testing.T) {
	t.Parallel()
	if LoginFailedWindow <= 0 {
		t.Fatal("LoginFailedWindow must be positive")
	}
	if LoginFailedBurstThreshold < 2 {
		t.Fatal("burst threshold too low")
	}
	if RbacDeniedWindow <= 0 {
		t.Fatal("RbacDeniedWindow must be positive")
	}
	if RbacDeniedThreshold < 2 {
		t.Fatal("rbac digest threshold too low")
	}
}

func TestPackKindsRegistered(t *testing.T) {
	t.Parallel()
	kinds := map[string]bool{
		KindKnowledgeReindexFailed: true,
		KindKnowledgeDegraded:      true,
		KindLoginFailed:            true,
		KindLoginFailedBurst:       true,
		KindRbacDenied:             true,
		KindRbacDeniedDigest:       true,
		KindAPIKeyRotated:          true,
		KindAgentRunFailed:         true,
		KindBackgroundJobFailed:    true,
		KindSandboxDeployFailed:    true,
		KindWebhookExhausted:       true,
	}
	for k := range kinds {
		if k == "" {
			t.Fatalf("empty kind in pack set")
		}
	}
	if len(kinds) != 11 {
		t.Fatalf("expected 11 pack kinds, got %d", len(kinds))
	}
	// ensure no kind collides with MVP kinds
	if kinds[KindEvalThresholdFailed] || kinds[KindQuotaWarning] {
		t.Fatal("pack kind set collides with MVP kinds")
	}
}

func TestPackKindsNamingConvention(t *testing.T) {
	t.Parallel()
	kinds := []string{
		KindKnowledgeReindexFailed, KindKnowledgeDegraded,
		KindLoginFailedBurst, KindRbacDeniedDigest, KindAPIKeyRotated,
		KindAgentRunFailed, KindBackgroundJobFailed, KindSandboxDeployFailed, KindWebhookExhausted,
	}
	for _, k := range kinds {
		if len(k) < 3 || k[0] == '.' || k[len(k)-1] == '.' {
			t.Fatalf("malformed kind %q", k)
		}
	}
	// sliding windows are dogfooded in dedupe keys: verify time formatting helpers are stable
	now := time.Now().UTC().Format("2006010215")
	if len(now) != 10 {
		t.Fatalf("unexpected window key %q", now)
	}
}

func TestChannelInternalConstant(t *testing.T) {
	t.Parallel()
	if ChannelInternal != "internal" {
		t.Fatalf("ChannelInternal = %q", ChannelInternal)
	}
}