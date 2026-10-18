package agentmemory

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestWriteBudgetPerRun(t *testing.T) {
	ctx := WithWriteBudget(context.Background())
	id := uuid.New()
	slug := "team"

	require.NoError(t, consumeWriteBudget(ctx, id, slug, 2))
	require.NoError(t, consumeWriteBudget(ctx, id, slug, 2))
	err := consumeWriteBudget(ctx, id, slug, 2)
	require.Error(t, err)
	require.Contains(t, err.Error(), "write budget exhausted")

	ctx0 := WithWriteBudget(context.Background())
	err = consumeWriteBudget(ctx0, id, "x", 0)
	require.Error(t, err)
	require.Contains(t, err.Error(), "budget per run is 0")
}
