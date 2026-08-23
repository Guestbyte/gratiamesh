package handlers

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateFindingStatusTransition(t *testing.T) {
	require.NoError(t, validateFindingStatusTransition("suggested", "validated"))
	require.NoError(t, validateFindingStatusTransition("suggested", "rejected"))
	require.NoError(t, validateFindingStatusTransition("validated", "in_review"))
	require.Error(t, validateFindingStatusTransition("validated", "rejected"))
	require.Error(t, validateFindingStatusTransition("suggested", "bogus"))
}
