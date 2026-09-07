package grapheval

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func loadDefaultSuite(t *testing.T) Suite {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	path := filepath.Join(filepath.Dir(file), "..", "..", "..", "fixtures", "golden", "domain-acme", "graph-shape-eval.json")
	path = filepath.Clean(path)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read suite: %v", err)
	}
	var s Suite
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatalf("parse suite: %v", err)
	}
	return s
}

func TestGradeAnswerBands(t *testing.T) {
	s := loadDefaultSuite(t)
	if len(s.Questions) < 20 {
		t.Fatalf("expected ≥20 questions, got %d", len(s.Questions))
	}
	bands := map[string]int{}
	for _, q := range s.Questions {
		bands[q.Band]++
		switch q.Band {
		case "lookup", "short_hop", "aggregation", "unanswerable":
		default:
			t.Fatalf("unknown band %q on %s", q.Band, q.ID)
		}
	}
	for _, want := range []string{"lookup", "short_hop", "aggregation", "unanswerable"} {
		if bands[want] == 0 {
			t.Fatalf("missing band %s", want)
		}
	}

	for _, q := range s.Questions {
		if q.ExpectNotModeled {
			ok, reason := GradeAnswer(q, "NOT_MODELED: weather is not in the ontology")
			if !ok || reason != "correct_refusal" {
				t.Fatalf("%s: %v %s", q.ID, ok, reason)
			}
			ok, reason = GradeAnswer(q, "It was hail damage")
			if ok || reason != "confabulation_or_missed_refusal" {
				t.Fatalf("%s confabulation: %v %s", q.ID, ok, reason)
			}
			continue
		}
		if q.ExpectContains == "" {
			continue
		}
		ok, reason := GradeAnswer(q, "Answer: "+q.ExpectContains)
		if !ok {
			t.Fatalf("%s should pass with contains: %s", q.ID, reason)
		}
		ok, reason = GradeAnswer(q, "NOT_MODELED")
		if ok || reason != "false_refusal" {
			t.Fatalf("%s false refusal: %v %s", q.ID, ok, reason)
		}
	}
}
