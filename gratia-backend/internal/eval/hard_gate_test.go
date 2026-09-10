package eval

import (
	"context"
	"strings"
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
)

func TestHardGateWarning_NoSuiteOrNilQueries(t *testing.T) {
	w, err := HardGateWarning(context.Background(), nil, db.GratiaAgent{})
	if err != nil || w != nil {
		t.Fatalf("want nil,nil got %v %v", w, err)
	}
	agent := db.GratiaAgent{
		EvalSuiteID: uuid.NullUUID{UUID: uuid.MustParse("11111111-1111-4111-8111-111111111111"), Valid: true},
	}
	w, err = HardGateWarning(context.Background(), nil, agent)
	if err != nil || w != nil {
		t.Fatalf("nil queries with suite: %v %v", w, err)
	}
}

func TestFormatHardGateError(t *testing.T) {
	if got := FormatHardGateError(nil); !strings.Contains(got, "eval hard gate") {
		t.Fatalf("nil warn: %q", got)
	}
	w := &EvalWarning{Message: "pass_rate low"}
	got := FormatHardGateError(w)
	if !strings.Contains(got, "pass_rate low") || !strings.Contains(got, "eval hard gate") {
		t.Fatalf("got %q", got)
	}
}

func TestHardGateAgainstRun_NilInputs(t *testing.T) {
	w, err := HardGateAgainstRun(context.Background(), nil, db.GratiaEvalSuite{}, uuid.Nil)
	if err != nil || w != nil {
		t.Fatalf("want nil,nil got %v %v", w, err)
	}
}

func TestApplySuiteSchedule_RequiresCronWhenEnabled(t *testing.T) {
	_, err := ApplySuiteSchedule(context.Background(), nil, uuid.Nil, true, "")
	if err == nil {
		t.Fatal("expected schedule_cron required")
	}
	_, err = ApplySuiteSchedule(context.Background(), nil, uuid.Nil, true, "nope")
	if err == nil {
		t.Fatal("expected invalid preset")
	}
}

func TestBuildTargetSnapshot(t *testing.T) {
	id := uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	llm := uuid.MustParse("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb")
	agent := db.GratiaAgent{
		ID:        id,
		Name:      "Demo",
		Indicator: "demo",
		LLMID:     uuid.NullUUID{UUID: llm, Valid: true},
	}
	raw := string(BuildTargetSnapshot(agent))
	for _, want := range []string{id.String(), llm.String(), "demo", TargetKindAgent} {
		if !strings.Contains(raw, want) {
			t.Fatalf("missing %q in %s", want, raw)
		}
	}
}
