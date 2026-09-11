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
	// Agent versioning stamp (plan §6): which entering-live version served.
	if agent.LiveVersionNumber > 0 {
		snap["target_agent_version"] = agent.LiveVersionNumber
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

// AgentVersionFromSnapshot reads optional target_agent_version (int) from a
// run target_snapshot (agent versioning stamp, plan §6).
func AgentVersionFromSnapshot(snapshot []byte) (int32, bool) {
	if len(snapshot) == 0 {
		return 0, false
	}
	var m map[string]any
	if err := json.Unmarshal(snapshot, &m); err != nil {
		return 0, false
	}
	switch v := m["target_agent_version"].(type) {
	case float64:
		if v > 0 {
			return int32(v), true
		}
	case json.Number:
		if n, err := v.Int64(); err == nil && n > 0 {
			return int32(n), true
		}
	}
	return 0, false
}
