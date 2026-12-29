package agentrun

import (
	"context"
	"strings"

	"gratia/internal/agentmemory"
	"gratia/internal/agents"
	"gratia/internal/agents/memory"
	"gratia/internal/db"
	"gratia/internal/graphsvc"
	"gratia/internal/guardrails"
	"gratia/internal/observability"
	"gratia/internal/repository/graphrepo"
	"gratia/internal/resourceacl"
	"gratia/internal/sandbox/operator"
	"gratia/internal/sandbox/workspace"
	"gratia/internal/tools"

	"github.com/cloudwego/eino/components/retriever"
	"gratia/internal/tools/platform"

	"gratia/internal/agents/contextpolicy"
	"gratia/internal/metrics"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
)

// runDelegatedLeaf executes a child agent with its own RAG, system prompt, and tools.
func runDelegatedLeaf(ctx context.Context, queries *db.Queries, child db.GratiaAgent, query string, runID uuid.UUID) (*schema.Message, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		query = "execute"
	}

	displayName := strings.TrimSpace(child.Name)
	if displayName == "" {
		displayName = child.Indicator
	}
	ctx, span := observability.StartSpan(ctx, "Sub-agent: "+displayName,
		attribute.String("langfuse.trace.name", "Sub-agent: "+displayName),
		attribute.String("langfuse.observation.type", "span"),
		attribute.String("subagent.name", displayName),
		attribute.String("subagent.indicator", child.Indicator),
	)
	defer span.End()
	observability.AnnotateObservationIO(span, query, "")

	store := memory.NewSliceMessageStore([]*schema.Message{{
		Role:    schema.User,
		Content: query,
	}})
	result, err := runLeaf(ctx, queries, child, Options{
		SessionID: uuid.Nil,
		Store:     store,
		RunID:     runID,
	}, nil)
	if err != nil {
		span.RecordError(err)
		return nil, err
	}
	if result.Message != nil && strings.TrimSpace(result.Message.Content) != "" {
		observability.AnnotateObservationIO(span, query, result.Message.Content)
	}
	return result.Message, nil
}

func extractDelegateQuery(msgs []*schema.Message) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == schema.User && strings.TrimSpace(msgs[i].Content) != "" {
			return msgs[i].Content
		}
	}
	return ""
}

