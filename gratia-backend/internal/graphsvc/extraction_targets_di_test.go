package graphsvc

import (
	"context"
	"testing"

	"gratia/internal/db"
	"gratia/internal/slugutil"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
)

func TestGraphExtractionTargets_EmbeddedDI(t *testing.T) {
	_, q := testGraphPool(t)
	ctx := context.Background()
	name := "di-targets-" + uuid.NewString()[:8]
	k, err := q.CreateKnowledgeCollection(ctx, db.CreateKnowledgeCollectionParams{
		Name: name, Slug: slugutil.FromName(name, "knowledge"), SourceType: "files", ExtractionMode: "inherit",
		DiEnabled: pgtype.Bool{Bool: true, Valid: true},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = q.DeleteKnowledge(ctx, k.ID) })

	got, err := GraphExtractionTargets(ctx, q, k.ID)
	require.NoError(t, err)
	require.Empty(t, got, "DI on but LLM not probed: paused, no self target")

	_, err = q.UpdateKnowledgeDIProbed(ctx, db.UpdateKnowledgeDIProbedParams{ID: k.ID, DiLLMProbed: true})
	require.NoError(t, err)
	got, err = GraphExtractionTargets(ctx, q, k.ID)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{k.ID}, got)
}
