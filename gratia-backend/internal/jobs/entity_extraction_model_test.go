package jobs

import "testing"

func TestResolveEntityExtractionModel_nilQueries(t *testing.T) {
	got := resolveEntityExtractionModel(t.Context(), nil, "")
	if got != "" {
		t.Fatalf("got %q want empty string when unconfigured", got)
	}
}
