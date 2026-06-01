package llmgateway

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestEffectiveTemperature(t *testing.T) {
	agent := pgtype.Float8{Float64: 0.2, Valid: true}
	llm := pgtype.Float8{Float64: 0.8, Valid: true}
	if got := EffectiveTemperature(agent, llm); got != 0.2 {
		t.Fatalf("agent override: got %v want 0.2", got)
	}
	if got := EffectiveTemperature(pgtype.Float8{}, llm); got != 0.8 {
		t.Fatalf("llm fallback: got %v want 0.8", got)
	}
	if got := EffectiveTemperature(pgtype.Float8{}, pgtype.Float8{}); got != 1.0 {
		t.Fatalf("default: got %v want 1.0", got)
	}
}
