package jobs

import (
	"testing"

	"gratia/internal/textgraphsvc"
)

func TestResolveEntityExtractionModel_nilQueries(t *testing.T) {
	got := resolveEntityExtractionModel(t.Context(), nil, "")
	if got != textgraphsvc.DefaultEntityExtractionModel {
		t.Fatalf("got %q want %q", got, textgraphsvc.DefaultEntityExtractionModel)
	}
}
