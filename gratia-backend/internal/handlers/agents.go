package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"gratia/internal/agentversions"
	"gratia/internal/audit"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/guardrails"
	"gratia/internal/httpx"
	"gratia/internal/resourceacl"
	"gratia/internal/sandbox/workspace"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Agent CRUD handlers. All payload/conversion logic lives in
// agents_params.go so this file only does HTTP plumbing.

func CreateAgent(w http.ResponseWriter, r *http.Request) {
	var req CreateAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	if req.TokenQuota.Set && !requirePermission(w, r, queries, "agents.quota") {
		return
	}

	indicator, err := resolveUniqueIndicator(ctx, queries, req.Name, req.Indicator)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agents", err)
		return
	}

	params, err := buildCreateAgentParams(indicator, req)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.CostCenter = strings.TrimSpace(req.CostCenter)
	if utf8.RuneCountInString(req.CostCenter) > 100 {
		httpx.WriteError(w, http.StatusBadRequest, "cost_center must be at most 100 characters")
		return
	}

	var outputSchemaBytes []byte
	if req.OutputSchema.Set {
		outputSchemaBytes, err = guardrails.CompileOutputSchemaForStore(req.OutputSchema.Raw)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	// Validate the sandbox config before inserting so a 400 never leaves a half-created agent.
	hasSandboxCfg := len(req.SandboxConfig) > 0 && string(req.SandboxConfig) != "null"
	var sbCfg workspace.Config
	if hasSandboxCfg {
		sbCfg = workspace.ParseConfig(req.SandboxConfig)
		if err := workspace.ValidateConfig(&sbCfg, workspace.DefaultManager(queries).LoadSettings(ctx)); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		if sbCfg.Enabled && !hasAgentSandboxEnablePerm(r, queries) {
			httpx.WriteError(w, http.StatusForbidden, "permission sandboxes.agent_enable required to enable agent sandbox")
			return
		}
	}

	agent, err := queries.CreateAgent(ctx, params)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agents", err)
		return
	}
	// The context-leak check needs the stored bindings, so it runs after the insert;
	// a rejected create deletes the new row instead of leaving it behind.
	rejectCreated := func(status int, msg string) {
		if derr := queries.DeleteAgent(ctx, agent.ID); derr != nil {
			httpx.WriteInternalError(w, "handlers/agents", derr)
			return
		}
		httpx.WriteError(w, status, msg)
	}

	if req.ToolIDs != nil {
		if err := applyAgentToolBindings(ctx, agent.ID, req.ToolIDs); err != nil {
			if err == ErrInvalidToolID {
				rejectCreated(http.StatusBadRequest, "invalid tool_id")
				return
			}
			httpx.WriteInternalError(w, "handlers/agents", err)
			return
		}
	}
	if req.ToolGroupIDs != nil {
		if err := applyAgentToolGroupBindings(ctx, agent.ID, req.ToolGroupIDs); err != nil {
			if err == ErrInvalidToolGroupID {
				rejectCreated(http.StatusBadRequest, "invalid tool_group_id")
				return
			}
			httpx.WriteInternalError(w, "handlers/agents", err)
			return
		}
	}

	softWarn := ""
	if req.DataProductIDs != nil || req.GlossaryIDs != nil {
		dpIDs := agent.DataProductIds
		glIDs := agent.GlossaryIds
		if req.DataProductIDs != nil {
			parsed, perr := parseKnowledgeIDs(*req.DataProductIDs)
			if perr != nil {
				rejectCreated(http.StatusBadRequest, "invalid data_product_ids")
				return
			}
			if verr, vwarn := validateDataProductBindings(ctx, queries, parsed); verr != nil {
				rejectCreated(http.StatusBadRequest, verr.Error())
				return
			} else if vwarn != "" {
				softWarn = vwarn
			}
			dpIDs = parsed
		}
		if req.GlossaryIDs != nil {
			parsed, perr := parseKnowledgeIDs(*req.GlossaryIDs)
			if perr != nil {
				rejectCreated(http.StatusBadRequest, "invalid glossary_ids")
				return
			}
			if verr := validateGlossaryBindings(ctx, queries, parsed); verr != nil {
				rejectCreated(http.StatusBadRequest, verr.Error())
				return
			}
			glIDs = parsed
		}
		var berr error
		agent, berr = queries.UpdateAgentCatalogBindings(ctx, db.UpdateAgentCatalogBindingsParams{
			ID:             agent.ID,
			DataProductIds: dpIDs,
			GlossaryIds:    glIDs,
		})
		if berr != nil {
			httpx.WriteInternalError(w, "handlers/agents", berr)
			return
		}
	}

	if req.CostCenter != "" {
		agent, err = queries.SetAgentCostCenter(ctx, db.SetAgentCostCenterParams{ID: agent.ID, CostCenter: req.CostCenter})
		if err != nil {
			httpx.WriteInternalError(w, "handlers/agents", err)
			return
		}
	}
	if hasSandboxCfg {
		if err := workspace.ValidateNoContextLeak(ctx, queries, workspace.BindingsFromAgent(agent, sbCfg)); err != nil {
			audit.Record(r.Context(), queries, audit.Event{Action: "agent_sandbox.private_sources_denied", ResourceType: "agent", ResourceID: agent.ID.String(), Summary: "Rejected sandbox config: internet combined with private sources", Detail: map[string]any{"reason": "internet_private_sources_exclusion", "error": err.Error()}})
			rejectCreated(http.StatusBadRequest, err.Error())
			return
		}
		if b, merr := json.Marshal(sbCfg); merr == nil {
			if updated, serr := queries.SetAgentSandboxConfig(ctx, db.SetAgentSandboxConfigParams{ID: agent.ID, SandboxConfig: b}); serr == nil {
				agent = updated
			}
		}
	}

	agent, err = assignCreatedSponsor(ctx, queries, agent, req.SponsorID)
	if err != nil {
		rejectCreated(http.StatusBadRequest, err.Error())
		return
	}

	if req.OutputSchema.Set {
		agent, err = queries.UpdateAgentOutputSchema(ctx, db.UpdateAgentOutputSchemaParams{
			ID:           agent.ID,
			OutputSchema: outputSchemaBytes,
		})
		if err != nil {
			httpx.WriteInternalError(w, "handlers/agents", err)
			return
		}
	}

	if req.RequireLiteralQuotes.Set && req.RequireLiteralQuotes.Value && agent.RequireRagCitation {
		agent, err = queries.UpdateAgentRequireLiteralQuotes(ctx, db.UpdateAgentRequireLiteralQuotesParams{
			ID:                   agent.ID,
			RequireLiteralQuotes: true,
		})
		if err != nil {
			httpx.WriteInternalError(w, "handlers/agents", err)
			return
		}
	}

	audit.Record(ctx, queries, audit.Event{
		Action: "create", ResourceType: "agent",
		ResourceID: agent.ID.String(), ResourceName: agent.Indicator,
		Summary: "created agent via API",
	})
	// v1 snapshot: agent creation is the first version (entering-live).
	if _, verr := queries.CreateAgentVersion(ctx, db.CreateAgentVersionParams{
		AgentID:        agent.ID,
		VersionNumber:  1,
		ConfigSnapshot: agentversions.Marshal(agentversions.SnapshotFromAgent(agent)),
		Source:         agentversions.SourceCreate,
	}); verr != nil {
		httpx.WriteInternalError(w, "handlers/agents", verr)
		return
	}
	if softWarn != "" {
		writeAgentJSONWithWarn(w, http.StatusCreated, r.Context(), agent, softWarn)
		return
	}
	writeAgentJSON(w, http.StatusCreated, r.Context(), agent)
}

