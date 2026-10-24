package operator

import (
	"os"
	"strings"
)

// DeploymentMode describes how MCP runners are provisioned in this environment.
type DeploymentMode string

const (
	ModeNone       DeploymentMode = "none"
	ModeKubernetes DeploymentMode = "kubernetes"
	ModeDocker     DeploymentMode = "docker"
)

// DeploymentModeFromEnv reads GRATIA_SANDBOX_OPERATOR.
func DeploymentModeFromEnv() DeploymentMode {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("GRATIA_SANDBOX_OPERATOR"))) {
	case "k8s", "kubernetes":
		return ModeKubernetes
	case "docker":
		return ModeDocker
	default:
		return ModeNone
	}
}

// OperatorEnabled reports whether deploy/stop/logs are available (k8s or docker sidecar).
func OperatorEnabled() bool {
	return Default().Enabled()
}
