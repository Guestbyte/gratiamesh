package discovery

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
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
