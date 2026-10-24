package operator

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ControlState describes how a sandbox admin field behaves in the UI.
type ControlState string

const (
	ControlEditable ControlState = "editable"
	ControlHidden   ControlState = "hidden"
	ControlReadonly ControlState = "readonly"
	ControlFixed    ControlState = "fixed"
)

// RuntimeControls is returned to the Console for conditional sandboxes UI.
type RuntimeControls struct {
	RuntimeLanguage ControlState           `json:"runtimeLanguage"`
	ScriptPolicy    ControlState           `json:"scriptPolicy"`
	Commands        ControlState           `json:"commands"`
	Publish         ControlState           `json:"publish"`
	Egress          *EgressControl         `json:"egress,omitempty"`
	Replicas        *FixedIntControl       `json:"replicas,omitempty"`
	RemoteURL       ControlState           `json:"remoteUrl"`
	K8sName         ControlState           `json:"k8sName"`
	Image           ControlState           `json:"image"`
	NetworkPolicy   ControlState           `json:"networkPolicy"`
	CPURequest      ControlState           `json:"cpuRequest"`
	MemoryRequest   ControlState           `json:"memoryRequest"`
	CPULimit        ControlState           `json:"cpuLimit"`
	MemoryLimit     ControlState           `json:"memoryLimit"`
	Autoscale       ControlState           `json:"autoscale"`
	SnapshotTTL     ControlState           `json:"snapshotTtl"`
	Logs            ControlState           `json:"logs"`
	RuntimeStats    ControlState           `json:"runtimeStats"`
	Deploy          ControlState           `json:"deploy"`
	Stop            ControlState           `json:"stop"`
	Restart         ControlState           `json:"restart"`
}

type EgressControl struct {
	State       ControlState `json:"state"`
	Modes       []string     `json:"modes,omitempty"`
	Enforcement string       `json:"enforcement,omitempty"`
}

type FixedIntControl struct {
	State ControlState `json:"state"`
	Value int          `json:"value"`
}

// RuntimeContract is the GET /api/v1/sandboxes/runtime payload.
type RuntimeContract struct {
	Mode     DeploymentMode  `json:"mode"`
	Enabled  bool            `json:"enabled"`
	Controls RuntimeControls `json:"controls"`
}

// RuntimeContractForMode builds the admin UI contract for the active deployment mode.
func RuntimeContractForMode(mode DeploymentMode) RuntimeContract {
	switch mode {
	case ModeDocker:
		return RuntimeContract{
			Mode:    ModeDocker,
			Enabled: true,
			Controls: RuntimeControls{
				RuntimeLanguage: ControlEditable,
				ScriptPolicy:    ControlEditable,
				Commands:        ControlEditable,
				Publish:         ControlEditable,
				Egress: &EgressControl{
					State:       ControlEditable,
					Modes:       []string{"internal", "web"},
					Enforcement: "docker-network",
				},
				Replicas:      &FixedIntControl{State: ControlFixed, Value: 1},
				RemoteURL:     ControlHidden,
				K8sName:       ControlReadonly,
				Image:         ControlHidden,
				NetworkPolicy: ControlHidden,
				CPURequest:    ControlHidden,
				MemoryRequest: ControlHidden,
				CPULimit:      ControlEditable,
				MemoryLimit:   ControlEditable,
				Autoscale:     ControlHidden,
				SnapshotTTL:   ControlEditable,
				Logs:          ControlEditable,
				RuntimeStats:  ControlEditable,
				Deploy:        ControlEditable,
				Stop:          ControlEditable,
				Restart:       ControlEditable,
			},
		}
	case ModeKubernetes:
		return RuntimeContract{
			Mode:    ModeKubernetes,
			Enabled: true,
			Controls: RuntimeControls{
				RuntimeLanguage: ControlEditable,
				ScriptPolicy:    ControlEditable,
				Commands:        ControlEditable,
				Publish:         ControlEditable,
				Egress: &EgressControl{
					State:       ControlEditable,
					Modes:       []string{"internal", "web"},
					Enforcement: "network-policy",
				},
				RemoteURL:     ControlEditable,
				K8sName:       ControlEditable,
				Image:         ControlEditable,
				NetworkPolicy: ControlEditable,
				CPURequest:    ControlEditable,
				MemoryRequest: ControlEditable,
				CPULimit:      ControlEditable,
				MemoryLimit:   ControlEditable,
				Autoscale:     ControlEditable,
				SnapshotTTL:   ControlEditable,
				Logs:          ControlEditable,
				RuntimeStats:  ControlEditable,
				Deploy:        ControlEditable,
				Stop:          ControlEditable,
				Restart:       ControlEditable,
			},
		}
	default:
		return RuntimeContract{
			Mode:    ModeNone,
			Enabled: false,
			Controls: RuntimeControls{
				RuntimeLanguage: ControlEditable,
				ScriptPolicy:    ControlEditable,
				Commands:        ControlEditable,
				Publish:         ControlEditable,
				RemoteURL:       ControlEditable,
				Logs:            ControlHidden,
				RuntimeStats:    ControlHidden,
				Deploy:          ControlHidden,
				Stop:            ControlHidden,
				Restart:         ControlHidden,
			},
		}
	}
}

