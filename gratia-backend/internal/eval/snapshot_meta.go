package eval

import (
	"encoding/json"

	"gratia/internal/db"
)

// AttachRunMetadata adds reproducibility fields (judges, judge LLM) to target_snapshot.
func AttachRunMetadata(snapshot []byte, suite db.GratiaEvalSuite) []byte {
	var m map[string]any
	if len(snapshot) > 0 {
		_ = json.Unmarshal(snapshot, &m)
	}
	if m == nil {
		m = map[string]any{}
	}
	if len(suite.Judges) > 0 {
		var judges any
		if json.Unmarshal(suite.Judges, &judges) == nil {
			m["eval_judges"] = judges
		}
	}
	if suite.JudgeLLMID.Valid {
		m["judge_llm_id"] = suite.JudgeLLMID.UUID.String()
	}
	m["judge_temperature"] = 0
	b, _ := json.Marshal(m)
	return b
}