// BuildToolset assembles tools for an agent run.
//
//   - retriever may be nil; when present, search_knowledge is added for RAG.
//   - delegateIDs lists child agents (supervisor only); leaf agents pass nil.
//   - runID is used for graph mutation idempotency (may be uuid.Nil).
//   - userQuery drives optional tool retrieval (context_policy.tool_retrieval).
//
// Returns active (prompt-bound) tools, fullCatalog (effective permitted set for
// mid-run discover expand), and supervisor sub-agents.
func BuildToolset(
	ctx context.Context,
	queries *db.Queries,
	primary db.GratiaAgent,
	retriever retriever.Retriever,
	delegateIDs []uuid.UUID,
	runID uuid.UUID,
	userQuery string,
) (active []agents.Tool, fullCatalog []agents.Tool, subAgents map[string]*agents.SubAgent) {
	toolList := []agents.Tool{}
	subAgents = map[string]*agents.SubAgent{}

	if retriever != nil {
		toolList = append(toolList, tools.DefaultSearchToolWithPII(queries, retriever, primary.PiiPolicy))
	}

	if visibleKnowledgeIDs, kerr := resourceacl.FilterKnowledgeIDs(ctx, queries, primary.KnowledgeIds); kerr == nil && len(visibleKnowledgeIDs) > 0 {
		_, graphIDs, _, err := graphsvc.PartitionKnowledgeIDs(ctx, queries, visibleKnowledgeIDs)
		if err == nil && len(graphIDs) > 0 && db.Pool != nil {
			write := anyGraphWriteEnabled(ctx, queries, graphIDs)
			repo := graphrepo.New(db.Pool)
			toolList = append(toolList, tools.GraphTools(tools.GraphToolDeps{
				Queries:    queries,
				Repo:       repo,
				AgentID:    primary.ID,
				RunID:      runID,
				GraphIDs:   graphIDs,
				WriteGraph: write,
			})...)
		}
	}

	visibleDPIDs := primary.DataProductIds
	var writableDPIDs map[uuid.UUID]bool
	if len(primary.DataProductIds) > 0 && queries != nil {
		var derr error
		visibleDPIDs, derr = resourceacl.FilterDataProductIDs(ctx, queries, primary.DataProductIds)
		if derr != nil {
			visibleDPIDs = nil
		}
		if len(visibleDPIDs) > 0 {
			writableDPIDs, _ = resourceacl.WritableDataProductIDs(ctx, queries, visibleDPIDs)
		}
	}
	ctxPolicy, _ := contextpolicy.Parse(primary.ContextPolicy)
	autoCat := (*contextpolicy.AutonomousCatalog)(nil)
	if ctxPolicy != nil && ctxPolicy.AutonomousCatalog != nil && ctxPolicy.AutonomousCatalog.Enabled {
		autoCat = ctxPolicy.AutonomousCatalog
	}
	hasModeASQL := false
	if len(visibleDPIDs) > 0 || len(primary.GlossaryIds) > 0 || autoCat != nil {
		archiveKBID := resolveArchiveKnowledgeID(ctx, queries, primary, autoCat)
		catDeps := tools.CatalogToolDeps{
			Queries:                queries,
			DataProductIDs:         visibleDPIDs,
			GlossaryIDs:            primary.GlossaryIds,
			WritableDataProductIDs: writableDPIDs,
			PIIPolicy:              primary.PiiPolicy,
			AgentID:                primary.ID,
			AgentName:              primary.Name,
			AutonomousCatalog:      autoCat,
			ArchiveKnowledgeID:     archiveKBID,
			State:                  tools.NewCatalogRuntimeState(visibleDPIDs, writableDPIDs),
		}
		toolList = append(toolList, tools.CatalogTools(catDeps)...)
		toolList = append(toolList, tools.RecordTools(catDeps)...)
		toolList = append(toolList, tools.AutonomousCatalogTools(catDeps)...)
		toolList = append(toolList, tools.SearchDataProductTool(ctx, catDeps, primary.PiiPolicy)...)
		if sqlModeATools := tools.SQLDataProductTools(ctx, tools.SQLDataProductToolDeps{
			Queries:        queries,
			AgentID:        primary.ID,
			DataProductIDs: visibleDPIDs,
			PIIPolicy:      primary.PiiPolicy,
			ContextPolicy:  ctxPolicy,
		}); len(sqlModeATools) > 0 {
			hasModeASQL = true
			toolList = append(toolList, sqlModeATools...)
		}
	}
	if queries != nil && ctxPolicy != nil && len(ctxPolicy.SQLConnections) > 0 {
		toolList = append(toolList, tools.DirectSQLTools(ctx, tools.DirectSQLToolDeps{
			Queries:       queries,
			AgentID:       primary.ID,
			PIIPolicy:     primary.PiiPolicy,
			ContextPolicy: ctxPolicy,
			HasModeA:      hasModeASQL,
		})...)
	}

	if queries != nil {
		if memTools, err := agentmemory.ToolsForAgent(ctx, queries, primary.ID); err == nil && len(memTools) > 0 {
			toolList = append(toolList, memTools...)
		}
	}

	var catalog []catalogItem
	if queries != nil {
		assignedTools, err := queries.ListEffectiveToolsForAgent(ctx, primary.ID)
		if err == nil {
			for _, row := range assignedTools {
				var tool agents.Tool
				var buildErr error
				switch row.ToolType {
				case "mcp":
					tool, buildErr = tools.MCPTool(ctx, queries, row)
				case "platform":
					tool, buildErr = platform.PlatformTool(ctx, queries, row)
				case "web_search":
					tool, buildErr = tools.WebSearchTool(queries, row)
				default:
					continue
				}
				if buildErr != nil {
					continue
				}
				if tool.RiskTier == "" {
					tool.RiskTier = guardrails.ClassifyTool(tool.Name, row.ToolType)
				}
				catalog = append(catalog, catalogItem{id: row.ID, tool: tool})
			}
		}
	}
	if runID != uuid.Nil && workspace.IsEnabled(primary.SandboxConfig) && operator.DefaultWorkspace().Enabled() {
		if scope, ok := agents.ToolInvocationScopeFromContext(ctx); !ok || scope.SessionID != uuid.Nil {
			toolList = append(toolList, workspace.BuildTools(workspace.DefaultManager(queries), primary)...)
		}
	}
	fullCatalog = make([]agents.Tool, 0, len(toolList)+len(catalog))
	fullCatalog = append(fullCatalog, toolList...)
	for _, c := range catalog {
		fullCatalog = append(fullCatalog, c.tool)
	}

	filtered := filterCatalogTools(ctx, queries, catalog, primary, userQuery)
	metrics.ObserveContextPolicyToolsInPrompt(len(toolList) + len(filtered))
	toolList = append(toolList, filtered...)
	toolList = applyToolPolicy(toolList, primary.ToolPolicy)
	fullCatalog = applyToolPolicy(fullCatalog, primary.ToolPolicy)

	if len(delegateIDs) == 0 {
		return toolList, fullCatalog, subAgents
	}

	seenToolNames := map[string]struct{}{}

	for _, childID := range delegateIDs {
		if childID == primary.ID {
			continue
		}
		sibling, err := queries.GetAgentByID(ctx, childID)
		if err != nil || !sibling.Enabled {
			continue
		}
		child := sibling
		toolName := agents.CallAgentToolNameForAgent(child.Name, child.Indicator)
		if _, exists := seenToolNames[toolName]; exists {
			toolName = agents.CallAgentToolName(
				agents.DelegateToolSlug(child.Name, child.Indicator) + "_" + agents.DelegateToolSlug("", child.Indicator),
			)
		}
		seenToolNames[toolName] = struct{}{}

		description := agents.DelegateToolDescription(child.Name, agentDomainSummary(child))
		subAgents[toolName] = &agents.SubAgent{
			Indicator: child.Indicator,
			Name:      child.Name,
			Prompt:    child.SystemPrompt.String,
			Run: func(ctx context.Context, msgs []*schema.Message) (*schema.Message, error) {
				return runDelegatedLeaf(ctx, queries, child, extractDelegateQuery(msgs), runID)
			},
		}
		toolList = append(toolList, tools.DefaultCallAgentTool(toolName, description, subAgents[toolName].Run))
	}

	return applyToolPolicy(toolList, primary.ToolPolicy), fullCatalog, subAgents
}