func GetAgent(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAgentID(w, r)
	if !ok {
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	agent, err := queries.GetAgentByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	writeAgentJSON(w, http.StatusOK, r.Context(), agent)
}

func UpdateAgent(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAgentID(w, r)
	if !ok {
		return
	}

	var req UpdateAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	softWarn := ""

	if req.TokenQuota.Set && !requirePermission(w, r, queries, "agents.quota") {
		return
	}

	existing, err := queries.GetAgentByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	if warn, herr := eval.HardGateWarning(ctx, queries, existing); herr != nil {
		httpx.WriteInternalError(w, "handlers/agents", herr)
		return
	} else if warn != nil {
		httpx.WriteJSON(w, http.StatusConflict, map[string]any{
			"error":        eval.FormatHardGateError(warn),
			"code":         "eval_hard_gate",
			"eval_warning": warn,
		})
		return
	}

	params, err := buildUpdateAgentParams(id, req, existing.TokenQuota, existing.RunBudget, existing.ContextPolicy, existing.RequireRagCitation, existing.StreamResponses, existing.ShowExecutionSteps)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.CostCenter != nil {
		cc := strings.TrimSpace(*req.CostCenter)
		if utf8.RuneCountInString(cc) > 100 {
			httpx.WriteError(w, http.StatusBadRequest, "cost_center must be at most 100 characters")
			return
		}
		req.CostCenter = &cc
	}

	// Validate all secondary bindings, output schema and sandbox config BEFORE writing
	// so a 400/403 never leaves partial updates persisted.
	dpIDs := existing.DataProductIds
	glIDs := existing.GlossaryIds
	if req.DataProductIDs != nil {
		parsed, perr := parseKnowledgeIDs(*req.DataProductIDs)
		if perr != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid data_product_ids")
			return
		}
		if verr, vwarn := validateDataProductBindings(ctx, queries, parsed); verr != nil {
			httpx.WriteError(w, http.StatusBadRequest, verr.Error())
			return
		} else if vwarn != "" {
			softWarn = vwarn
		}
		dpIDs = parsed
	}
	if req.GlossaryIDs != nil {
		parsed, perr := parseKnowledgeIDs(*req.GlossaryIDs)
		if perr != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid glossary_ids")
			return
		}
		if verr := validateGlossaryBindings(ctx, queries, parsed); verr != nil {
			httpx.WriteError(w, http.StatusBadRequest, verr.Error())
			return
		}
		glIDs = parsed
	}
	var schemaBytes []byte
	if req.OutputSchema.Set {
		var cerr error
		schemaBytes, cerr = guardrails.CompileOutputSchemaForStore(req.OutputSchema.Raw)
		if cerr != nil {
			httpx.WriteError(w, http.StatusBadRequest, cerr.Error())
			return
		}
	}
	prevSbCfg := workspace.ParseConfig(existing.SandboxConfig)
	var nextSbCfg workspace.Config
	hasSandboxUpdate := len(req.SandboxConfig) > 0 && string(req.SandboxConfig) != "null"
	candidateBindings := workspace.AgentContextBindings{
		AgentID:             id,
		AgentType:           params.AgentType,
		KnowledgeIDs:        params.KnowledgeIds,
		DataProductIDs:      dpIDs,
		GlossaryIDs:         glIDs,
		ContextPolicy:       params.ContextPolicy,
		OrchestrationConfig: params.OrchestrationConfig,
	}
	if hasSandboxUpdate {
		nextSbCfg = workspace.ParseConfig(req.SandboxConfig)
		gs := workspace.DefaultManager(queries).LoadSettings(ctx)
		if err := workspace.ValidateConfig(&nextSbCfg, gs); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		candidateBindings.SandboxConfig = nextSbCfg
		if err := workspace.ValidateNoContextLeak(ctx, queries, candidateBindings); err != nil {
			audit.Record(r.Context(), queries, audit.Event{Action: "agent_sandbox.private_sources_denied", ResourceType: "agent", ResourceID: id.String(), Summary: "Rejected sandbox config: internet combined with private sources", Detail: map[string]any{"reason": "internet_private_sources_exclusion", "error": err.Error()}})
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		if workspace.ExpandsPermissions(prevSbCfg, nextSbCfg) && !hasAgentSandboxEnablePerm(r, queries) {
			httpx.WriteError(w, http.StatusForbidden, "permission sandboxes.agent_enable required to enable or expand agent sandbox")
			return
		}
	} else {
		candidateBindings.SandboxConfig = prevSbCfg
		if err := workspace.ValidateNoContextLeak(ctx, queries, candidateBindings); err != nil {
			audit.Record(r.Context(), queries, audit.Event{Action: "agent_sandbox.private_sources_denied", ResourceType: "agent", ResourceID: id.String(), Summary: "Rejected update: agent has internet sandbox and private sources were added", Detail: map[string]any{"reason": "internet_private_sources_exclusion", "error": err.Error()}})
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	// avatar_url is managed exclusively by the dedicated avatar endpoints
	// (POST/DELETE /api/v1/agents/{id}/avatar); the CRUD update must not
	// touch it, so preserve the existing value in the params.
	params.AvatarURL = existing.AvatarURL
	agent, err := queries.UpdateAgent(ctx, params)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agents", err)
		return
	}

	if req.DataProductIDs != nil || req.GlossaryIDs != nil {
		agent, err = queries.UpdateAgentCatalogBindings(ctx, db.UpdateAgentCatalogBindingsParams{
			ID:             id,
			DataProductIds: dpIDs,
			GlossaryIds:    glIDs,
		})
		if err != nil {
			httpx.WriteInternalError(w, "handlers/agents", err)
			return
		}
	}

	if req.ToolIDs != nil {
		if err := applyAgentToolBindings(ctx, id, req.ToolIDs); err != nil {
			if err == ErrInvalidToolID {
				httpx.WriteError(w, http.StatusBadRequest, "invalid tool_id")
				return
			}
			httpx.WriteInternalError(w, "handlers/agents", err)
			return
		}
	}
	if req.ToolGroupIDs != nil {
		if err := applyAgentToolGroupBindings(ctx, id, req.ToolGroupIDs); err != nil {
			if err == ErrInvalidToolGroupID {
				httpx.WriteError(w, http.StatusBadRequest, "invalid tool_group_id")
				return
			}
			httpx.WriteInternalError(w, "handlers/agents", err)
			return
		}
	}

	if req.ToolHITLMutating != nil || len(req.ToolHITL) > 0 || req.PIIPolicy != nil || req.ToolPolicyAllow != nil || req.ToolPolicyDeny != nil {
		policy := guardrails.ParseToolHITL(agent.ToolHitl)
		toolPolicy := guardrails.ParseToolPolicy(agent.ToolPolicy)
		pii := agent.PiiPolicy
		if len(req.ToolHITL) > 0 {
			policy = guardrails.ParseToolHITL(req.ToolHITL)
		}
		if req.ToolHITLMutating != nil {
			on := *req.ToolHITLMutating
			policy.Mutating = on
			policy.Dangerous = on
		}
		if req.PIIPolicy != nil {
			pii = guardrails.NormalizePIIPolicy(*req.PIIPolicy)
		}
		if req.ToolPolicyAllow != nil {
			toolPolicy.Allow = *req.ToolPolicyAllow
		}
		if req.ToolPolicyDeny != nil {
			toolPolicy.Deny = *req.ToolPolicyDeny
		}
		if err := queries.UpdateAgentGovernance(ctx, db.UpdateAgentGovernanceParams{
			ID:         agent.ID,
			ToolHitl:   guardrails.MarshalToolHITL(policy),
			PiiPolicy:  pii,
			ToolPolicy: guardrails.MarshalToolPolicy(toolPolicy),
		}); err != nil {
			httpx.WriteInternalError(w, "handlers/agents", err)
			return
		}
		if refreshed, gerr := queries.GetAgentByID(ctx, agent.ID); gerr == nil {
			agent = refreshed
		}
	}

	if req.OutputSchema.Set {
		agent, err = queries.UpdateAgentOutputSchema(ctx, db.UpdateAgentOutputSchemaParams{
			ID:           agent.ID,
			OutputSchema: schemaBytes,
		})
		if err != nil {
			httpx.WriteInternalError(w, "handlers/agents", err)
			return
		}
	}

	if req.RequireLiteralQuotes.Set || req.RequireCitation.Set || req.RequireRAGCitation.Set {
		literal := agent.RequireLiteralQuotes
		if req.RequireLiteralQuotes.Set {
			literal = req.RequireLiteralQuotes.Value
		}
		if !agent.RequireRagCitation {
			literal = false
		}
		agent, err = queries.UpdateAgentRequireLiteralQuotes(ctx, db.UpdateAgentRequireLiteralQuotesParams{
			ID:                   agent.ID,
			RequireLiteralQuotes: literal,
		})
		if err != nil {
			httpx.WriteInternalError(w, "handlers/agents", err)
			return
		}
	}

	if req.CostCenter != nil && *req.CostCenter != agent.CostCenter {
		agent, err = queries.SetAgentCostCenter(ctx, db.SetAgentCostCenterParams{ID: id, CostCenter: *req.CostCenter})
		if err != nil {
			httpx.WriteInternalError(w, "handlers/agents", err)
			return
		}
	}
	if hasSandboxUpdate {
		if b, merr := json.Marshal(nextSbCfg); merr == nil {
			if updated, serr := queries.SetAgentSandboxConfig(ctx, db.SetAgentSandboxConfigParams{ID: id, SandboxConfig: b}); serr == nil {
				agent = updated
				if prevSbCfg.Network.Mode != nextSbCfg.Network.Mode {
					if n, _ := workspace.DefaultManager(queries).InvalidateSnapshotsForAgent(ctx, id, "network_mode_changed"); n > 0 {
						softWarn = fmt.Sprintf("Se eliminaron %d espacio(s) persistente(s) del sandbox por cambio de modo de red (%s -> %s).", n, prevSbCfg.Network.Mode, nextSbCfg.Network.Mode)
					}
				}
			}
		}
	}

	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "agent",
		ResourceID: agent.ID.String(), ResourceName: agent.Indicator,
		Summary: "updated agent via API",
	})
	if existing.Enabled != agent.Enabled {
		auditAgentHalt(ctx, queries, agent)
	}
	// Legacy direct update: keep the current live version snapshot honest
	// (plan §5) so eval stamping reflects the real served config.
	agentversions.LegacyUpdate(ctx, queries, agent)
	if softWarn != "" {
		writeAgentJSONWithWarn(w, http.StatusOK, r.Context(), agent, softWarn)
		return
	}
	writeAgentJSON(w, http.StatusOK, r.Context(), agent)
}

