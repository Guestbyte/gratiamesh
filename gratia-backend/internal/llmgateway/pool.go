package llmgateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/llmutil"

	"github.com/google/uuid"
)

const (
	PoolStrategyPriority = "priority"
	PoolStrategyWeighted = "weighted"
	PoolStrategyFastest  = "fastest"
	PoolStrategyCost     = "cost"
	PoolStrategyAuto     = "auto"

	DefaultPoolMaxAttempts       = 3
	DefaultPoolAttemptTimeoutMs  = 45000
	DefaultPoolTotalTimeoutMs    = 120000
	DefaultPoolSelectorTimeoutMs = 800
	MaxPoolMemberDescriptionLen  = 200
)

var (
	ErrPoolNoHealthyMembers = errors.New("no healthy models available in pool")
	ErrPoolUnsupportedUse   = errors.New("model pools are only supported for chat completions")
)

// PoolMember is one candidate entry inside a Model Pool.
// The same LLMID may appear multiple times ONLY with distinct ReasoningEffort.
type PoolMember struct {
	LLMID           string `json:"llm_id,omitempty"`
	LLM             string `json:"llm,omitempty"`
	Enabled         bool   `json:"enabled"`
	Weight          int    `json:"weight,omitempty"`
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
	Description     string `json:"description,omitempty"`
}

// PoolRouteConfig is stored under gratia.llms.extra.gm.route.
type PoolRouteConfig struct {
	Description         string       `json:"description,omitempty"`
	Strategy            string       `json:"strategy"`
	MaxAttempts         int          `json:"max_attempts,omitempty"`
	AttemptTimeoutMs    int          `json:"attempt_timeout_ms,omitempty"`
	TotalTimeoutMs      int          `json:"total_timeout_ms,omitempty"`
	RequireCapabilities []string     `json:"require_capabilities,omitempty"`
	AllowedRegions      []string     `json:"allowed_regions,omitempty"`
	StickyPerRun        *bool        `json:"sticky_per_run,omitempty"`
	PinnedLLMID         string       `json:"pinned_llm_id,omitempty"`
	PinnedLLM           string       `json:"pinned_llm,omitempty"`
	PinnedEffort        string       `json:"pinned_reasoning_effort,omitempty"`
	SelectorLLMID       string       `json:"selector_llm_id,omitempty"`
	SelectorLLM         string       `json:"selector_llm,omitempty"`
	SelectorTimeoutMs   int          `json:"selector_timeout_ms,omitempty"`
	Members             []PoolMember `json:"members"`
}

// MemberKey uniquely identifies a pool slot: same llm_id with different
// reasoning_effort values are distinct candidates.
func (m PoolMember) MemberKey() string {
	return m.LLMID + "|" + strings.ToLower(strings.TrimSpace(m.ReasoningEffort))
}

// IsStickyPerRun defaults to true when unset.
func (c PoolRouteConfig) IsStickyPerRun() bool {
	if c.StickyPerRun == nil {
		return true
	}
	return *c.StickyPerRun
}

// IsPoolLLM reports whether a DB LLM row is a virtual Model Pool.
func IsPoolLLM(llm db.GratiaLLM) bool {
	return llmutil.IsPool(llm.Provider, llm.Extra)
}

