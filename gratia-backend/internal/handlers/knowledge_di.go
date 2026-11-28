package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"gratia/internal/audit"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/jobs"
	"gratia/internal/knowledgesvc"
	"gratia/internal/metrics"
	"gratia/internal/textgraphsvc"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// diProbeClientOverride, when set (tests), forces the Complete path instead of
// ResolveLLMUpstreamRoute. Production leaves this nil so direct providers
// (OpenRouter) bypass Bifrost.
var diProbeClientOverride func() textgraphsvc.LLMClient

// diFlagsRequest is the Data Intelligence slice of create/update bodies.
// DILLMID: absent = keep, null/"" = clear, string = set.
type diFlagsRequest struct {
	DIEnabled           *bool           `json:"di_enabled,omitempty"`
	DIAutoCreateDP      *bool           `json:"di_auto_create_dp,omitempty"`
	DISchemaDriftOnSync *bool           `json:"di_schema_drift_on_sync,omitempty"`
	DILLMID             json.RawMessage `json:"di_llm_id,omitempty"`
}

func (r diFlagsRequest) present() bool {
	return r.DIEnabled != nil || r.DIAutoCreateDP != nil || r.DISchemaDriftOnSync != nil || len(r.DILLMID) > 0
}

// parseDILLMID returns (id, set, err). set=false means leave unchanged.
func (r diFlagsRequest) parseDILLMID() (uuid.NullUUID, bool, error) {
	if len(r.DILLMID) == 0 {
		return uuid.NullUUID{}, false, nil
	}
	var s *string
	if err := json.Unmarshal(r.DILLMID, &s); err != nil {
		return uuid.NullUUID{}, false, errors.New("di_llm_id must be a UUID string or null")
	}
	if s == nil || strings.TrimSpace(*s) == "" {
		return uuid.NullUUID{}, true, nil
	}
	id, err := uuid.Parse(strings.TrimSpace(*s))
	if err != nil {
		return uuid.NullUUID{}, false, errors.New("di_llm_id must be a UUID")
	}
	return uuid.NullUUID{UUID: id, Valid: true}, true, nil
}

func createDIParams(r diFlagsRequest, llm uuid.NullUUID) db.CreateKnowledgeCollectionParams {
	var p db.CreateKnowledgeCollectionParams
	if r.DIEnabled != nil {
		p.DiEnabled = pgtype.Bool{Bool: *r.DIEnabled, Valid: true}
	}
	if r.DIAutoCreateDP != nil {
		p.DiAutoCreateDp = pgtype.Bool{Bool: *r.DIAutoCreateDP, Valid: true}
	}
	if r.DISchemaDriftOnSync != nil {
		p.DiSchemaDriftOnSync = pgtype.Bool{Bool: *r.DISchemaDriftOnSync, Valid: true}
	}
	p.DiLLMID = llm
	return p
}

func validateDILLM(ctx context.Context, q *db.Queries, id uuid.UUID) error {
	llm, err := q.GetLLMByID(ctx, id)
	if err != nil {
		return errors.New("di_llm_id not found")
	}
	if !llm.Enabled {
		return errors.New("di_llm_id is disabled")
	}
	return nil
}

