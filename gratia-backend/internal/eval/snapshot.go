package eval

import (
	"encoding/json"

	"gratia/internal/db"
)

// BuildTargetSnapshot captures agent identity for the run row.
func BuildTargetSnapshot(agent db.GratiaAgent) []byte {
	snap := map[string]any{
		"target_kind": TargetKindAgent,
		"agent_id":    agent.ID.String(),
		"agent_name":  agent.Name,
		"indicator":   agent.Indicator,
	}
	if agent.LLMID.Valid {
		snap["llm_id"] = agent.LLMID.UUID.String()
	}
	b, _ := json.Marshal(snap)
	return b
}