func DeleteAgent(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAgentID(w, r)
	if !ok {
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	existing, _ := queries.GetAgentByID(ctx, id)
	// The platform assistant agent is boot-managed (platformassist.Ensure):
	// deleting it would break the admin copilot until the next restart.
	if existing.Indicator == assistantAgentIndicator {
		httpx.WriteError(w, http.StatusForbidden, "the GratiaMesh Assistant agent is managed by the platform and cannot be deleted")
		return
	}
	_, _ = workspace.DefaultManager(queries).InvalidateSnapshotsForAgent(ctx, id, "agent_deleted")
	if err := queries.DeleteAgent(ctx, id); err != nil {
		httpx.WriteInternalError(w, "handlers/agents", err)
		return
	}
	name := id.String()
	if existing.Indicator != "" {
		name = existing.Indicator
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "delete", ResourceType: "agent",
		ResourceID: id.String(), ResourceName: name,
		Summary: "deleted agent via API",
	})
	w.WriteHeader(http.StatusNoContent)
}

func ListAgents(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)

	agents, err := queries.ListAgents(ctx, db.ListAgentsParams{
		Limit:  100,
		Offset: 0,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agents", err)
		return
	}
	agents, err = resourceacl.FilterAgents(ctx, queries, agents)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agents", err)
		return
	}

	writeAgentsJSON(w, ctx, agents)
}

