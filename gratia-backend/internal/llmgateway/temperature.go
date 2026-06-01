package llmgateway

import "github.com/jackc/pgx/v5/pgtype"

// EffectiveTemperature: agent override when set, else LLM, else 1.0 (OpenAI default).
func EffectiveTemperature(agent, llm pgtype.Float8) float64 {
	if agent.Valid {
		return agent.Float64
	}
	if llm.Valid {
		return llm.Float64
	}
	return 1.0
}
