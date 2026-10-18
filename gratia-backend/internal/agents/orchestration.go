package agents

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

const (
	TypeLeaf       = "leaf"
	TypeChain      = "chain"
	TypeSupervisor = "supervisor"
	TypeExternal   = "external"
)

// OrchestrationConfig holds topology for chain/supervisor agents.
type OrchestrationConfig struct {
	Children []uuid.UUID `json:"children,omitempty"`
	Steps    []uuid.UUID `json:"steps,omitempty"`
}

// NormalizeAgentType maps legacy UI values to the canonical orchestration mode.
func NormalizeAgentType(raw string) string {
	switch strings.TrimSpace(raw) {
	case "", TypeLeaf, "simple_chat", "rag", "agent":
		return TypeLeaf
	case TypeChain:
		return TypeChain
	case TypeSupervisor:
		return TypeSupervisor
	case TypeExternal, "external_agent":
		return TypeExternal
	default:
		return strings.TrimSpace(raw)
	}
}

// ValidateAgentType returns an error when the type is not allowed after normalization.
func ValidateAgentType(raw string) (string, error) {
	t := NormalizeAgentType(raw)
	switch t {
	case TypeLeaf, TypeChain, TypeSupervisor, TypeExternal:
		return t, nil
	default:
		return "", fmt.Errorf("agent_type must be one of: leaf, chain, supervisor, external")
	}
}

// ParseOrchestrationConfig decodes the JSONB column; invalid JSON yields empty config.
func ParseOrchestrationConfig(raw []byte) OrchestrationConfig {
	if len(raw) == 0 {
		return OrchestrationConfig{}
	}
	var cfg OrchestrationConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return OrchestrationConfig{}
	}
	return cfg
}

// MarshalOrchestrationConfig encodes topology for persistence.
func MarshalOrchestrationConfig(cfg OrchestrationConfig) ([]byte, error) {
	if len(cfg.Children) == 0 && len(cfg.Steps) == 0 {
		return []byte("{}"), nil
	}
	return json.Marshal(cfg)
}

// DelegateAgentIDs returns the child agent IDs that may be invoked for this mode.
func DelegateAgentIDs(mode string, cfg OrchestrationConfig) []uuid.UUID {
	switch NormalizeAgentType(mode) {
	case TypeSupervisor:
		return cfg.Children
	case TypeChain:
		return cfg.Steps
	default:
		return nil
	}
}