// ParsePoolRouteConfig extracts extra.gm.route from an LLM's extra JSON.
func ParsePoolRouteConfig(extra []byte) (PoolRouteConfig, bool, error) {
	if len(extra) == 0 {
		return PoolRouteConfig{}, false, nil
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(extra, &root); err != nil {
		return PoolRouteConfig{}, false, err
	}
	gmRaw, ok := root["gm"]
	if !ok {
		gmRaw, ok = root["sofia"]
	}
	if !ok || len(gmRaw) == 0 {
		return PoolRouteConfig{}, false, nil
	}
	var gm map[string]json.RawMessage
	if err := json.Unmarshal(gmRaw, &gm); err != nil {
		return PoolRouteConfig{}, false, err
	}
	routeRaw, ok := gm["route"]
	if !ok || len(routeRaw) == 0 || string(routeRaw) == "null" {
		return PoolRouteConfig{}, false, nil
	}
	var rawMap map[string]any
	if err := json.Unmarshal(routeRaw, &rawMap); err != nil {
		return PoolRouteConfig{}, true, fmt.Errorf("invalid route config: %w", err)
	}
	if badKey := findSecretKeyInRoute(rawMap); badKey != "" {
		return PoolRouteConfig{}, true, fmt.Errorf("secret-like key %q is not allowed in pool route config", badKey)
	}
	var cfg PoolRouteConfig
	if err := json.Unmarshal(routeRaw, &cfg); err != nil {
		return PoolRouteConfig{}, true, fmt.Errorf("decode route config: %w", err)
	}
	return NormalizePoolRouteConfig(cfg), true, nil
}

func findSecretKeyInRoute(m map[string]any) string {
	for k, v := range m {
		lk := strings.ToLower(strings.TrimSpace(k))
		if strings.Contains(lk, "api_key") || strings.Contains(lk, "apikey") ||
			strings.Contains(lk, "secret") || strings.Contains(lk, "password") ||
			(strings.Contains(lk, "token") && lk != "max_input_tokens" && lk != "max_output_tokens") {
			return k
		}
		if sub, ok := v.(map[string]any); ok {
			if found := findSecretKeyInRoute(sub); found != "" {
				return found
			}
		}
	}
	return ""
}

// NormalizePoolRouteConfig applies Phase 1 defaults and normalizes strings.
func NormalizePoolRouteConfig(cfg PoolRouteConfig) PoolRouteConfig {
	cfg.Description = strings.TrimSpace(cfg.Description)
	cfg.Strategy = strings.ToLower(strings.TrimSpace(cfg.Strategy))
	if cfg.Strategy == "" {
		cfg.Strategy = PoolStrategyPriority
	}
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = DefaultPoolMaxAttempts
	}
	if cfg.AttemptTimeoutMs <= 0 {
		cfg.AttemptTimeoutMs = DefaultPoolAttemptTimeoutMs
	}
	if cfg.TotalTimeoutMs <= 0 {
		cfg.TotalTimeoutMs = DefaultPoolTotalTimeoutMs
	}
	if cfg.StickyPerRun == nil {
		t := true
		cfg.StickyPerRun = &t
	}
	cfg.PinnedLLMID = strings.TrimSpace(cfg.PinnedLLMID)
	if effort, ok := NormalizeReasoningEffort(cfg.PinnedEffort); ok {
		cfg.PinnedEffort = effort
	}
	cfg.SelectorLLMID = strings.TrimSpace(cfg.SelectorLLMID)
	cfg.SelectorLLM = strings.TrimSpace(cfg.SelectorLLM)
	if cfg.Strategy == PoolStrategyAuto && cfg.SelectorTimeoutMs <= 0 {
		cfg.SelectorTimeoutMs = DefaultPoolSelectorTimeoutMs
	}
	caps := make([]string, 0, len(cfg.RequireCapabilities))
	seenCap := make(map[string]struct{})
	for _, c := range cfg.RequireCapabilities {
		nc := strings.ToLower(strings.TrimSpace(c))
		if nc == "" {
			continue
		}
		if _, dup := seenCap[nc]; !dup {
			seenCap[nc] = struct{}{}
			caps = append(caps, nc)
		}
	}
	cfg.RequireCapabilities = caps

	regs := make([]string, 0, len(cfg.AllowedRegions))
	seenReg := make(map[string]struct{})
	for _, r := range cfg.AllowedRegions {
		nr := strings.ToLower(strings.TrimSpace(r))
		if nr == "" {
			continue
		}
		if _, dup := seenReg[nr]; !dup {
			seenReg[nr] = struct{}{}
			regs = append(regs, nr)
		}
	}
	cfg.AllowedRegions = regs

	for i := range cfg.Members {
		cfg.Members[i].LLMID = strings.TrimSpace(cfg.Members[i].LLMID)
		cfg.Members[i].LLM = strings.TrimSpace(cfg.Members[i].LLM)
		cfg.Members[i].Description = strings.TrimSpace(cfg.Members[i].Description)
		if cfg.Members[i].Weight <= 0 {
			cfg.Members[i].Weight = 1
		}
		if eff, ok := NormalizeReasoningEffort(cfg.Members[i].ReasoningEffort); ok {
			cfg.Members[i].ReasoningEffort = eff
		}
	}
	return cfg
}

var allowedPoolCapabilities = map[string]struct{}{
	"tools":     {},
	"vision":    {},
	"reasoning": {},
}

