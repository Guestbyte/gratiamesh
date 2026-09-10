package agents

import (
	"encoding/json"
	"log"

	"gratia/internal/metrics"
)

// applyDiscoverExpand merges injectable tools from a discover result into the
// active toolset and rebinds ChatModel for subsequent Generate rounds.
// Returns the (possibly annotated) tool result JSON.
func (g *SupervisorGraph) applyDiscoverExpand(result string) string {
	if g == nil || len(g.config.ToolCatalog) == 0 {
		return annotateDiscoverResult(result, 0, false, "no_catalog")
	}
	names := ParseDiscoverInjectableNames(result)
	if len(names) == 0 {
		return annotateDiscoverResult(result, 0, false, "no_names")
	}
	maxAdd := g.config.MaxExpandPerDiscover
	if maxAdd <= 0 && g.config.ContextPolicy != nil && g.config.ContextPolicy.ToolTopK > 0 {
		maxAdd = g.config.ContextPolicy.ToolTopK
	}
	added := ExpandTools(&g.config.Tools, g.config.ToolCatalog, names, g.config.MaxActiveTools, maxAdd)
	if added == 0 {
		return annotateDiscoverResult(result, 0, true, "already_active_or_capped")
	}
	metrics.AddContextPolicyToolsExpanded(added)
	metrics.ObserveContextPolicyToolsInPrompt(len(g.config.Tools))
	bound, err := RebindChatModelTools(g.config.ChatModel, g.config.Tools)
	if err != nil {
		log.Printf("[agents/supervisor] rebind tools after discover: %v", err)
		return annotateDiscoverResult(result, added, false, "rebind_failed")
	}
	if bound != nil {
		g.config.ChatModel = bound
	}
	return annotateDiscoverResult(result, added, true, "")
}

func annotateDiscoverResult(result string, added int, injected bool, note string) string {
	var payload map[string]any
	if err := json.Unmarshal([]byte(result), &payload); err != nil || payload == nil {
		payload = map[string]any{"raw": result}
	}
	payload["injected_now"] = injected && added > 0
	payload["injected_count"] = added
	if note != "" {
		payload["inject_note"] = note
	}
	if injected && added > 0 {
		payload["note"] = "Schemas for matched tools were injected into this run; you may call them on the next step."
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return result
	}
	return string(b)
}
