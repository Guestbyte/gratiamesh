package workspace

import (
	"context"
	"fmt"
	"strings"

	"gratia/internal/agents"
	"encoding/json"
	"gratia/internal/db"

	"github.com/google/uuid"
)

// AgentContextBindings captures every private-data path an agent can reach so
// internet sandboxes cannot combine private data, untrusted content, and egress.
type AgentContextBindings struct {
	AgentID             uuid.UUID
	AgentType           string
	KnowledgeIDs        []uuid.UUID
	DataProductIDs      []uuid.UUID
	GlossaryIDs         []uuid.UUID
	ContextPolicy       []byte
	OrchestrationConfig []byte
	SandboxConfig       Config
}

// BindingsFromAgent constructs AgentContextBindings from a persisted agent row.
func BindingsFromAgent(a db.GratiaAgent, sbCfg Config) AgentContextBindings {
	return AgentContextBindings{
		AgentID:             a.ID,
		AgentType:           a.AgentType,
		KnowledgeIDs:        a.KnowledgeIds,
		DataProductIDs:      a.DataProductIds,
		GlossaryIDs:         a.GlossaryIds,
		ContextPolicy:       a.ContextPolicy,
		OrchestrationConfig: a.OrchestrationConfig,
		SandboxConfig:       sbCfg,
	}
}

// ValidateNoContextLeak rejects any agent whose sandbox has network.mode=internet
// while the agent (or any orchestrated sub-agent) has access to private Gratia data:
//   - sandbox_config.sources (my_documents, knowledge_ids, data_product_ids)
//   - agent Knowledge / RAG (knowledge_ids)
//   - agent Data Products (data_product_ids) and Glossary (glossary_ids)
//   - direct SQL connections in context_policy.sql_connections
//   - shared agent memories (agent_memory_members)
//   - MCP or platform tools (web_search is public and allowed)
//   - supervisor/chain sub-agents with any of the above (up to depth 4)
func ValidateNoContextLeak(ctx context.Context, queries *db.Queries, b AgentContextBindings) error {
	if !b.SandboxConfig.Enabled || !strings.EqualFold(strings.TrimSpace(b.SandboxConfig.Network.Mode), NetworkModeInternet) {
		return nil
	}
	if err := ValidateInternetExclusion(b.SandboxConfig); err != nil {
		return err
	}
	if reasons := privatePathsForBindings(ctx, queries, b); len(reasons) > 0 {
		return fmt.Errorf("un agente con internet en el sandbox no puede tener acceso a datos privados de Gratia (%s); desvincula esas fuentes o pon la red en 'none'", strings.Join(reasons, ", "))
	}
	if queries != nil {
		visited := map[uuid.UUID]bool{}
		if b.AgentID != uuid.Nil {
			visited[b.AgentID] = true
		}
		if err := checkSubAgentsPrivatePaths(ctx, queries, b.AgentType, b.OrchestrationConfig, visited, 0); err != nil {
			return err
		}
	}
	return nil
}

func privatePathsForBindings(ctx context.Context, queries *db.Queries, b AgentContextBindings) []string {
	var reasons []string
	if len(b.KnowledgeIDs) > 0 {
		reasons = append(reasons, "Knowledge/RAG")
	}
	if len(b.DataProductIDs) > 0 {
		reasons = append(reasons, "Data Products")
	}
	if len(b.GlossaryIDs) > 0 {
		reasons = append(reasons, "Glosario")
	}
	if len(b.ContextPolicy) > 0 {
		var cp struct {
			SQLConnections []json.RawMessage `json:"sql_connections"`
		}
		if err := json.Unmarshal(b.ContextPolicy, &cp); err == nil && len(cp.SQLConnections) > 0 {
			reasons = append(reasons, "conexiones SQL")
		}
	}
	if queries != nil && b.AgentID != uuid.Nil {
		if mems, err := queries.ListAgentMemoryMembershipsForAgent(ctx, b.AgentID); err == nil && len(mems) > 0 {
			reasons = append(reasons, "memorias compartidas")
		}
		if tools, err := queries.ListEffectiveToolsForAgent(ctx, b.AgentID); err == nil {
			hasMCP, hasPlatform := false, false
			for _, t := range tools {
				switch strings.ToLower(strings.TrimSpace(t.ToolType)) {
				case "mcp":
					hasMCP = true
				case "platform":
					hasPlatform = true
				}
			}
			if hasMCP {
				reasons = append(reasons, "herramientas MCP")
			}
			if hasPlatform {
				reasons = append(reasons, "herramientas de plataforma")
			}
		}
	}
	return reasons
}

func checkSubAgentsPrivatePaths(ctx context.Context, queries *db.Queries, agentType string, orchRaw []byte, visited map[uuid.UUID]bool, depth int) error {
	if depth >= 4 || len(orchRaw) == 0 {
		return nil
	}
	ids := agents.DelegateAgentIDs(agentType, agents.ParseOrchestrationConfig(orchRaw))
	for _, id := range ids {
		if id == uuid.Nil || visited[id] {
			continue
		}
		visited[id] = true
		child, err := queries.GetAgentByID(ctx, id)
		if err != nil {
			continue
		}
		childCfg := ParseConfig(child.SandboxConfig)
		childBindings := BindingsFromAgent(child, childCfg)
		reasons := privatePathsForBindings(ctx, queries, childBindings)
		if childCfg.HasPrivateSources() {
			reasons = append(reasons, "fuentes privadas del sandbox")
		}
		if len(reasons) > 0 {
			return fmt.Errorf("un agente con internet en el sandbox no puede delegar en el sub-agente %q porque tiene acceso a datos privados (%s)", child.Name, strings.Join(reasons, ", "))
		}
		if err := checkSubAgentsPrivatePaths(ctx, queries, child.AgentType, child.OrchestrationConfig, visited, depth+1); err != nil {
			return err
		}
	}
	return nil
}