// applyKnowledgeDI persists DI flags on a non-graph knowledge.
// Enabling DI (or keeping it on after an LLM change) requires a successful
// POST /probe-di-llm first — silent "paused" saves are refused so admins get
// a clear error instead of empty DP/graph results.
// It returns the refreshed row and whether DI was just switched on.
func applyKnowledgeDI(ctx context.Context, q *db.Queries, current db.GratiaKnowledge, req diFlagsRequest) (db.GratiaKnowledge, bool, error) {
	if !req.present() {
		return current, false, nil
	}
	llmID, llmSet, err := req.parseDILLMID()
	if err != nil {
		return current, false, err
	}
	next := db.UpdateKnowledgeDIFlagsParams{
		ID:                  current.ID,
		DiEnabled:           current.DiEnabled,
		DiAutoCreateDp:      current.DiAutoCreateDp,
		DiSchemaDriftOnSync: current.DiSchemaDriftOnSync,
		DiLLMID:             current.DiLLMID,
	}
	if req.DIEnabled != nil {
		next.DiEnabled = *req.DIEnabled
	}
	if req.DIAutoCreateDP != nil {
		next.DiAutoCreateDp = *req.DIAutoCreateDP
	}
	if req.DISchemaDriftOnSync != nil {
		next.DiSchemaDriftOnSync = *req.DISchemaDriftOnSync
	}
	effectiveProbed := current.DiLLMProbed
	if llmSet {
		if llmID.Valid {
			if err := validateDILLM(ctx, q, llmID.UUID); err != nil {
				return current, false, err
			}
		}
		next.DiLLMID = llmID
		changed := llmID != current.DiLLMID
		next.ResetProbe = pgtype.Bool{Bool: changed, Valid: changed}
		if changed {
			effectiveProbed = false
		}
	}
	if next.DiEnabled && !effectiveProbed {
		return current, false, errors.New("probe the DI LLM before enabling Data Intelligence (Settings → Probe DI LLM)")
	}
	k, err := q.UpdateKnowledgeDIFlags(ctx, next)
	if err != nil {
		return current, false, err
	}
	audit.Record(ctx, q, audit.Event{
		Action: "knowledge.di.update", ResourceType: "knowledge",
		ResourceID: k.ID.String(), ResourceName: k.Name,
		Summary: "updated Data Intelligence flags",
		Detail: map[string]any{
			"di_enabled":              k.DiEnabled,
			"di_auto_create_dp":       k.DiAutoCreateDp,
			"di_schema_drift_on_sync": k.DiSchemaDriftOnSync,
			"di_llm_id":               nullUUIDString(k.DiLLMID),
			"di_llm_probed":           k.DiLLMProbed,
		},
	})
	return k, k.DiEnabled && !current.DiEnabled, nil
}

func nullUUIDString(u uuid.NullUUID) any {
	if !u.Valid {
		return nil
	}
	return u.UUID.String()
}

// ProbeKnowledgeDILLM POST /api/v1/knowledge/{id}/probe-di-llm
// Sends a fixed tiny prompt (no document text) and returns ok/fail with a short
// reason only — never provider keys or upstream bodies. Success marks
// di_llm_probed=true so paused DI jobs can run.
func ProbeKnowledgeDILLM(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var body diFlagsRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	k, err := q.GetKnowledgeByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if k.SourceType == "graph" {
		httpx.WriteError(w, http.StatusBadRequest, "Data Intelligence is not available on graph collections")
		return
	}

	explicit, explicitSet, perr := body.parseDILLMID()
	if perr != nil {
		httpx.WriteError(w, http.StatusBadRequest, perr.Error())
		return
	}
	llmID := k.DiLLMID
	if explicitSet && explicit.Valid {
		llmID = explicit
	}
	if !llmID.Valid {
		if s, serr := q.GetAppSettings(ctx); serr == nil && s.EntityExtractionLLMID.Valid {
			llmID = s.EntityExtractionLLMID
		}
	}
	if !llmID.Valid {
		httpx.WriteError(w, http.StatusBadRequest, "no DI LLM configured; choose one first")
		return
	}
	if err := validateDILLM(ctx, q, llmID.UUID); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	reason, modelID, direct := probeDILLM(ctx, q, llmID.UUID)
	persist := uuid.NullUUID{}
	if explicitSet && explicit.Valid {
		persist = explicit
	}
	updated, uerr := q.UpdateKnowledgeDIProbed(ctx, db.UpdateKnowledgeDIProbedParams{
		ID:          id,
		DiLLMID:     persist,
		DiLLMProbed: reason == "",
	})
	if uerr != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_di", uerr)
		return
	}
	if reason != "" {
		audit.Record(ctx, q, audit.Event{
			Action: "knowledge.di.probe_failed", ResourceType: "knowledge",
			ResourceID: id.String(), ResourceName: k.Name,
			Summary: "DI LLM probe failed",
			Detail:  map[string]any{"di_llm_id": llmID.UUID.String(), "model": modelID, "direct": direct, "reason": reason},
		})
		httpx.WriteJSON(w, http.StatusBadGateway, map[string]any{
			"ok": false, "error": "DI LLM probe failed: " + reason,
			"di_llm_id": llmID.UUID.String(), "model": modelID, "direct": direct,
		})
		return
	}
	knowledgesvc.MaybeEnqueueDiscoverKnowledge(ctx, q, id, "di_probe")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"ok": true, "di_llm_id": llmID.UUID.String(), "di_llm_probed": updated.DiLLMProbed,
		"model": modelID, "direct": direct,
	})
}