func applyToolPolicy(list []agents.Tool, raw []byte) []agents.Tool {
	policy := guardrails.ParseToolPolicy(raw)
	if len(policy.Allow) == 0 && len(policy.Deny) == 0 {
		return list
	}
	out := make([]agents.Tool, 0, len(list))
	for _, tool := range list {
		if guardrails.ToolAllowed(tool.Name, policy) {
			out = append(out, tool)
		}
	}
	return out
}

// largeCatalogNoRAG is the size at which tool_retrieval=off dumps too many
// schemas into the prompt. Soft-upgrade to semantic (keyword/embed) instead.
const largeCatalogNoRAG = 40

func filterCatalogTools(ctx context.Context, queries *db.Queries, catalog []catalogItem, primary db.GratiaAgent, userQuery string) []agents.Tool {
	if len(catalog) == 0 {
		return nil
	}
	allTools := make([]agents.Tool, len(catalog))
	for i, c := range catalog {
		allTools[i] = c.tool
	}
	pol, err := contextpolicy.Parse(primary.ContextPolicy)
	if err != nil || pol == nil {
		return allTools
	}
	if pol.ToolRetrieval == contextpolicy.ToolRetrievalOff {
		if len(catalog) <= largeCatalogNoRAG {
			return allTools
		}
		// keep off for small catalogs; auto-filter when dumping would hurt selection
		cp := *pol
		cp.ToolRetrieval = contextpolicy.ToolRetrievalSemantic
		if cp.ToolTopK <= 0 {
			cp.ToolTopK = 8
		}
		pol = &cp
	}
	metas := make([]contextpolicy.ToolMeta, len(catalog))
	for i, c := range catalog {
		metas[i] = contextpolicy.ToolMeta{Name: c.tool.Name, Description: c.tool.Description}
	}
	always := map[string]struct{}{
		"gm_list_platform_actions": {},
		"gm_discover_tools":        {},
		"gm_compact_session":       {},
		"gm_get_app_settings":      {},
		"gm_update_app_settings":   {},
	}
	var idxs []int
	if pol.ToolRetrieval == contextpolicy.ToolRetrievalSemantic {
		if embIdxs, ok := rankToolsByEmbedding(ctx, queries, catalog, userQuery, pol, always); ok {
			idxs = embIdxs
		}
	}
	if idxs == nil {
		idxs = contextpolicy.FilterTools(metas, userQuery, pol, always)
	}
	out := make([]agents.Tool, 0, len(idxs))
	for _, i := range idxs {
		out = append(out, catalog[i].tool)
	}
	return out
}

func agentDomainSummary(agent db.GratiaAgent) string {
	if agent.Description.Valid {
		if s := strings.TrimSpace(agent.Description.String); s != "" {
			return s
		}
	}
	if agent.SystemPrompt.Valid {
		if s := strings.TrimSpace(agent.SystemPrompt.String); s != "" {
			return s
		}
	}
	return ""
}

