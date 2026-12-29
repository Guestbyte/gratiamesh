package configbundle

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/llmutil"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func isPoolDef(d LLMDef) bool {
	if llmutil.IsPoolProvider(d.Provider) {
		return true
	}
	return llmutil.IsPool(d.Provider, mapJSON(d.Extra))
}

// exportPoolExtra rewrites member llm_id UUIDs to logical llm names for portable bundles.
func exportPoolExtra(extra map[string]interface{}, idToName map[uuid.UUID]string) map[string]interface{} {
	if extra == nil {
		return nil
	}
	raw, err := json.Marshal(extra)
	if err != nil {
		return extra
	}
	cfg, ok, err := llmgateway.ParsePoolRouteConfig(raw)
	if !ok || err != nil {
		return extra
	}
	members := make([]map[string]any, 0, len(cfg.Members))
	for _, m := range cfg.Members {
		name := m.LLM
		if name == "" {
			if id, perr := uuid.Parse(m.LLMID); perr == nil {
				name = idToName[id]
			}
		}
		entry := map[string]any{
			"llm":     name,
			"enabled": m.Enabled,
		}
		if m.Weight > 1 {
			entry["weight"] = m.Weight
		}
		if m.ReasoningEffort != "" {
			entry["reasoning_effort"] = m.ReasoningEffort
		}
		if m.Description != "" {
			entry["description"] = m.Description
		}
		members = append(members, entry)
	}
	route := map[string]any{
		"strategy": cfg.Strategy,
		"members":  members,
	}
	if cfg.Description != "" {
		route["description"] = cfg.Description
	}
	if cfg.MaxAttempts != llmgateway.DefaultPoolMaxAttempts {
		route["max_attempts"] = cfg.MaxAttempts
	}
	if cfg.AttemptTimeoutMs != llmgateway.DefaultPoolAttemptTimeoutMs {
		route["attempt_timeout_ms"] = cfg.AttemptTimeoutMs
	}
	if cfg.TotalTimeoutMs != llmgateway.DefaultPoolTotalTimeoutMs {
		route["total_timeout_ms"] = cfg.TotalTimeoutMs
	}
	if len(cfg.RequireCapabilities) > 0 {
		route["require_capabilities"] = cfg.RequireCapabilities
	}
	if len(cfg.AllowedRegions) > 0 {
		route["allowed_regions"] = cfg.AllowedRegions
	}
	if !cfg.IsStickyPerRun() {
		route["sticky_per_run"] = false
	}
	if cfg.PinnedLLMID != "" {
		if id, perr := uuid.Parse(cfg.PinnedLLMID); perr == nil && idToName[id] != "" {
			route["pinned_llm"] = idToName[id]
			if cfg.PinnedEffort != "" {
				route["pinned_reasoning_effort"] = cfg.PinnedEffort
			}
		}
	}
	if cfg.SelectorLLMID != "" {
		if id, perr := uuid.Parse(cfg.SelectorLLMID); perr == nil && idToName[id] != "" {
			route["selector_llm"] = idToName[id]
		}
	}
	if cfg.SelectorTimeoutMs > 0 && cfg.SelectorTimeoutMs != llmgateway.DefaultPoolSelectorTimeoutMs {
		route["selector_timeout_ms"] = cfg.SelectorTimeoutMs
	}

	out := map[string]interface{}{}
	for k, v := range extra {
		out[k] = v
	}
	gm := map[string]interface{}{"type": "llm", "route": route}
	out["gm"] = gm
	delete(out, "sofia")
	return out
}

// poolMemberNamesFromDef returns logical member LLM names referenced by an exported pool def.
func poolMemberNamesFromDef(d LLMDef) []string {
	if !isPoolDef(d) {
		return nil
	}
	cfg, ok, err := llmgateway.ParsePoolRouteConfig(mapJSON(d.Extra))
	if !ok || err != nil {
		return nil
	}
	var names []string
	for _, m := range cfg.Members {
		if s := strings.TrimSpace(m.LLM); s != "" {
			names = append(names, s)
		}
	}
	if s := strings.TrimSpace(cfg.SelectorLLM); s != "" {
		names = append(names, s)
	}
	return names
}

