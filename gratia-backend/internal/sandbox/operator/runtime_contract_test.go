package operator

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateSandboxConfigDockerRejectsReplicas(t *testing.T) {
	raw := []byte(`{"replicas": 3}`)
	_, err := ValidateSandboxConfig(ModeDocker, SandboxConfigValidation{
		ConfigJSON:      raw,
		RuntimeLanguage: "python",
		SandboxName:     "demo",
	})
	require.Error(t, err)
	ce, ok := err.(*ConfigValidationError)
	require.True(t, ok)
	require.Equal(t, "replicas", ce.Field)
}

func TestValidateSandboxConfigDockerRejectsAutoscaling(t *testing.T) {
	raw := []byte(`{"autoscaling": {"enabled": true}, "replicas": 1}`)
	_, err := ValidateSandboxConfig(ModeDocker, SandboxConfigValidation{
		ConfigJSON:      raw,
		RuntimeLanguage: "python",
		SandboxName:     "demo",
	})
	require.Error(t, err)
}

func TestValidateSandboxConfigDockerAllowsLimits(t *testing.T) {
	raw := []byte(`{
		"replicas": 1,
		"egress": "internal",
		"script_policy": "standard",
		"resources": {"limits": {"cpu": "500m", "memory": "256Mi"}}
	}`)
	out, err := ValidateSandboxConfig(ModeDocker, SandboxConfigValidation{
		ConfigJSON:      raw,
		RuntimeLanguage: "python",
		SandboxName:     "demo",
	})
	require.NoError(t, err)
	var m map[string]interface{}
	require.NoError(t, json.Unmarshal(out, &m))
	require.Equal(t, float64(1), m["replicas"])
}