// probeDILLM returns ("", model, direct) on success or (reason, model, direct) on failure.
func probeDILLM(ctx context.Context, q *db.Queries, llmID uuid.UUID) (reason, modelID string, direct bool) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	if diProbeClientOverride != nil {
		modelID = jobs.ResolveEntityExtractionModelForProbe(ctx, q, llmID.String())
		resp, err := diProbeClientOverride().Complete(ctx, textgraphsvc.CompletionRequest{
			SystemPrompt: "Reply with the JSON object {\"ok\":true} and nothing else.",
			UserPrompt:   "ping",
			Model:        modelID,
			JSONMode:     true,
			Temperature:  0,
		})
		switch {
		case err != nil && textgraphsvc.IsPermanent(err):
			return "LLM rejected the request", modelID, false
		case err != nil:
			return "LLM unreachable or timed out", modelID, false
		case strings.TrimSpace(resp.Content) == "":
			return "LLM returned an empty response", modelID, false
		}
		return "", modelID, false
	}

	client, mid, err := jobs.LLMClientForUUID(ctx, q, llmID)
	modelID = mid
	if err != nil {
		return "LLM route unavailable", modelID, false
	}
	if d, ok := client.(interface{ IsDirect() bool }); ok {
		direct = d.IsDirect()
	}
	resp, err := client.Complete(ctx, textgraphsvc.CompletionRequest{
		SystemPrompt: "Reply with the JSON object {\"ok\":true} and nothing else.",
		UserPrompt:   "ping",
		Model:        modelID,
		JSONMode:     true,
		Temperature:  0,
	})
	switch {
	case err != nil && textgraphsvc.IsPermanent(err):
		return "LLM rejected the request", modelID, direct
	case err != nil:
		// Gateway errors are plain status strings — treat 4xx as rejected.
		if strings.Contains(err.Error(), "status 4") {
			return "LLM rejected the request", modelID, direct
		}
		return "LLM unreachable or timed out", modelID, direct
	case strings.TrimSpace(resp.Content) == "":
		return "LLM returned an empty response", modelID, direct
	}
	return "", modelID, direct
}

// PatchDataProductStatus PATCH /api/v1/knowledge/catalog/products/{pid}/status
// Only {"status":"rejected"} is supported (production goes through certify).
// Rejecting a DP that has a product_key denylists it for DI auto-recreate.
func PatchDataProductStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	id, err := uuid.Parse(chi.URLParam(r, "pid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if strings.TrimSpace(req.Status) != "rejected" {
		httpx.WriteError(w, http.StatusBadRequest, "status must be rejected (use certify for production)")
		return
	}
	dp, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if dataproducts.IsProductionStatus(dp.Status) {
		httpx.WriteError(w, http.StatusConflict, "production data products cannot be rejected")
		return
	}
	up, err := q.UpdateDataProductStatus(ctx, db.UpdateDataProductStatusParams{ID: id, Status: "rejected"})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/dp-status", err)
		return
	}
	if dp.ProductKey.Valid && dp.KnowledgeID.Valid {
		if err := q.UpsertKnowledgeDIRejectedKey(ctx, db.UpsertKnowledgeDIRejectedKeyParams{
			KnowledgeID: dp.KnowledgeID.UUID,
			ProductKey:  dp.ProductKey.String,
		}); err != nil {
			httpx.WriteInternalError(w, "handlers/dp-status", err)
			return
		}
	}
	audit.Record(ctx, q, audit.Event{
		Action: "data_product.reject", ResourceType: "data_product",
		ResourceID: id.String(), ResourceName: dp.Name,
		Summary: "rejected data product candidate",
		Detail:  map[string]any{"product_key": pgJSONText(dp.ProductKey), "from": dp.Status},
	})
	httpx.WriteJSON(w, http.StatusOK, dataProductToMap(up))
}