// parseAgentID extracts the {id} URL parameter and writes a 400 on
// failure. Returns ok=false to signal the caller should bail out.
func parseAgentID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return uuid.Nil, false
	}
	return id, true
}

// applyAgentToolBindings replaces the agent's direct tool bindings when the
// request includes tool_ids. A clear-then-add keeps the set in sync.
func applyAgentToolBindings(ctx context.Context, agentID uuid.UUID, raw []string) error {
	ids, err := parseToolIDs(raw)
	if err != nil {
		return err
	}
	queries := db.New(db.Pool)
	if err := queries.ClearAgentTools(ctx, agentID); err != nil {
		return err
	}
	for _, id := range ids {
		if err := queries.AddAgentTool(ctx, db.AddAgentToolParams{AgentID: agentID, ToolID: id}); err != nil {
			return err
		}
	}
	invalidateAgentToolSnap(agentID)
	return nil
}

func applyAgentToolGroupBindings(ctx context.Context, agentID uuid.UUID, raw []string) error {
	ids, err := parseToolGroupIDs(raw)
	if err != nil {
		return err
	}
	queries := db.New(db.Pool)
	if err := queries.ClearAgentToolGroups(ctx, agentID); err != nil {
		return err
	}
	for _, id := range ids {
		if err := queries.AddAgentToolGroup(ctx, db.AddAgentToolGroupParams{AgentID: agentID, GroupID: id}); err != nil {
			return err
		}
	}
	invalidateAgentToolSnap(agentID)
	return nil
}

