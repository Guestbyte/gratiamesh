package operator

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// DeployConfig holds K8s deploy parameters parsed from sandboxes.config.
type DeployConfig struct {
	K8sName        string
	Replicas       int32
	Image          string
	CPURequest     string
	MemoryRequest  string
	CPULimit       string
	MemoryLimit    string
	SnapshotTTLSec string
}

// ParseDeployConfig parses sandbox.config JSON and applies language-aware defaults.
func ParseDeployConfig(configJSON []byte, sandboxName, internalBaseURL, runtimeLanguage string) DeployConfig {
	runner := RunnerFor(runtimeLanguage)
	cfg := DeployConfig{
		Replicas:       1,
		Image:          runner.Image,
		CPURequest:     runner.CPURequest,
		MemoryRequest:  runner.MemoryRequest,
		CPULimit:       runner.CPULimit,
		MemoryLimit:    runner.MemoryLimit,
		SnapshotTTLSec: "30",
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
	return cfg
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
