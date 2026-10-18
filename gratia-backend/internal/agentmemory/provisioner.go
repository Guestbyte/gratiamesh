package agentmemory

import (
	"context"
	"os"
	"strings"
)

// ProvisionMode selects how Gratia provisions ai-memory (shared memories).
const (
	ProvisionHTTPAdmin = "http_admin"
	ProvisionDockerCLI = "docker_cli"
	ProvisionAuto      = "auto"
)

// Provisioner performs idempotent ai-memory admin operations for sync jobs.
type Provisioner interface {
	EnsureMemoryProject(ctx context.Context, workspace, project string) error
	EnsureAgentCredential(ctx context.Context, principal string) (apiKey string, err error)
	GrantProject(ctx context.Context, principal, workspace, project, level string) error
}

// ResolveProvisionMode picks http_admin vs docker_cli from config and env.
func ResolveProvisionMode(cfg RuntimeConfig) string {
	mode := strings.TrimSpace(cfg.ProvisionMode)
	if mode == "" {
		mode = strings.TrimSpace(os.Getenv("GRATIA_MEMORY_PROVISION_MODE"))
	}
	switch strings.ToLower(mode) {
	case ProvisionDockerCLI:
		return ProvisionDockerCLI
	case ProvisionHTTPAdmin:
		return ProvisionHTTPAdmin
	case "", ProvisionAuto:
		if strings.TrimSpace(cfg.DockerContainer) != "" && strings.TrimSpace(cfg.BackendURL) == "" {
			return ProvisionDockerCLI
		}
		return ProvisionHTTPAdmin
	default:
		return ProvisionHTTPAdmin
	}
}

// NewProvisioner builds the admin backend for the current runtime config.
func NewProvisioner(cfg RuntimeConfig) (Provisioner, error) {
	switch ResolveProvisionMode(cfg) {
	case ProvisionDockerCLI:
		return dockerProvisioner{container: cfg.DockerContainer}, nil
	default:
		token, err := RootToken(cfg)
		if err != nil {
			return nil, err
		}
		base := strings.TrimRight(strings.TrimSpace(cfg.BackendURL), "/")
		if base == "" {
			base = DefaultBackendURL()
		}
		return &httpProvisioner{baseURL: base, rootToken: token}, nil
	}
}

type dockerProvisioner struct {
	container string
}

func (d dockerProvisioner) EnsureMemoryProject(ctx context.Context, workspace, project string) error {
	return ensureMemoryProject(ctx, d.container, workspace, project)
}

func (d dockerProvisioner) EnsureAgentCredential(ctx context.Context, principal string) (string, error) {
	return ensureAgentCredential(ctx, d.container, principal)
}

func (d dockerProvisioner) GrantProject(ctx context.Context, principal, workspace, project, level string) error {
	return grantProject(ctx, d.container, principal, workspace, project, level)
}
