package retrieval

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestRunEvalHarness_precisionAtK(t *testing.T) {
	cases := []EvalCase{
		{Query: "alice", ExpectedIDs: []string{"doc-a"}},
		{Query: "bob", ExpectedIDs: []string{"doc-b"}},
		{Query: "missing", ExpectedIDs: []string{"doc-z"}},
	}
	retrieve := func(_ context.Context, query string) ([]*schema.Document, error) {
		switch query {
		case "alice":
			return []*schema.Document{{ID: "doc-a"}, {ID: "noise"}}, nil
		case "bob":
			return []*schema.Document{{ID: "doc-b"}}, nil
		default:
			return []*schema.Document{{ID: "other"}}, nil
		}
	}
	avg, results, err := RunEvalHarness(context.Background(), retrieve, cases, 1)
	if err != nil {
		t.Fatalf("RunEvalHarness: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("results len=%d", len(results))
	}
	// 2/3 queries hit at k=1
	if avg < 0.66 || avg > 0.67 {
		t.Fatalf("avg precision@1 = %v want ~0.667", avg)
	}
	if !MeetsPrecisionThreshold(avg, 0.6) {
		t.Fatal("expected threshold 0.6 met")
	}
}