// validatePoolBundleDefs validates all LLM & pool defs against bundle + live DB (used by BuildPlan & applyLLMs).
func validatePoolBundleDefs(ctx context.Context, q *db.Queries, defs []LLMDef) ([]string, error) {
	// Build combined virtual catalog (existing DB rows overlaid by bundle defs).
	byName := map[string]db.GratiaLLM{}
	byID := map[string]db.GratiaLLM{}
	if q != nil {
		existingRows, err := q.ListLLMs(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range existingRows {
			byName[r.Name] = r
			byID[r.ID.String()] = r
		}
	}

	var warnings []string
	// Pass 1: validate real LLMs and check real <-> pool conversion & type changes.
	for _, d := range defs {
		rawExtra := mapJSON(d.Extra)
		defIsPool := isPoolDef(d)
		if ex, ok := byName[d.Name]; ok {
			if llmgateway.IsPoolLLM(ex) != defIsPool {
				return nil, fmt.Errorf("llm %q: cannot convert between real LLM and model pool", d.Name)
			}
			if !defIsPool && llmutil.TypeFromExtra(rawExtra) != "llm" {
				// Ensure no existing pool references this model if its type changes away from chat.
				for _, r := range byID {
					if llmgateway.IsPoolLLM(r) {
						for _, ref := range llmgateway.PoolMemberLLMRefs(r.Extra) {
							if ref == ex.ID {
								return nil, fmt.Errorf("llm %q: cannot change type away from chat while referenced by pool %q", d.Name, r.Name)
							}
						}
					}
				}
			}
		}
		if !defIsPool {
			simID := uuid.New()
			if ex, ok := byName[d.Name]; ok {
				simID = ex.ID
			}
			row := db.GratiaLLM{
				ID:        simID,
				Name:      d.Name,
				Provider:  d.Provider,
				ModelName: d.ModelName,
				Enabled:   d.Enabled,
				Extra:     rawExtra,
			}
			byName[d.Name] = row
			byID[simID.String()] = row
		}
	}

	// Pass 2: validate pools resolving member logical names against combined catalog.
	for _, d := range defs {
		if !isPoolDef(d) {
			continue
		}
		cfg, ok, err := llmgateway.ParsePoolRouteConfig(mapJSON(d.Extra))
		if err != nil {
			return nil, fmt.Errorf("pool %q: %w", d.Name, err)
		}
		if !ok {
			return nil, fmt.Errorf("pool %q: missing extra.gm.route", d.Name)
		}
		for i, m := range cfg.Members {
			if m.LLM != "" {
				row, exists := byName[m.LLM]
				if !exists {
					return nil, fmt.Errorf("pool %q: member %q not found in bundle or target database", d.Name, m.LLM)
				}
				cfg.Members[i].LLMID = row.ID.String()
			}
		}
		if cfg.PinnedLLM != "" {
			if row, exists := byName[cfg.PinnedLLM]; exists {
				cfg.PinnedLLMID = row.ID.String()
			} else {
				warnings = append(warnings, fmt.Sprintf("pool %q: pinned member %q not found; pin will be cleared", d.Name, cfg.PinnedLLM))
				cfg.PinnedLLMID = ""
				cfg.PinnedEffort = ""
			}
		}
		selfID := uuid.Nil
		if ex, ok := byName[d.Name]; ok {
			selfID = ex.ID
		}
		if err := llmgateway.ValidatePoolConfig(cfg, selfID, byID); err != nil {
			return nil, fmt.Errorf("pool %q: %w", d.Name, err)
		}
	}
	return warnings, nil
}

// resolvePoolExtraForApply rewrites logical member names to destination UUIDs,
// preserves an existing destination admin pin when that member remains in the pool,
// and validates the final config before writing.
func resolvePoolExtraForApply(ctx context.Context, q *db.Queries, d LLMDef, existing *db.GratiaLLM) ([]byte, error) {
	rawExtra := mapJSON(d.Extra)
	cfg, ok, err := llmgateway.ParsePoolRouteConfig(rawExtra)
	if err != nil {
		return nil, fmt.Errorf("pool %q: %w", d.Name, err)
	}
	if !ok {
		return nil, fmt.Errorf("pool %q: missing extra.gm.route", d.Name)
	}

	lookup := map[string]db.GratiaLLM{}
	for i, m := range cfg.Members {
		var row db.GratiaLLM
		if m.LLM != "" {
			r, rerr := q.GetLLMByName(ctx, m.LLM)
			if rerr == pgx.ErrNoRows {
				return nil, fmt.Errorf("pool %q: member %q not found", d.Name, m.LLM)
			}
			if rerr != nil {
				return nil, rerr
			}
			row = r
		} else if m.LLMID != "" {
			id, perr := uuid.Parse(m.LLMID)
			if perr != nil {
				return nil, fmt.Errorf("pool %q: invalid member llm_id %q", d.Name, m.LLMID)
			}
			r, rerr := q.GetLLMByID(ctx, id)
			if rerr != nil {
				return nil, fmt.Errorf("pool %q: member %q not found", d.Name, m.LLMID)
			}
			row = r
		} else {
			return nil, fmt.Errorf("pool %q: member %d missing llm name", d.Name, i)
		}
		cfg.Members[i].LLMID = row.ID.String()
		cfg.Members[i].LLM = ""
		lookup[row.ID.String()] = row
	}

	// Resolve selector LLM (used by auto strategy).
	if cfg.SelectorLLM != "" {
		r, rerr := q.GetLLMByName(ctx, cfg.SelectorLLM)
		if rerr == pgx.ErrNoRows {
			return nil, fmt.Errorf("pool %q: selector_llm %q not found", d.Name, cfg.SelectorLLM)
		}
		if rerr != nil {
			return nil, rerr
		}
		cfg.SelectorLLMID = r.ID.String()
		cfg.SelectorLLM = ""
		lookup[r.ID.String()] = r
	} else if cfg.SelectorLLMID != "" {
		id, perr := uuid.Parse(cfg.SelectorLLMID)
		if perr != nil {
			return nil, fmt.Errorf("pool %q: invalid selector_llm_id %q", d.Name, cfg.SelectorLLMID)
		}
		r, rerr := q.GetLLMByID(ctx, id)
		if rerr != nil {
			return nil, fmt.Errorf("pool %q: selector_llm %q not found", d.Name, cfg.SelectorLLMID)
		}
		lookup[r.ID.String()] = r
	}

	// Resolve or preserve destination pin.
	if cfg.PinnedLLM != "" {
		if r, rerr := q.GetLLMByName(ctx, cfg.PinnedLLM); rerr == nil {
			cfg.PinnedLLMID = r.ID.String()
		} else {
			cfg.PinnedLLMID = ""
			cfg.PinnedEffort = ""
		}
		cfg.PinnedLLM = ""
	} else if existing != nil && cfg.PinnedLLMID == "" {
		if exCfg, exOk, _ := llmgateway.ParsePoolRouteConfig(existing.Extra); exOk && exCfg.PinnedLLMID != "" {
			for _, m := range cfg.Members {
				if m.LLMID == exCfg.PinnedLLMID && (exCfg.PinnedEffort == "" || exCfg.PinnedEffort == m.ReasoningEffort) {
					cfg.PinnedLLMID = exCfg.PinnedLLMID
					cfg.PinnedEffort = exCfg.PinnedEffort
					break
				}
			}
		}
	}

	selfID := uuid.Nil
	if existing != nil {
		selfID = existing.ID
	}
	if err := llmgateway.ValidatePoolConfig(cfg, selfID, lookup); err != nil {
		return nil, fmt.Errorf("pool %q: %w", d.Name, err)
	}

	root := map[string]any{}
	_ = json.Unmarshal(rawExtra, &root)
	root["gm"] = map[string]any{
		"type":  "llm",
		"route": cfg,
	}
	delete(root, "sofia")
	return json.Marshal(root)
}
