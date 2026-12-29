package workspace

import (
	"math"
	"testing"
)

func TestResolveQuotaForRoles(t *testing.T) {
	gs := DefaultGlobalSettings()
	gs.DailyActiveMinutes = 60
	gs.MaxPersistentBytesPerUser = 256 * 1024 * 1024
	gs.RoleQuotas = map[string]RoleQuota{
		"analyst": {DailyActiveMinutes: 180, MaxPersistentBytes: 1024 * 1024 * 1024},
		"admin":   {DailyActiveMinutes: 0, MaxPersistentBytes: 0}, // unlimited
	}

	// Default user without matching role override -> global defaults
	q := ResolveQuotaForRoles([]string{"viewer"}, gs)
	if q.DailyActiveMinutes != 60 || q.MaxPersistentBytes != 256*1024*1024 {
		t.Fatalf("expected global defaults, got %+v", q)
	}

	// Matching role -> role override
	q = ResolveQuotaForRoles([]string{"viewer", "analyst"}, gs)
	if q.DailyActiveMinutes != 180 || q.MaxPersistentBytes != 1024*1024*1024 {
		t.Fatalf("expected analyst override, got %+v", q)
	}

	// Multiple matching roles -> most permissive wins (unlimited = 0)
	q = ResolveQuotaForRoles([]string{"analyst", "admin"}, gs)
	if q.DailyActiveMinutes != 0 || q.MaxPersistentBytes != 0 {
		t.Fatalf("expected unlimited admin override to win, got %+v", q)
	}
}

func TestEstimateCost(t *testing.T) {
	p := PricingConfig{Currency: "EUR", PerHour: 0.20, PerGBMonth: 0.30}
	// 2 hours active = 0.40 EUR; 1 GB for 15 days (0.5 month) = 0.15 EUR -> 0.55 EUR
	got := EstimateCost(7200, 1024*1024*1024, 15, p)
	if math.Abs(got-0.55) > 0.0001 {
		t.Fatalf("expected 0.55, got %.4f", got)
	}
	// Zero rates -> 0 cost
	if z := EstimateCost(3600, 500*1024*1024, 30, PricingConfig{}); z != 0 {
		t.Fatalf("expected 0 cost with zero pricing, got %.4f", z)
	}
}
