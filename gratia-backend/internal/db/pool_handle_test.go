package db

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPoolHandle_UnavailableWhenPoolNil(t *testing.T) {
	prev := Pool
	Pool = nil
	t.Cleanup(func() { Pool = prev })

	h := PoolHandle()
	_, err := h.Exec(context.Background(), "SELECT 1")
	require.ErrorIs(t, err, ErrUnavailable)

	_, err = h.Query(context.Background(), "SELECT 1")
	require.ErrorIs(t, err, ErrUnavailable)

	err = h.QueryRow(context.Background(), "SELECT 1").Scan(new(int))
	require.ErrorIs(t, err, ErrUnavailable)

	require.False(t, Available(context.Background()))
}