// SandboxConfigValidation carries parsed config for create/update/deploy.
type SandboxConfigValidation struct {
	ConfigJSON       []byte
	InternalBaseURL  string
	RuntimeLanguage  string
	SandboxName      string
	AllowRemoteURL   bool
	SkipReplicaCheck bool // stop endpoint may set replicas=0 in config server-side
}

// ConfigValidationError names a disallowed field for HTTP 400 responses.
type ConfigValidationError struct {
	Field   string
	Message string
}

func (e *ConfigValidationError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("field %q is not allowed in this deployment mode", e.Field)
}

// ValidateSandboxConfig enforces mode-specific sandbox config rules.
func ValidateSandboxConfig(mode DeploymentMode, in SandboxConfigValidation) ([]byte, error) {
	raw := in.ConfigJSON
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	var m map[string]interface{}
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, &ConfigValidationError{Field: "config", Message: "invalid config json"}
	}
	if m == nil {
		m = map[string]interface{}{}
	}

	switch mode {
	case ModeDocker:
		if err := validateDockerConfig(m, in); err != nil {
			return nil, err
		}
		normalizeDockerConfig(m)
	case ModeNone:
		// Remote URL path only; no deploy-time k8s enforcement at save time.
	default:
		// kubernetes: accept current shape
	}

	out, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func validateDockerConfig(m map[string]interface{}, in SandboxConfigValidation) error {
	if _, ok := m["network_policy"]; ok {
		return &ConfigValidationError{Field: "network_policy"}
	}
	if _, ok := m["image"]; ok {
		want := RunnerFor(in.RuntimeLanguage).Image
		if img, ok := m["image"].(string); ok && strings.TrimSpace(img) != "" && strings.TrimSpace(img) != want {
			return &ConfigValidationError{Field: "image"}
		}
	}
	if as, ok := m["autoscaling"]; ok && as != nil {
		return &ConfigValidationError{Field: "autoscaling"}
	}
	if res, ok := m["resources"].(map[string]interface{}); ok {
		if req, ok := res["requests"].(map[string]interface{}); ok && len(req) > 0 {
			return &ConfigValidationError{Field: "resources.requests"}
		}
	}
	if url := strings.TrimSpace(in.InternalBaseURL); url != "" && !in.AllowRemoteURL {
		return &ConfigValidationError{Field: "internal_base_url"}
	}
	derived := ParseDeployConfig(mustJSON(m), in.SandboxName, "", in.RuntimeLanguage).K8sName
	if v, ok := m["k8s_name"].(string); ok && strings.TrimSpace(v) != "" && strings.TrimSpace(v) != derived {
		return &ConfigValidationError{Field: "k8s_name"}
	}
	if !in.SkipReplicaCheck {
		if v, ok := m["replicas"].(float64); ok {
			if int(v) != 1 {
				return &ConfigValidationError{Field: "replicas"}
			}
		}
	}
	return nil
}

func normalizeDockerConfig(m map[string]interface{}) {
	delete(m, "network_policy")
	delete(m, "image")
	delete(m, "autoscaling")
	if res, ok := m["resources"].(map[string]interface{}); ok {
		delete(res, "requests")
		if len(res) == 0 {
			delete(m, "resources")
		}
	}
	if _, ok := m["replicas"]; !ok {
		m["replicas"] = float64(1)
	}
}

func mustJSON(m map[string]interface{}) []byte {
	b, _ := json.Marshal(m)
	return b
}

// ManagedDeployMCPURL returns the MCP URL written by a managed operator deploy.
func ManagedDeployMCPURL(mode DeploymentMode, k8sName string, namespace string) string {
	switch mode {
	case ModeDocker:
		return DockerMCPURL(k8sName)
	default:
		return InternalMCPURL(k8sName, namespace)
	}
}
