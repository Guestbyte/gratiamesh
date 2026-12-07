package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"gratia/internal/audit"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/tools"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// PatchDataProductContractOps PATCH …/products/{pid}/consumption
// Sets consumption_policy (warn|refuse) and/or fail_closed (materialize).
func PatchDataProductContractOps(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	id, err := uuid.Parse(chi.URLParam(r, "pid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req struct {
		ConsumptionPolicy *string `json:"consumption_policy"`
		FailClosed        *bool   `json:"fail_closed"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || (req.ConsumptionPolicy == nil && req.FailClosed == nil) {
		httpx.WriteError(w, http.StatusBadRequest, "consumption_policy and/or fail_closed required")
		return
	}
	dp, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	params := db.UpdateDataProductContractOpsParams{ID: id}
	if req.ConsumptionPolicy != nil {
		p, ok := dataproducts.NormalizeConsumptionPolicy(*req.ConsumptionPolicy)
		if !ok {
			httpx.WriteError(w, http.StatusBadRequest, "consumption_policy must be warn or refuse")
			return
		}
		params.ConsumptionPolicy = pgtype.Text{String: p, Valid: true}
	}
	if req.FailClosed != nil {
		params.FailClosed = pgtype.Bool{Bool: *req.FailClosed, Valid: true}
	}
	up, err := q.UpdateDataProductContractOps(ctx, params)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/dp-contract-ops", err)
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action: "data_product.contract_ops", ResourceType: "data_product",
		ResourceID: id.String(), ResourceName: dp.Name,
		Summary: "changed data product consumption policy / fail_closed",
		Detail: map[string]any{
			"consumption_policy": map[string]any{"from": dp.ConsumptionPolicy, "to": up.ConsumptionPolicy},
			"fail_closed":        map[string]any{"from": dp.FailClosed, "to": up.FailClosed},
		},
	})
	httpx.WriteJSON(w, http.StatusOK, dataProductToMap(up))
}

// ListDataProductAgents GET …/products/{pid}/agents — agents bound to this data product.
func ListDataProductAgents(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "pid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	rows, err := db.New(db.Pool).ListAgentsByDataProduct(r.Context(), id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/dp-agents", err)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, a := range rows {
		items = append(items, map[string]any{"id": a.ID, "name": a.Name, "enabled": a.Enabled})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// GetAgentBindingHealth GET /api/v1/agents/{id}/binding-health
// One strip for ops: halt state, disabled (dead) tools, untyped MCP tools and bound data
// product contracts with their consumption policy.
func GetAgentBindingHealth(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAgentID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	agent, err := q.GetAgentByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	dead, err := q.ListDisabledDirectToolsForAgent(ctx, id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/binding-health", err)
		return
	}
	effective, err := q.ListEffectiveToolsForAgent(ctx, id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/binding-health", err)
		return
	}
	deadItems := make([]map[string]any, 0, len(dead))
	for _, t := range dead {
		deadItems = append(deadItems, map[string]any{"id": t.ID, "name": t.Name, "tool_type": t.ToolType})
	}
	untyped := make([]map[string]any, 0)
	for _, t := range effective {
		if t.ToolType == "mcp" && len(tools.InputSchemaFromToolConfig(t.Config)) == 0 {
			untyped = append(untyped, map[string]any{"id": t.ID, "name": t.Name})
		}
	}
	dps := []db.GratiaDataProduct{}
	if len(agent.DataProductIds) > 0 {
		if dps, err = q.ListDataProductsByIDs(ctx, agent.DataProductIds); err != nil {
			httpx.WriteInternalError(w, "handlers/binding-health", err)
			return
		}
	}
	found := map[uuid.UUID]struct{}{}
	dpItems := make([]map[string]any, 0, len(dps))
	blocked := 0
	for _, dp := range dps {
		found[dp.ID] = struct{}{}
		allow, _ := dataproducts.ConsumptionAllowed(dp.ValidationStatus, dp.ConsumptionPolicy)
		if !allow {
			blocked++
		}
		dpItems = append(dpItems, map[string]any{
			"id": dp.ID, "name": dp.Name, "display_name": dp.DisplayName, "status": dp.Status,
			"validation_status": dp.ValidationStatus, "consumption_policy": dp.ConsumptionPolicy,
			"blocked": !allow, "slo_summary": dpSLOSummary(dp),
		})
	}
	missing := make([]uuid.UUID, 0)
	for _, id := range agent.DataProductIds {
		if _, ok := found[id]; !ok {
			missing = append(missing, id)
		}
	}
	healthy := agent.Enabled && len(deadItems) == 0 && blocked == 0 && len(missing) == 0
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"agent_id": agent.ID, "enabled": agent.Enabled, "healthy": healthy,
		"dead_tools": deadItems, "untyped_tools": untyped,
		"data_products": dpItems, "missing_data_products": missing,
		"blocked_data_products": blocked,
		"checked_at":            time.Now().UTC().Format(time.RFC3339),
	})
}

func dpSLOSummary(row db.GratiaDataProduct) map[string]any {
	var at *time.Time
	if row.LastCheckedAt.Valid {
		at = &row.LastCheckedAt.Time
	}
	return dataproducts.SLOSummary(dataproducts.ParseQualityRules(row.QualityRules), row.ValidationStatus, at)
}

// dpExtraFields adds contract-ops columns shared by every data-product payload.
func dpExtraFields(m map[string]any, row db.GratiaDataProduct) {
	m["consumption_policy"] = row.ConsumptionPolicy
	m["fail_closed"] = row.FailClosed
	m["slo_summary"] = dpSLOSummary(row)
	var lm any
	if len(row.LastMaterialize) > 0 && strings.TrimSpace(string(row.LastMaterialize)) != "null" {
		_ = json.Unmarshal(row.LastMaterialize, &lm)
	}
	m["last_materialize"] = lm
}
