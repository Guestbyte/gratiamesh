package retrieval

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/schema"
)

// EvalCase is one query with expected relevant document IDs.
type EvalCase struct {
	Query       string
	ExpectedIDs []string
}

// EvalResult summarizes one case outcome.
type EvalResult struct {
	Query      string
	PrecisionK float64
	Hit        bool
}

// RunEvalHarness runs precision@k over cases using the supplied retriever.
func RunEvalHarness(
	ctx context.Context,
	retrieve func(context.Context, string) ([]*schema.Document, error),
	cases []EvalCase,
	k int,
) (avg float64, results []EvalResult, err error) {
	if k <= 0 {
		k = 3
	}
	if len(cases) == 0 {
		return 0, nil, fmt.Errorf("eval harness: no cases")
	}
	results = make([]EvalResult, 0, len(cases))
	var sum float64
	for _, c := range cases {
		docs, rerr := retrieve(ctx, c.Query)
		if rerr != nil {
			return 0, results, fmt.Errorf("eval query %q: %w", c.Query, rerr)
		}
		expected := make(map[string]struct{}, len(c.ExpectedIDs))
		for _, id := range c.ExpectedIDs {
			expected[id] = struct{}{}
		}
		p := PrecisionAtK(docs, expected, k)
		hit := p > 0
		results = append(results, EvalResult{
			Query:      c.Query,
			PrecisionK: p,
			Hit:        hit,
		})
		sum += p
	}
	return sum / float64(len(cases)), results, nil
}

// MeetsPrecisionThreshold returns true when avg precision meets minAvg.
func MeetsPrecisionThreshold(avg, minAvg float64) bool {
	return avg >= minAvg
}
