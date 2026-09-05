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
	if agent.SystemPrompt.Valid {
		snap["system_prompt"] = agent.SystemPrompt.String
	}
	b, _ := json.Marshal(snap)
	return b
}

// SnapshotWithSystemPrompt sets/replaces system_prompt on a target snapshot JSON.
// Used by prompt-improve so candidates never mutate agents or suites.
func SnapshotWithSystemPrompt(snapshot []byte, prompt string) []byte {
	var m map[string]any
	if len(snapshot) > 0 {
		_ = json.Unmarshal(snapshot, &m)
	}
	if m == nil {
		m = map[string]any{}
	}
	m["system_prompt"] = prompt
	b, _ := json.Marshal(m)
	return b
}

// SystemPromptFromSnapshot reads optional system_prompt from a run target_snapshot.
func SystemPromptFromSnapshot(snapshot []byte) (string, bool) {
	if len(snapshot) == 0 {
		return "", false
	}
	var m map[string]any
	if err := json.Unmarshal(snapshot, &m); err != nil {
		return "", false
	}
	v, ok := m["system_prompt"].(string)
	if !ok {
		return "", false
	}
	return v, true
}