// ValidatePoolConfig checks Phase 1 invariants against resolved member rows.
// memberLookup maps member LLMID string -> DB row.
func ValidatePoolConfig(cfg PoolRouteConfig, selfID uuid.UUID, memberLookup map[string]db.GratiaLLM) error {
	switch cfg.Strategy {
	case PoolStrategyPriority, PoolStrategyWeighted, PoolStrategyFastest, PoolStrategyCost, PoolStrategyAuto:
	default:
		return fmt.Errorf("invalid pool strategy %q (allowed: priority, weighted, fastest, cost, auto)", cfg.Strategy)
	}
	if cfg.Strategy == PoolStrategyAuto {
		if cfg.SelectorLLMID == "" {
			return fmt.Errorf("auto strategy requires selector_llm_id")
		}
		if cfg.SelectorTimeoutMs < 100 || cfg.SelectorTimeoutMs > 10000 {
			return fmt.Errorf("selector_timeout_ms must be between 100 and 10000")
		}
	}
	if cfg.SelectorLLMID != "" {
		sid, err := uuid.Parse(cfg.SelectorLLMID)
		if err != nil {
			return fmt.Errorf("invalid selector_llm_id %q", cfg.SelectorLLMID)
		}
		if selfID != uuid.Nil && sid == selfID {
			return fmt.Errorf("selector_llm_id cannot reference the pool itself")
		}
		srow, exists := memberLookup[sid.String()]
		if !exists {
			return fmt.Errorf("selector llm %q not found", cfg.SelectorLLMID)
		}
		if IsPoolLLM(srow) {
			return fmt.Errorf("selector llm %q cannot be a model pool", srow.Name)
		}
		if llmutil.IsEmbedding(srow.Extra) {
			return fmt.Errorf("selector llm %q cannot be an embedding model", srow.Name)
		}
		if llmutil.IsDecisions(srow.Extra) {
			return fmt.Errorf("selector llm %q cannot be a decisions model", srow.Name)
		}
	}
	if cfg.MaxAttempts < 1 || cfg.MaxAttempts > 10 {
		return fmt.Errorf("max_attempts must be between 1 and 10")
	}
	if cfg.AttemptTimeoutMs < 1000 || cfg.AttemptTimeoutMs > 600000 {
		return fmt.Errorf("attempt_timeout_ms must be between 1000 and 600000")
	}
	if cfg.TotalTimeoutMs < 1000 || cfg.TotalTimeoutMs > 900000 {
		return fmt.Errorf("total_timeout_ms must be between 1000 and 900000")
	}
	if cfg.AttemptTimeoutMs > cfg.TotalTimeoutMs {
		return fmt.Errorf("attempt_timeout_ms (%d) cannot exceed total_timeout_ms (%d)", cfg.AttemptTimeoutMs, cfg.TotalTimeoutMs)
	}
	for _, c := range cfg.RequireCapabilities {
		if _, ok := allowedPoolCapabilities[c]; !ok {
			return fmt.Errorf("unsupported capability %q (allowed: tools, vision, reasoning)", c)
		}
	}
	if len(cfg.Members) < 2 {
		return fmt.Errorf("a model pool requires at least 2 members")
	}

	seen := make(map[string]struct{}, len(cfg.Members))
	enabledCount := 0
	pinMatched := cfg.PinnedLLMID == ""
	if cfg.PinnedEffort != "" {
		if _, ok := NormalizeReasoningEffort(cfg.PinnedEffort); !ok {
			return fmt.Errorf("invalid pinned_reasoning_effort %q", cfg.PinnedEffort)
		}
	}

	for i, m := range cfg.Members {
		if m.LLMID == "" {
			return fmt.Errorf("member %d: llm_id is required", i)
		}
		id, err := uuid.Parse(m.LLMID)
		if err != nil {
			return fmt.Errorf("member %d: invalid llm_id %q", i, m.LLMID)
		}
		if selfID != uuid.Nil && id == selfID {
			return fmt.Errorf("member %d: a pool cannot reference itself", i)
		}
		normEff, ok := NormalizeReasoningEffort(m.ReasoningEffort)
		if !ok {
			return fmt.Errorf("member %d: invalid reasoning_effort %q", i, m.ReasoningEffort)
		}
		if m.Weight < 1 {
			return fmt.Errorf("member %d: weight must be >= 1", i)
		}
		if len([]rune(m.Description)) > MaxPoolMemberDescriptionLen {
			return fmt.Errorf("member %d: description exceeds %d characters", i, MaxPoolMemberDescriptionLen)
		}
		key := id.String() + "|" + normEff
		if _, dup := seen[key]; dup {
			return fmt.Errorf("duplicate pool member (%s, reasoning_effort=%q)", id.String(), normEff)
		}
		seen[key] = struct{}{}

		row, exists := memberLookup[id.String()]
		if !exists {
			return fmt.Errorf("member %d: llm %q not found", i, m.LLMID)
		}
		if IsPoolLLM(row) {
			return fmt.Errorf("member %q: nested model pools are not allowed", row.Name)
		}
		if llmutil.IsEmbedding(row.Extra) {
			return fmt.Errorf("member %q: embedding models cannot be in a chat pool", row.Name)
		}
		if llmutil.IsDecisions(row.Extra) {
			return fmt.Errorf("member %q: decisions models cannot be in a chat pool", row.Name)
		}
		if m.Enabled {
			enabledCount++
		}
		if cfg.PinnedLLMID != "" && id.String() == cfg.PinnedLLMID {
			if cfg.PinnedEffort == "" || cfg.PinnedEffort == normEff {
				pinMatched = true
			}
		}
	}
	if enabledCount == 0 {
		return fmt.Errorf("a model pool must have at least one enabled member")
	}
	if !pinMatched {
		return fmt.Errorf("pinned_llm_id %q does not match any pool member", cfg.PinnedLLMID)
	}
	return nil
}

// PoolMemberLLMRefs returns all unique LLM UUIDs referenced by a pool's extra JSON.
func PoolMemberLLMRefs(extra []byte) []uuid.UUID {
	cfg, ok, err := ParsePoolRouteConfig(extra)
	if !ok || err != nil {
		return nil
	}
	seen := make(map[uuid.UUID]struct{}, len(cfg.Members))
	out := make([]uuid.UUID, 0, len(cfg.Members))
	for _, m := range cfg.Members {
		id, err := uuid.Parse(m.LLMID)
		if err != nil {
			continue
		}
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	if cfg.SelectorLLMID != "" {
		if sid, err := uuid.Parse(cfg.SelectorLLMID); err == nil {
			if _, dup := seen[sid]; !dup {
				seen[sid] = struct{}{}
				out = append(out, sid)
			}
		}
	}
	return out
}
