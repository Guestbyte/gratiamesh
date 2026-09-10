package guardrails

import (
	"strings"
	"testing"
	"time"
)

func TestWindowStartHour(t *testing.T) {
	spec := &Spec{LimitTokens: 100, Period: PeriodHour, Timezone: "Europe/Madrid"}
	now := time.Date(2026, 8, 7, 15, 45, 0, 0, time.UTC)
	start, reset, err := WindowStart(spec, now)
	if err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation("Europe/Madrid")
	localStart := start.In(loc)
	if localStart.Minute() != 0 || localStart.Second() != 0 {
		t.Fatalf("start=%v want top of hour Madrid", localStart)
	}
	if reset == nil || !reset.Equal(start.Add(time.Hour)) {
		t.Fatalf("reset=%v want start+1h", reset)
	}
}

func TestWindowStartDay(t *testing.T) {
	spec := &Spec{LimitTokens: 100, Period: PeriodDay, Timezone: "Europe/Madrid"}
	now := time.Date(2026, 8, 7, 15, 30, 0, 0, time.UTC)
	start, reset, err := WindowStart(spec, now)
	if err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation("Europe/Madrid")
	localStart := start.In(loc)
	if localStart.Hour() != 0 || localStart.Day() != 7 {
		t.Fatalf("start=%v want midnight Aug 7 Madrid", localStart)
	}
	if reset == nil || reset.In(loc).Day() != 8 {
		t.Fatalf("reset=%v", reset)
	}
}

func TestWindowStartRolling(t *testing.T) {
	spec := &Spec{LimitTokens: 100, Period: PeriodRollingDays, PeriodDays: 7}
	now := time.Date(2026, 8, 7, 12, 0, 0, 0, time.UTC)
	start, reset, err := WindowStart(spec, now)
	if err != nil {
		t.Fatal(err)
	}
	if reset != nil {
		t.Fatal("rolling should not expose calendar reset")
	}
	want := now.Add(-7 * 24 * time.Hour)
	if !start.Equal(want) {
		t.Fatalf("start=%v want %v", start, want)
	}
}

func TestResolveEffectiveInheritAndUnlimited(t *testing.T) {
	def := []byte(`{"limit_tokens":1000,"period":"day","timezone":"UTC"}`)
	eff, err := ResolveEffective(nil, def, "UTC")
	if err != nil || eff == nil || eff.LimitTokens != 1000 {
		t.Fatalf("inherit: %+v err=%v", eff, err)
	}
	eff, err = ResolveEffective([]byte(`{"limit_tokens":0}`), def, "UTC")
	if err != nil || eff != nil {
		t.Fatalf("unlimited override: %+v err=%v", eff, err)
	}
	eff, err = ResolveEffective([]byte(`{"limit_tokens":50,"period":"rolling_days","period_days":3}`), def, "UTC")
	if err != nil || eff == nil || eff.LimitTokens != 50 || eff.PeriodDays != 3 {
		t.Fatalf("custom: %+v err=%v", eff, err)
	}
}

func TestCheckBlock(t *testing.T) {
	spec := &Spec{LimitTokens: 100, Period: PeriodDay, Timezone: "UTC"}
	now := time.Date(2026, 8, 7, 12, 0, 0, 0, time.UTC)
	d, err := Check(SubjectUser, spec, 100, 0, now)
	if err != nil {
		t.Fatal(err)
	}
	if d.Allow || d.Subject != SubjectUser {
		t.Fatalf("want block: %+v", d)
	}
	d, err = Check(SubjectUser, spec, 99, 0, now)
	if err != nil || !d.Allow {
		t.Fatalf("want allow: %+v err=%v", d, err)
	}
}

func TestCheckReservedInputBlocks(t *testing.T) {
	spec := &Spec{LimitTokens: 100, Period: PeriodDay, Timezone: "UTC"}
	now := time.Date(2026, 8, 7, 12, 0, 0, 0, time.UTC)
	// used 90 + reserved 15 => 105 >= 100 → block before LLM
	d, err := Check(SubjectAgent, spec, 90, 15, now)
	if err != nil {
		t.Fatal(err)
	}
	if d.Allow || d.Reserved != 15 || d.Used != 90 {
		t.Fatalf("want reserved block: %+v", d)
	}
	if !containsAll(d.Message, "90", "15", "estimated input") {
		t.Fatalf("message should mention used+reserved: %q", d.Message)
	}
	// used 90 + reserved 9 => 99 < 100 → allow (output may still overshoot)
	d, err = Check(SubjectAgent, spec, 90, 9, now)
	if err != nil || !d.Allow {
		t.Fatalf("want allow with headroom: %+v err=%v", d, err)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}