// ListDataProductPendingFields GET /api/v1/knowledge/catalog/products/{pid}/pending-fields
func ListDataProductPendingFields(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	id, err := uuid.Parse(chi.URLParam(r, "pid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	dp, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": dataproducts.ParsePendingFields(dp.PendingFields)})
}

// AcceptDataProductPendingField POST …/products/{pid}/pending-fields/{field}/accept
// Additive only: adds the column to attribute_schema and, for a production DP
// with a records table, ALTER TABLE ADD COLUMN. Never drops, renames or retypes.
func AcceptDataProductPendingField(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	dp, field, ok := loadPendingTarget(w, r, q)
	if !ok {
		return
	}
	schema, err := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
	if err != nil {
		httpx.WriteError(w, http.StatusConflict, err.Error())
		return
	}
	next, remaining, added, err := dataproducts.AcceptPendingField(schema, dataproducts.ParsePendingFields(dp.PendingFields), field)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	version := dp.Version
	if added != nil {
		if dataproducts.IsProductionStatus(dp.Status) && dp.RecordsRelation.Valid {
			if err := dataproducts.AddColumn(ctx, db.Pool, relationLeaf(dp.RecordsRelation.String), added.Name, added.Type); err != nil {
				httpx.WriteInternalError(w, "handlers/pending-accept-ddl", err)
				return
			}
		}
		version = bumpSemver(version, false)
		raw, merr := dataproducts.MarshalAttributeSchema(next)
		if merr != nil {
			httpx.WriteInternalError(w, "handlers/pending-accept", merr)
			return
		}
		if _, err := q.UpdateDataProductAttributeSchema(ctx, db.UpdateDataProductAttributeSchemaParams{
			ID:              dp.ID,
			AttributeSchema: raw,
			Version:         pgtype.Text{String: version, Valid: true},
		}); err != nil {
			httpx.WriteInternalError(w, "handlers/pending-accept", err)
			return
		}
	}
	up, err := savePendingFields(ctx, q, dp.ID, remaining)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/pending-accept", err)
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action: "data_product.pending_field.accept", ResourceType: "data_product",
		ResourceID: dp.ID.String(), ResourceName: dp.Name,
		Summary: "accepted pending column",
		Detail:  map[string]any{"field": field, "added": added != nil, "version": version, "status": dp.Status},
	})
	metrics.IncDataProductPendingField("accept")
	httpx.WriteJSON(w, http.StatusOK, dataProductToMap(up))
}

// RejectDataProductPendingField POST …/products/{pid}/pending-fields/{field}/reject
func RejectDataProductPendingField(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	dp, field, ok := loadPendingTarget(w, r, q)
	if !ok {
		return
	}
	remaining, err := dataproducts.RejectPendingField(dataproducts.ParsePendingFields(dp.PendingFields), field)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, err.Error())
		return
	}
	up, err := savePendingFields(ctx, q, dp.ID, remaining)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/pending-reject", err)
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action: "data_product.pending_field.reject", ResourceType: "data_product",
		ResourceID: dp.ID.String(), ResourceName: dp.Name,
		Summary: "rejected pending column",
		Detail:  map[string]any{"field": field},
	})
	metrics.IncDataProductPendingField("reject")
	httpx.WriteJSON(w, http.StatusOK, dataProductToMap(up))
}

func loadPendingTarget(w http.ResponseWriter, r *http.Request, q *db.Queries) (db.GratiaDataProduct, string, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "pid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return db.GratiaDataProduct{}, "", false
	}
	dp, err := q.GetDataProductByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return db.GratiaDataProduct{}, "", false
	}
	if dp.Status == "rejected" {
		httpx.WriteError(w, http.StatusConflict, "data product is rejected")
		return db.GratiaDataProduct{}, "", false
	}
	return dp, strings.TrimSpace(chi.URLParam(r, "field")), true
}

func savePendingFields(ctx context.Context, q *db.Queries, id uuid.UUID, pending []dataproducts.PendingField) (db.GratiaDataProduct, error) {
	if pending == nil {
		pending = []dataproducts.PendingField{}
	}
	raw, err := json.Marshal(pending)
	if err != nil {
		return db.GratiaDataProduct{}, err
	}
	return q.UpdateDataProductPendingFields(ctx, db.UpdateDataProductPendingFieldsParams{ID: id, PendingFields: raw})
}