func anyGraphWriteEnabled(ctx context.Context, q *db.Queries, graphIDs []uuid.UUID) bool {
	for _, id := range graphIDs {
		k, err := q.GetKnowledgeByID(ctx, id)
		if err == nil && k.GraphWriteEnabled {
			return true
		}
	}
	return false
}

func enrichSystemPromptWithGraph(ctx context.Context, q *db.Queries, base string, agent db.GratiaAgent) string {
	_, graphIDs, _, err := graphsvc.PartitionKnowledgeIDs(ctx, q, agent.KnowledgeIds)
	ctxPolicy, _ := contextpolicy.Parse(agent.ContextPolicy)
	autoCatEnabled := ctxPolicy != nil && ctxPolicy.AutonomousCatalog != nil && ctxPolicy.AutonomousCatalog.Enabled
	hasCatalog := len(agent.DataProductIds) > 0 || len(agent.GlossaryIds) > 0 || autoCatEnabled
	if (err != nil || len(graphIDs) == 0) && !hasCatalog {
		return base
	}
	var b strings.Builder
	if strings.TrimSpace(base) != "" {
		b.WriteString(strings.TrimSpace(base))
		b.WriteString("\n\n")
	}
	if err == nil && len(graphIDs) > 0 {
		b.WriteString("Linked graph memories:\n")
		for _, id := range graphIDs {
			k, err := q.GetKnowledgeByID(ctx, id)
			if err != nil {
				continue
			}
			b.WriteString("- ")
			b.WriteString(k.Name)
			cfg := graphsvc.ParseConfig(k.GraphConfig)
			if cfg.SchemaHint != "" {
				b.WriteString(" (")
				b.WriteString(cfg.SchemaHint)
				b.WriteString(")")
			}
			b.WriteString("\n")
		}
		b.WriteString("Use search_graph_nodes, get_graph_node, describe_graph_edges, and traverse_graph to query graph memory. Prefer describe_graph_edges before guessing rel_types. If a fact is not in the graph, say so explicitly. Graph memory holds extracted relationships from documents and is NOT certified; for official definitions and metrics, use lookup_definition.\n")
	}
	if hasCatalog {
		if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
			b.WriteString("\n")
		}
		b.WriteString("Certified catalog bindings are available. Use lookup_definition for glossary terms and list_certified_objects to introspect production data products and their record columns. For data products with records: use list_records (filters for exact field matches, search, offset, fields) to read rows, get_record for one row by id or natural key, and aggregate_records (count, sum, avg, min, max, group_by) for counts and totals; the total field of list_records is the real row count. If lookup_definition returns found=false, declare the gap — do not invent definitions.\n")
		if autoCatEnabled {
			b.WriteString("Autonomous catalog is enabled: always call list_certified_objects first to reuse an existing data product; use create_data_product only for a new document category or extend_data_product to add columns to your own data products. When saving records from a chat attachment, show extracted values and ask the user for confirmation before calling upsert_record with attachment_id so the original file is archived durably in S3.\n")
		}
	}
	return b.String()
}

func resolveArchiveKnowledgeID(ctx context.Context, q *db.Queries, primary db.GratiaAgent, autoCat *contextpolicy.AutonomousCatalog) uuid.UUID {
	if q == nil {
		return uuid.Nil
	}
	if autoCat != nil && autoCat.ArchiveKnowledgeID != "" {
		if id, err := uuid.Parse(autoCat.ArchiveKnowledgeID); err == nil && id != uuid.Nil {
			if vis, err := resourceacl.FilterKnowledgeIDs(ctx, q, []uuid.UUID{id}); err == nil && len(vis) == 1 {
				return id
			}
		}
	}
	if len(primary.KnowledgeIds) == 0 {
		return uuid.Nil
	}
	vis, err := resourceacl.FilterKnowledgeIDs(ctx, q, primary.KnowledgeIds)
	if err != nil || len(vis) == 0 {
		return uuid.Nil
	}
	for _, id := range vis {
		if k, err := q.GetKnowledgeByID(ctx, id); err == nil && k.SourceType == "files" {
			return id
		}
	}
	return uuid.Nil
}

func hasMemoryTools(toolList []agents.Tool) bool {
	for _, t := range toolList {
		if strings.HasPrefix(t.Name, "memory_query__") || strings.HasPrefix(t.Name, "memory_recent__") {
			return true
		}
	}
	return false
}

func hasMemoryWriteTools(toolList []agents.Tool) bool {
	for _, t := range toolList {
		if strings.HasPrefix(t.Name, "memory_write_page__") {
			return true
		}
	}
	return false
}
