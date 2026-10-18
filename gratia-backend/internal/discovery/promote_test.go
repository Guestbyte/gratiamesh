package discovery

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	"gratia/internal/db"
)

func TestUniqueDPName(t *testing.T) {
	id := uuid.MustParse("12345678-1234-1234-1234-123456789abc")
	n := uniqueDPName("Aboré", id)
	require.Contains(t, n, "12345678")
	require.Contains(t, n, "abor")
}

func TestStringField(t *testing.T) {
	m := map[string]any{"term": " miuka ", "n": 3}
	require.Equal(t, "miuka", stringField(m, "term"))
	require.Equal(t, "3", stringField(m, "n"))
	require.Equal(t, "", stringField(m, "missing"))
}

func TestGateOwnerFunction(t *testing.T) {
	require.Equal(t, "", gateOwnerFunction(pgtype.Text{Valid: false}))
	require.Equal(t, "data-team", gateOwnerFunction(pgtype.Text{String: "data-team", Valid: true}))
}

func TestPromoteFindingRelationshipNeedsKnowledge(t *testing.T) {
	// Without a knowledge row, promoteRelationship fails on GetKnowledgeByID.
	// Non-graph knowledge returns uuid.Nil (integration-covered).
	_, err := PromoteFinding(context.Background(), nil, db.GratiaDiscoveryFinding{
		FindingType: FindingRelationship,
		KnowledgeID: uuid.New(),
	}, uuid.NullUUID{})
	require.Error(t, err)
}

func TestFirstNonEmpty(t *testing.T) {
	require.Equal(t, "a", firstNonEmpty("", "  a ", "b"))
	require.Equal(t, "", firstNonEmpty("", "  "))
}

func TestPromoteFindingNoopAlreadyPromoted(t *testing.T) {
	// already-promoted findings return their target id without DB access.
	target := uuid.New()
	id, err := PromoteFinding(context.Background(), nil, db.GratiaDiscoveryFinding{
		PromotedTo: uuid.NullUUID{UUID: target, Valid: true},
	}, uuid.NullUUID{})
	require.NoError(t, err)
	require.Equal(t, target, id)
}
