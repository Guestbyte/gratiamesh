package graphsvc

import (
	"encoding/json"
	"strings"
)

const defaultMaxTraversalDepth = 5

// Config holds parsed graph_config JSONB.
//
// The Fase 4 extraction knobs (PromptTemplate, AllowedEntityTypes, etc.)
// live alongside the Fase 1 mutator knobs (AllowedRelTypes,
// MaxTraversalDepth). Defaults are applied in ParseConfig so callers
// always see a usable Config.
type Config struct {
	// Fase 1 mutator knobs.
	AllowedRelTypes   []string `json:"allowed_rel_types"`
	MaxTraversalDepth int      `json:"max_traversal_depth"`
	SchemaHint        string   `json:"schema_hint"`
	PreInjectEnabled  bool     `json:"pre_inject_enabled"`

	// Fase 4 extraction knobs (T4.2 / T4.4). Empty defaults are
	// intentional: when an admin does not set them, the worker uses
	// the defaults baked into textgraphsvc / app_settings.
	PromptTemplate         string   `json:"extraction_prompt_template"`
	AllowedEntityTypes     []string `json:"allowed_entity_types"`
	ExtractionLLMID        string   `json:"extraction_llm_id,omitempty"`
	ExtractionMaxEntities  int      `json:"extraction_max_entities_per_chunk"`
	ExtractionMaxRels      int      `json:"extraction_max_relationships_per_chunk"`
	EntityEmbeddingEnabled bool     `json:"entity_embedding_enabled"`
	// RequireShapedTypes forces admins to set allowed_entity_types (and
	// preferably allowed_rel_types) before extraction — keeps the graph
	// shaped for agent tools instead of open reification.
	RequireShapedTypes bool `json:"require_shaped_types"`
}

// ParseConfig unmarshals graph_config bytes. Defaults are applied so
// callers can rely on ExtractionMaxEntities being at least 1.
func ParseConfig(raw []byte) Config {
	cfg := Config{
		MaxTraversalDepth:      defaultMaxTraversalDepth,
		ExtractionMaxEntities:  30,
		ExtractionMaxRels:      50,
		EntityEmbeddingEnabled: true,
	}
	if len(raw) == 0 {
		return cfg
	}
	_ = json.Unmarshal(raw, &cfg)
	if cfg.MaxTraversalDepth <= 0 {
		cfg.MaxTraversalDepth = defaultMaxTraversalDepth
	}
	if cfg.ExtractionMaxEntities <= 0 {
		cfg.ExtractionMaxEntities = 30
	}
	if cfg.ExtractionMaxRels <= 0 {
		cfg.ExtractionMaxRels = 50
	}
	return cfg
}

// RelTypeAllowed returns true if relType is in the allowlist. Returns
// true (allow all) when the list is empty so admins can leave the
// graph open if they want.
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

// RequireShapedExtraction reports whether extraction must declare an
// entity-type vocabulary (anti-normalized / anti-flat extraction).
func (c Config) RequireShapedExtraction() bool {
	return c.RequireShapedTypes
}

// EntityTypeAllowed returns true if label is in AllowedEntityTypes.
// Empty allowlist means all labels are accepted (legacy open graphs).
func (c Config) EntityTypeAllowed(label string) bool {
	if len(c.AllowedEntityTypes) == 0 {
		return true
	}
	lb := strings.TrimSpace(label)
	for _, a := range c.AllowedEntityTypes {
		if strings.EqualFold(strings.TrimSpace(a), lb) {
			return true
		}
	}
	return false
}
