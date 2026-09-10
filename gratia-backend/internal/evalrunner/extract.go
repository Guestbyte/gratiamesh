package evalrunner

import (
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
)

func extractQuery(inputJSON []byte) string {
	var m map[string]any
	if err := json.Unmarshal(inputJSON, &m); err != nil {
		return ""
	}
	if q, ok := m["query"].(string); ok {
		return q
	}
	return ""
}

func extractExpected(expectedJSON []byte) (answer, behavior string) {
	var m map[string]any
	if err := json.Unmarshal(expectedJSON, &m); err != nil {
		return "", ""
	}
	if a, ok := m["answer"].(string); ok {
		answer = a
	}
	if a, ok := m["expected_answer"].(string); ok && answer == "" {
		answer = a
	}
	if b, ok := m["expected_behavior"].(string); ok {
		behavior = b
	}
	return answer, behavior
}

func numericFromFloat(v float64) pgtype.Numeric {
	var n pgtype.Numeric
	_ = n.Scan(fmt.Sprintf("%.6f", v))
	return n
}

