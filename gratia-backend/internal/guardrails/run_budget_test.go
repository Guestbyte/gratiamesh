package guardrails

import (
	"strings"
	"testing"
)

func TestParseNormalizeRunBudget(t *testing.T) {
	b, err := ParseRunBudget([]byte(`{"max_tokens_per_run":50000,"max_llm_calls":12,"max_tool_rounds":8}`))
	if err != nil || b == nil {
		t.Fatalf("parse: %+v err=%v", b, err)
	}
	if b.MaxTokensPerRun != 50000 || b.MaxLLMCalls != 12 || b.MaxToolRounds != 8 || !b.ToolRoundsSet {
		t.Fatalf("unexpected: %+v", b)
	}
	norm, err := NormalizeRunBudget(b)
	if err != nil || norm == nil {
		t.Fatal(err)
	}
	raw, err := RunBudgetToJSON(norm)
	if err != nil || len(raw) == 0 {
		t.Fatalf("tojson: %s err=%v", raw, err)
	}
	empty, err := ParseRunBudget(nil)
	if err != nil || empty != nil {
		t.Fatalf("nil raw: %+v", empty)
	}
}

func TestCheckSpendCapAndRetries(t *testing.T) {
	b := &RunBudget{MaxTokensPerRun: 100, MaxLLMCalls: 2, MaxToolRounds: 1, ToolRoundsSet: true}
	if d := CheckSpendCap(b, 99); !d.Allow {
		t.Fatalf("under: %+v", d)
	}
	if d := CheckSpendCap(b, 100); d.Allow {
		t.Fatalf("at cap should block: %+v", d)
	}
	if d := CheckMaxLLMCalls(b, 1); !d.Allow {
		t.Fatalf("1 of 2 should allow: %+v", d)
	}
	if d := CheckMaxLLMCalls(b, 2); d.Allow {
		t.Fatalf("2 of 2 should block next: %+v", d)
	}
	if d := CheckMaxLLMCalls(b, 2); d.Allow || !strings.Contains(d.Message, "LLM calls") {
		t.Fatalf("LLM block message should name LLM calls: %+v", d)
	}
	if d := CheckMaxToolRounds(b, 0); !d.Allow {
		t.Fatalf("first tool round allow: %+v", d)
	}
	if d := CheckMaxToolRounds(b, 1); d.Allow {
		t.Fatalf("second tool round block: %+v", d)
	}
	if d := CheckMaxToolRounds(b, 1); d.Allow || !strings.Contains(d.Message, "tool rounds") {
		t.Fatalf("tool rounds block message should name tool rounds: %+v", d)
	}
	if EffectiveMaxToolRounds(nil) != DefaultMaxToolRounds {
		t.Fatalf("default tool rounds")
	}
}

func TestCheckRequireRAGCitation(t *testing.T) {
	if d := CheckRequireRAGCitation(CitationCheckInput{Require: false, HitCount: 0}); !d.Allow {
		t.Fatal("disabled should allow")
	}
	if d := CheckRequireRAGCitation(CitationCheckInput{Require: true, HitCount: 0}); d.Allow {
		t.Fatal("no hits should block")
	}
	if d := CheckRequireRAGCitation(CitationCheckInput{Require: true, HitCount: 1, MinSources: 1}); !d.Allow {
		t.Fatal("one hit should allow")
	}
}
