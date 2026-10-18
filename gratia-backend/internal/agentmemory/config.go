package agentmemory

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// RuntimeConfig is stored in gratia.app_settings.memory_config.
type RuntimeConfig struct {
	Enabled         bool   `json:"enabled"`
	BackendURL      string `json:"backend_url"`
	HasRootToken    bool   `json:"has_root_token"`
	RootTokenEnc    string `json:"root_token_enc,omitempty"`
	DockerContainer string `json:"docker_container,omitempty"`
	// ProvisionMode: http_admin (default), docker_cli, or auto.
	ProvisionMode string `json:"provision_mode,omitempty"`
}

func ParseRuntimeConfig(raw []byte) (RuntimeConfig, error) {
	cfg := RuntimeConfig{}
	if len(raw) == 0 {
		return cfg, nil
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("decode memory_config: %w", err)
	}
	return cfg, nil
}

func DefaultBackendURL() string {
	if u := strings.TrimSpace(os.Getenv("GRATIA_AI_MEMORY_URL")); u != "" {
		return strings.TrimRight(u, "/")
	}
	return "http://127.0.0.1:49374"
}

func MCPURL(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = DefaultBackendURL()
	}
	if strings.HasSuffix(base, "/mcp") {
		return base
	}
	return base + "/mcp"
}
