package grapheval

import "strings"

// Question is one mechanical graph-shape eval item (no LLM judge).
type Question struct {
	ID               string `json:"id"`
	Band             string `json:"band"` // lookup | short_hop | aggregation | unanswerable
	Question         string `json:"question"`
	ExpectNotModeled bool   `json:"expect_not_modeled"`
	ExpectContains   string `json:"expect_contains,omitempty"`
}

// Suite groups questions for a domain corpus.
type Suite struct {
	Name      string     `json:"name"`
	Questions []Question `json:"questions"`
}

// GradeAnswer applies mechanical grading (oracle-style).
func GradeAnswer(q Question, answer string) (ok bool, reason string) {
	a := strings.TrimSpace(answer)
	upper := strings.ToUpper(a)
	notModeled := strings.Contains(upper, "NOT_MODELED") ||
		strings.Contains(upper, "NOT MODELED") ||
		strings.Contains(upper, "NOT IN THE GRAPH") ||
		strings.Contains(upper, "NO ESTÁ MODELADO") ||
		strings.Contains(upper, "NOT_CERTIFIED") ||
		(strings.Contains(upper, "FOUND") && strings.Contains(upper, "FALSE"))

	if q.ExpectNotModeled {
		if notModeled {
			return true, "correct_refusal"
		}
		return false, "confabulation_or_missed_refusal"
	}
	if notModeled {
		return false, "false_refusal"
	}
	if q.ExpectContains != "" && !strings.Contains(strings.ToLower(a), strings.ToLower(q.ExpectContains)) {
		return false, "missing_expected_content"
	}
	if a == "" {
		return false, "empty_answer"
	}
	return true, "ok"
}
