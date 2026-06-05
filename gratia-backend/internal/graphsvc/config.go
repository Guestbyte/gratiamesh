package graphsvc

import (
	"encoding/json"
	"strings"
)

const defaultMaxTraversalDepth = 5

// Config holds parsed graph_config JSONB.
type Config struct {
	AllowedRelTypes     []string `json:"allowed_rel_types"`
	MaxTraversalDepth   int      `json:"max_traversal_depth"`
	SchemaHint          string   `json:"schema_hint"`
	PreInjectEnabled    bool     `json:"pre_inject_enabled"`
}

// ParseConfig unmarshals graph_config bytes.
func ParseConfig(raw []byte) Config {
	cfg := Config{MaxTraversalDepth: defaultMaxTraversalDepth}
	if len(raw) == 0 {
		return cfg
	}
	_ = json.Unmarshal(raw, &cfg)
	if cfg.MaxTraversalDepth <= 0 {
		cfg.MaxTraversalDepth = defaultMaxTraversalDepth
	}
	return cfg
}

// RelTypeAllowed returns true if relType is permitted.
func (c Config) RelTypeAllowed(relType string) bool {
	if len(c.AllowedRelTypes) == 0 {
		return true
	}
	rt := strings.TrimSpace(relType)
	for _, a := range c.AllowedRelTypes {
		if strings.EqualFold(strings.TrimSpace(a), rt) {
			return true
		}
	}
	return false
}
