package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetSandboxesRuntime(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/sandboxes/runtime", nil)
	rec := httptest.NewRecorder()
	GetSandboxesRuntime(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var body map[string]interface{}
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
	require.Contains(t, body, "mode")
	require.Contains(t, body, "controls")
}
