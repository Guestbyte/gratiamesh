package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gratia/internal/sandbox/operator"
)

func TestDeployStopLogsOperatorDisabled(t *testing.T) {
	require.False(t, operator.Default().Enabled(), "tests must run without GRATIA_SANDBOX_OPERATOR=k8s")

	id := uuid.New().String()
	cases := []struct {
		name string
		path string
		fn   http.HandlerFunc
	}{
		{"deploy", "/api/v1/sandboxes/" + id + "/deploy", DeploySandbox},
		{"stop", "/api/v1/sandboxes/" + id + "/stop", StopSandbox},
		{"restart", "/api/v1/sandboxes/" + id + "/restart", RestartSandbox},
		{"logs", "/api/v1/sandboxes/" + id + "/logs", SandboxLogs},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := chi.NewRouter()
			r.Post("/api/v1/sandboxes/{id}/deploy", DeploySandbox)
			r.Post("/api/v1/sandboxes/{id}/stop", StopSandbox)
			r.Post("/api/v1/sandboxes/{id}/restart", RestartSandbox)
			r.Get("/api/v1/sandboxes/{id}/logs", SandboxLogs)

			method := http.MethodPost
			if tc.name == "logs" {
				method = http.MethodGet
			}
			req := httptest.NewRequest(method, tc.path, nil)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			require.Equal(t, http.StatusNotImplemented, rec.Code)
			var body map[string]string
			require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
			require.Contains(t, body["error"], "disabled")
		})
	}
}

func TestDeploySandboxInvalidID(t *testing.T) {
	r := chi.NewRouter()
	r.Post("/api/v1/sandboxes/{id}/deploy", DeploySandbox)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sandboxes/not-a-uuid/deploy", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestValidateSandboxSourceCodeSizeLimit(t *testing.T) {
	ok := "def execute(input):\n  return input\n"
	require.NoError(t, validateSandboxSourceCode(ok, "python", operator.ScriptPolicyOpen))

	huge := strings.Repeat("x", maxSandboxCommandSourceBytes+1)
	err := validateSandboxSourceCode(huge, "python", operator.ScriptPolicyOpen)
	require.Error(t, err)
	require.Contains(t, err.Error(), "128KiB")
}

func TestValidateSandboxSourceCodePolicy(t *testing.T) {
	ok := "def execute(input):\n    return input\n"
	require.NoError(t, validateSandboxSourceCode(ok, "python", operator.ScriptPolicyStandard))
	bad := "def execute(input):\n    import subprocess\n    return input\n"
	err := validateSandboxSourceCode(bad, "python", operator.ScriptPolicyStandard)
	require.Error(t, err)
	require.Contains(t, err.Error(), "subprocess")
}
