package eval

import (
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestApplyTargetOverrides_LLM(t *testing.T) {
	orig := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	override := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	agent := db.GratiaAgent{
		LLMID:        uuid.NullUUID{UUID: orig, Valid: true},
		SystemPrompt: pgtype.Text{String: "base", Valid: true},
	}
	out, err := ApplyTargetOverrides(agent, []byte(`{"llm_id":"22222222-2222-4222-8222-222222222222","system_prompt":"over","temperature":0.1}`))
	if err != nil {
		t.Fatal(err)
	}
	if !out.LLMID.Valid || out.LLMID.UUID != override {
		t.Fatalf("llm=%v", out.LLMID)
	}
	if !out.SystemPrompt.Valid || out.SystemPrompt.String != "over" {
		t.Fatalf("prompt=%v", out.SystemPrompt)
	}
	if !out.Temperature.Valid || out.Temperature.Float64 != 0.1 {
		t.Fatalf("temp=%v", out.Temperature)
	}
	if agent.LLMID.UUID != orig {
		t.Fatal("mutated original")
	}
}

func TestApplyTargetOverrides_InvalidLLM(t *testing.T) {
	_, err := ApplyTargetOverrides(db.GratiaAgent{}, []byte(`{"llm_id":"nope"}`))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestApplyTargetOverrides_Empty(t *testing.T) {
	agent := db.GratiaAgent{Name: "x"}
	out, err := ApplyTargetOverrides(agent, nil)
	if err != nil || out.Name != "x" {
		t.Fatalf("%v %+v", err, out)
	}
}

func TestApplyTargetOverrides_ClearReasoningEffort(t *testing.T) {
	out, err := ApplyTargetOverrides(db.GratiaAgent{
		ReasoningEffort: pgtype.Text{String: "medium", Valid: true},
	}, []byte(`{"reasoning_effort":""}`))
	if err != nil {
		t.Fatal(err)
	}
	if out.ReasoningEffort.Valid {
		t.Fatalf("expected cleared, got %v", out.ReasoningEffort)
	}
}

func TestParseTargetOverrides_Trim(t *testing.T) {
	spec := ParseTargetOverrides([]byte(`{"llm_id":"  abc  "}`))
	if spec.LLMID != "abc" {
		t.Fatalf("%q", spec.LLMID)
	}
}