// validateDataProductBindings enforces the data contract binding policy
// (PLAN_DATA_CONTRACTS.md §4.2): every bound data product must exist and be
// in production/published. Returns a soft warning when a bound product's
// contract is currently failing (policy=warn), so the UI can surface it without blocking;
// policy=refuse or app_settings.data_product_bind_requires_passed make it a hard error.
func validateDataProductBindings(ctx context.Context, queries *db.Queries, ids []uuid.UUID) (error, string) {
	warn := ""
	requirePassed := false
	if st, serr := queries.GetAppSettings(ctx); serr == nil {
		requirePassed = st.DataProductBindRequiresPassed
	}
	for _, id := range ids {
		dp, err := queries.GetDataProductByID(ctx, id)
		if err != nil {
			return err, ""
		}
		if !dataproducts.IsProductionStatus(dp.Status) {
			return errors.New("data_product_ids must be production/published"), ""
		}
		if reason := dataproducts.BindRejection(dp.DisplayName, dp.ValidationStatus, dp.ConsumptionPolicy, requirePassed); reason != "" {
			return errors.New(reason), ""
		}
		if dp.ValidationStatus == "failed" && warn == "" {
			warn = "bound data product '" + dp.DisplayName + "' has a failing data contract"
		}
	}
	return nil, warn
}

func validateGlossaryBindings(ctx context.Context, queries *db.Queries, ids []uuid.UUID) error {
	for _, id := range ids {
		g, err := queries.GetGlossaryByID(ctx, id)
		if err != nil {
			return err
		}
		if g.Status != "production" {
			return errors.New("glossary_ids must be production")
		}
	}
	return nil
}
