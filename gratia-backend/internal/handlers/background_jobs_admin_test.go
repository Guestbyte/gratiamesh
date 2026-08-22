package handlers

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"gratia/internal/httpx"

	"github.com/stretchr/testify/require"
)

func TestAdminListPagination(t *testing.T) {
	r := httptest.NewRequest("GET", "/?limit=200&offset=10", nil)
	limit, offset := httpx.ParsePagination(r, 50, 200)
	require.Equal(t, 200, limit)
	require.Equal(t, 10, offset)

	r2 := httptest.NewRequest("GET", "/", nil)
	limit2, offset2 := httpx.ParsePagination(r2, 50, 200)
	require.Equal(t, 50, limit2)
	require.Equal(t, 0, offset2)

	r3 := httptest.NewRequest("GET", "/?limit=9999", nil)
	limit3, _ := httpx.ParsePagination(r3, 50, 200)
	require.Equal(t, 50, limit3)
}

func TestParseBackgroundJobID(t *testing.T) {
	id, err := parseBackgroundJobID("42")
	require.NoError(t, err)
	require.Equal(t, int64(42), id)
	_, err = parseBackgroundJobID("abc")
	require.Error(t, err)
}

func TestBackgroundJobsListResponseJSON(t *testing.T) {
	b, err := json.Marshal(BackgroundJobsSummaryResponse{
		Pending: 1, Running: 2, Failed: 3, Completed: 4, Total: 10,
	})
	require.NoError(t, err)
	require.Contains(t, string(b), `"failed":3`)
}
