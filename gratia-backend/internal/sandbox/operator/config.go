package operator

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// DeployConfig holds K8s deploy parameters parsed from sandboxes.config.
type DeployConfig struct {
	K8sName          string
	Replicas         int32
	Image            string
	CPURequest       string
	MemoryRequest    string
	CPULimit         string
	MemoryLimit      string
	SnapshotTTLSec   string
	NetworkPolicy    bool
	AllowEgressHTTPS bool
	ScriptPolicy     ScriptPolicy
	Egress           EgressMode
}

// ParseDeployConfig parses sandbox.config JSON and applies language-aware defaults.
func ParseDeployConfig(configJSON []byte, sandboxName, internalBaseURL, runtimeLanguage string) DeployConfig {
	runner := RunnerFor(runtimeLanguage)
	cfg := DeployConfig{
		Replicas:         1,
		Image:            runner.Image,
		CPURequest:       runner.CPURequest,
		MemoryRequest:    runner.MemoryRequest,
		CPULimit:         runner.CPULimit,
		MemoryLimit:      runner.MemoryLimit,
		SnapshotTTLSec:   "30",
		NetworkPolicy:    true,
		AllowEgressHTTPS: true, // missing egress field = web (compat with fetch_post demos)
		ScriptPolicy:     ScriptPolicyOpen,
		Egress:           EgressWeb,
	}
	var raw map[string]interface{}
	if len(configJSON) > 0 {
		_ = json.Unmarshal(configJSON, &raw)
	}
	if v, ok := raw["k8s_name"].(string); ok && strings.TrimSpace(v) != "" {
		cfg.K8sName = strings.TrimSpace(v)
	} else {
		cfg.K8sName = deriveK8sName(sandboxName, internalBaseURL)
	}
	if v, ok := raw["replicas"].(float64); ok && v >= 0 {
		cfg.Replicas = int32(v)
	}
	if v, ok := raw["image"].(string); ok && strings.TrimSpace(v) != "" {
		cfg.Image = strings.TrimSpace(v)
	}
	// Migrate previous Go default (compile-at-boot) to the prebuilt MCP image.
	if NormalizeLanguage(runtimeLanguage) == "go" && (cfg.Image == "golang:1.25-alpine" || cfg.Image == "golang:1.24-alpine") {
		cfg.Image = goMCPImage()
	}
	if res, ok := raw["resources"].(map[string]interface{}); ok {
		if req, ok := res["requests"].(map[string]interface{}); ok {
			if v, ok := req["cpu"].(string); ok && v != "" {
				cfg.CPURequest = v
			}
			if v, ok := req["memory"].(string); ok && v != "" {
				cfg.MemoryRequest = v
			}
		}
		if lim, ok := res["limits"].(map[string]interface{}); ok {
			if v, ok := lim["cpu"].(string); ok && v != "" {
				cfg.CPULimit = v
			}
			if v, ok := lim["memory"].(string); ok && v != "" {
				cfg.MemoryLimit = v
			}
		}
	}
	if v, ok := raw["snapshot_ttl_sec"].(string); ok && v != "" {
		cfg.SnapshotTTLSec = v
	} else if v, ok := raw["snapshot_ttl_sec"].(float64); ok && v > 0 {
		cfg.SnapshotTTLSec = fmt.Sprintf("%d", int(v))
	}
	if v, ok := raw["network_policy"].(bool); ok {
		cfg.NetworkPolicy = v
	}
	if v, ok := raw["script_policy"].(string); ok {
		cfg.ScriptPolicy = NormalizeScriptPolicy(v)
	}
	if v, ok := raw["egress"].(string); ok && strings.TrimSpace(v) != "" {
		cfg.Egress = NormalizeEgressMode(v)
		cfg.AllowEgressHTTPS = cfg.Egress == EgressWeb
	} else if v, ok := raw["egress_https"].(bool); ok {
		cfg.AllowEgressHTTPS = v
		if v {
			cfg.Egress = EgressWeb
		} else {
			cfg.Egress = EgressInternal
		}
	}
	return cfg
}

// ManagedRunnerHostPrefix is the Docker container / K8s workload name prefix for platform MCP runners.
const ManagedRunnerHostPrefix = "gratiamesh-mcp-"

// IsDockerManagedRunnerHost reports whether host is a Compose/Docker operator runner
// (http://gratiamesh-mcp-<sandbox>:8080/mcp). Used for SSRF allowlists and platform-key policy.
func IsDockerManagedRunnerHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" || !strings.HasPrefix(host, ManagedRunnerHostPrefix) {
		return false
	}
	rest := host[len(ManagedRunnerHostPrefix):]
	if rest == "" || len(rest) > 63 {
		return false
	}
	for _, r := range rest {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func deriveK8sName(sandboxName, internalBaseURL string) string {
	if internalBaseURL != "" {
		if u, err := url.Parse(internalBaseURL); err == nil {
			host := u.Hostname()
			if host != "" {
				if idx := strings.Index(host, "."); idx > 0 {
					return host[:idx]
				}
				return host
			}
		}
	}
	slug := strings.ReplaceAll(strings.TrimSpace(sandboxName), "_", "-")
	return "gratiamesh-mcp-" + slug
}

func InternalMCPURL(k8sName, namespace string) string {
	return "http://" + k8sName + "." + namespace + ".svc.cluster.local:8080/mcp"
}
