package operator

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
)

// Operator manages MCP runner sandboxes in the runtime environment.
type Operator interface {
	Enabled() bool
	Deploy(ctx context.Context, in DeployInput) (DeployResult, error)
	Stop(ctx context.Context, k8sName string) error
	Restart(ctx context.Context, k8sName string) error
	Logs(ctx context.Context, k8sName string, tail int64) (string, error)
	RuntimeStats(ctx context.Context, k8sName string) (RuntimeStats, error)
}

// DeployInput describes a sandbox deployment request.
type DeployInput struct {
	SandboxName       string
	K8sName           string
	Replicas          int32
	Image             string
	CPURequest        string
	MemoryRequest     string
	CPULimit          string
	MemoryLimit       string
	SnapshotURL       string
	PublishKey        string
	SnapshotTTLSec    string
	SeedJSON          []byte
}

// DeployResult is returned after a successful deploy.
type DeployResult struct {
	K8sName        string `json:"k8sName"`
	InternalMCPURL string `json:"internalMCPURL"`
	ConfigMapName  string `json:"configMapName"`
	DeploymentName string `json:"deploymentName"`
	ServiceName    string `json:"serviceName"`
}

var defaultOperator Operator = &noopOperator{}

func init() {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("GRATIA_SANDBOX_OPERATOR")))
	if mode == "k8s" {
		op, err := newK8sOperatorFromEnv()
		if err != nil {
			log.Printf("[sandbox/operator] k8s init failed: %v (operator disabled)", err)
		} else {
			defaultOperator = op
		}
	}
}

// Default returns the process-wide sandbox operator.
func Default() Operator {
	return defaultOperator
}

type noopOperator struct{}

func (noopOperator) Enabled() bool { return false }

func (noopOperator) Deploy(context.Context, DeployInput) (DeployResult, error) {
	return DeployResult{}, fmt.Errorf("sandbox operator disabled (set GRATIA_SANDBOX_OPERATOR=k8s)")
}

func (noopOperator) Stop(context.Context, string) error {
	return fmt.Errorf("sandbox operator disabled")
}

func (noopOperator) Restart(context.Context, string) error {
	return fmt.Errorf("sandbox operator disabled")
}

func (noopOperator) Logs(context.Context, string, int64) (string, error) {
	return "", fmt.Errorf("sandbox operator disabled")
}

func (noopOperator) RuntimeStats(context.Context, string) (RuntimeStats, error) {
	return RuntimeStats{}, nil
}
