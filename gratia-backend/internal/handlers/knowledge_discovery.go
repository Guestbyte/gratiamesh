package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/discovery"
	"gratia/internal/httpx"
	"gratia/internal/knowledgesvc"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// ListDiscoveryFindings GET /api/v1/knowledge/{id}/findings
func ListDiscoveryFindings(w http.ResponseWriter, r *http.Request) {
	knowledgeID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	limit := int32(50)
	offset := int32(0)
	if v := strings.TrimSpace(r.URL.Query().Get("limit")); v != "" {
		if n, e := strconv.Atoi(v); e == nil && n > 0 && n <= 200 {
			limit = int32(n)
		}
	}
	if v := strings.TrimSpace(r.URL.Query().Get("offset")); v != "" {
		if n, e := strconv.Atoi(v); e == nil && n >= 0 {
			offset = int32(n)
		}
	}
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	typeFilter := strings.TrimSpace(r.URL.Query().Get("finding_type"))
	if statusFilter != "" {
		switch statusFilter {
		case "suggested", "in_review", "validated", "rejected":
		default:
			httpx.WriteError(w, http.StatusBadRequest, "status must be suggested|in_review|validated|rejected")
			return
		}
	}
	if typeFilter != "" {
		switch typeFilter {
		case "pii", "glossary_term", "data_product_candidate", "relationship":
		default:
			httpx.WriteError(w, http.StatusBadRequest, "finding_type must be pii|glossary_term|data_product_candidate|relationship")
			return
		}
	}

	ctx := r.Context()
	q := db.New(db.Pool)
	if _, err := q.GetKnowledgeByID(ctx, knowledgeID); err != nil {
		http.NotFound(w, r)
		return
	}

	statusArg := pgtype.Text{Valid: false}
	if statusFilter != "" {
		statusArg = pgtype.Text{String: statusFilter, Valid: true}
	}
	typeArg := pgtype.Text{Valid: false}
	if typeFilter != "" {
		typeArg = pgtype.Text{String: typeFilter, Valid: true}
	}

	total, err := q.CountDiscoveryFindingsByKnowledge(ctx, db.CountDiscoveryFindingsByKnowledgeParams{
		KnowledgeID: knowledgeID,
		Status:      statusArg,
		FindingType: typeArg,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/discovery", err)
		return
	}
	rows, err := q.ListDiscoveryFindingsByKnowledge(ctx, db.ListDiscoveryFindingsByKnowledgeParams{
		KnowledgeID: knowledgeID,
		Limit:       limit,
		Offset:      offset,
		Status:      statusArg,
		FindingType: typeArg,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/discovery", err)
		return
	}

	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, findingToMap(row))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items":  items,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// GetDiscoveryFinding GET /api/v1/knowledge/{id}/findings/{fid}
func GetDiscoveryFinding(w http.ResponseWriter, r *http.Request) {
	knowledgeID, findingID, ok := parseKnowledgeFindingIDs(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	row, err := q.GetDiscoveryFindingByID(ctx, db.GetDiscoveryFindingByIDParams{
		ID:          findingID,
		KnowledgeID: knowledgeID,
	})
	if err != nil {
		http.NotFound(w, r)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, findingToMap(row))
}

type updateDiscoveryFindingRequest struct {
	Status        *string         `json:"status,omitempty"`
	OwnerFunction *string         `json:"owner_function,omitempty"`
	PiiHandling   *string         `json:"pii_handling,omitempty"`
	Payload       json.RawMessage `json:"payload,omitempty"`
}

// UpdateDiscoveryFinding PATCH /api/v1/knowledge/{id}/findings/{fid}
func UpdateDiscoveryFinding(w http.ResponseWriter, r *http.Request) {
	knowledgeID, findingID, ok := parseKnowledgeFindingIDs(w, r)
	if !ok {
		return
	}
	var req updateDiscoveryFindingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	ctx := r.Context()
	q := db.New(db.Pool)
	current, err := q.GetDiscoveryFindingByID(ctx, db.GetDiscoveryFindingByIDParams{
		ID:          findingID,
		KnowledgeID: knowledgeID,
	})
	if err != nil {
		http.NotFound(w, r)
		return
	}

	statusArg := pgtype.Text{Valid: false}
	if req.Status != nil {
		next := strings.TrimSpace(*req.Status)
		if err := validateFindingStatusTransition(current.Status, next); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		statusArg = pgtype.Text{String: next, Valid: true}
	}

	ownerArg := pgtype.Text{Valid: false}
	if req.OwnerFunction != nil {
		ownerArg = pgtype.Text{String: strings.TrimSpace(*req.OwnerFunction), Valid: true}
	}

	handlingArg := pgtype.Text{Valid: false}
	if req.PiiHandling != nil {
		h := strings.TrimSpace(*req.PiiHandling)
		switch h {
		case "allow", "mask", "redact", "block":
			handlingArg = pgtype.Text{String: h, Valid: true}
		default:
			httpx.WriteError(w, http.StatusBadRequest, "pii_handling must be allow|mask|redact|block")
			return
		}
	}

	var payload []byte
	if len(req.Payload) > 0 && string(req.Payload) != "null" {
		if !json.Valid(req.Payload) {
			httpx.WriteError(w, http.StatusBadRequest, "payload must be valid JSON")
			return
		}
		payload = req.Payload
	}

	updated, err := q.UpdateDiscoveryFinding(ctx, db.UpdateDiscoveryFindingParams{
		ID:            findingID,
		KnowledgeID:   knowledgeID,
		Status:        statusArg,
		OwnerFunction: ownerArg,
		PiiHandling:   handlingArg,
		Payload:       payload,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/discovery", err)
		return
	}

	// I4: materialize Gold catalog when transitioning to validated.
	nextStatus := updated.Status
	if statusArg.Valid {
		nextStatus = statusArg.String
	}
	if nextStatus == "validated" && !updated.PromotedTo.Valid {
		var approvedBy uuid.NullUUID
		if uidStr, err := auth.CurrentUserID(ctx); err == nil {
			if uid, perr := uuid.Parse(uidStr); perr == nil {
				approvedBy = uuid.NullUUID{UUID: uid, Valid: true}
			}
		}
		promotedID, perr := discovery.PromoteFinding(ctx, q, updated, approvedBy)
		if perr != nil {
			httpx.WriteInternalError(w, "handlers/discovery-promote", perr)
			return
		}
		if promotedID != uuid.Nil {
			updated, err = q.UpdateDiscoveryFindingPromoted(ctx, db.UpdateDiscoveryFindingPromotedParams{
				ID:          findingID,
				KnowledgeID: knowledgeID,
				Status:      pgtype.Text{String: "validated", Valid: true},
				PromotedTo:  uuid.NullUUID{UUID: promotedID, Valid: true},
			})
			if err != nil {
				httpx.WriteInternalError(w, "handlers/discovery", err)
				return
			}
		}
	}

	httpx.WriteJSON(w, http.StatusOK, findingToMap(updated))
}

// RunDiscoveryKnowledge POST /api/v1/knowledge/{id}/discover
func RunDiscoveryKnowledge(w http.ResponseWriter, r *http.Request) {
	knowledgeID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !discovery.KnowledgeDIOn(k) && !discovery.ProfileRunsDiscovery(k.DiscoveryProfile) {
		httpx.WriteError(w, http.StatusBadRequest, "Data Intelligence is off; enable it in knowledge settings first")
		return
	}
	if k.DiEnabled && !k.DiLLMProbed {
		httpx.WriteError(w, http.StatusBadRequest, "DI LLM not probed; probe it in Settings before running Data Intelligence")
		return
	}
	var body struct {
		Mode string `json:"mode"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	mode := strings.TrimSpace(body.Mode)
	if mode == "" {
		mode = "full"
	}
	profile := k.DiscoveryProfile
	if k.DiEnabled {
		profile = "deep"
	}
	if err := knowledgesvc.EnqueueDiscoverKnowledgeMode(ctx, q, knowledgeID, profile, "manual", mode); err != nil {
		httpx.WriteInternalError(w, "handlers/discovery", err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{
		"queued":       true,
		"knowledge_id": knowledgeID,
		"profile":      profile,
		"mode":         mode,
		"di_enabled":   k.DiEnabled,
		"di_probed":    k.DiLLMProbed,
	})
}

// GetDiscoveryStatus GET /api/v1/knowledge/{id}/discovery/status
// Admin progress for DI: pending jobs, active runs, latest run summary.
func GetDiscoveryStatus(w http.ResponseWriter, r *http.Request) {
	knowledgeID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	active, _ := q.CountActiveDiscoveryRunsForKnowledge(ctx, knowledgeID)
	pending, _ := q.CountPendingDiscoveryJobsForKnowledge(ctx, knowledgeID)
	runs, _ := q.ListDiscoveryRunsByKnowledge(ctx, db.ListDiscoveryRunsByKnowledgeParams{
		KnowledgeID: knowledgeID,
		Limit:       1,
		Offset:      0,
	})
	out := map[string]any{
		"di_enabled":    k.DiEnabled,
		"di_llm_probed": k.DiLLMProbed,
		"active_runs":   active,
		"pending_jobs":  pending,
		"in_progress":   active > 0 || pending > 0,
	}
	if len(runs) > 0 {
		run := runs[0]
		latest := map[string]any{
			"id":      run.ID.String(),
			"profile": run.Profile,
			"status":  run.Status,
		}
		if run.ErrorText.Valid && run.ErrorText.String != "" {
			latest["error_text"] = run.ErrorText.String
		}
		if len(run.Details) > 0 {
			var details any
			if json.Unmarshal(run.Details, &details) == nil {
				latest["details"] = details
			}
		}
		if run.StartedAt.Valid {
			latest["started_at"] = run.StartedAt.Time
		}
		if run.FinishedAt.Valid {
			latest["finished_at"] = run.FinishedAt.Time
		}
		out["latest_run"] = latest
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// ListKnowledgeCatalog GET /api/v1/knowledge/{id}/catalog
// Returns data products (all statuses — including in_review awaiting
// CertifyGate), production glossary terms, and PII registry rows promoted
// from this knowledge's discovery findings. Showing in_review DPs is
// required so the admin can re-certify contracts that failed the gate
// (PLAN_DATA_CONTRACTS.md §5 UI).
func ListKnowledgeCatalog(w http.ResponseWriter, r *http.Request) {
	knowledgeID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if _, err := q.GetKnowledgeByID(ctx, knowledgeID); err != nil {
		http.NotFound(w, r)
		return
	}
	kid := uuid.NullUUID{UUID: knowledgeID, Valid: true}
	// Status left unset → all statuses (in_review + production + …).
	dps, err := q.ListDataProductsByKnowledge(ctx, db.ListDataProductsByKnowledgeParams{
		KnowledgeID: kid,
		Status:      pgtype.Text{},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/catalog", err)
		return
	}
	gloss, err := q.ListGlossaryByKnowledgeAnyStatus(ctx, kid)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/catalog", err)
		return
	}
	piis, err := q.ListPiiRegistryByKnowledge(ctx, kid)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/catalog", err)
		return
	}
	links, _ := q.ListKnowledgeDataProductLinks(ctx, knowledgeID)
	linkByDP := map[string]db.GratiaKnowledgeDataProduct{}
	for _, l := range links {
		linkByDP[l.DataProductID.String()] = l
	}
	dpItems := make([]map[string]any, 0, len(dps))
	for _, dp := range dps {
		m := dataProductToMap(dp)
		if l, ok := linkByDP[dp.ID.String()]; ok {
			m["materialize_on_reindex"] = l.MaterializeOnReindex
			m["linked"] = true
		} else {
			m["materialize_on_reindex"] = false
			m["linked"] = dp.KnowledgeID.Valid && dp.KnowledgeID.UUID == knowledgeID
		}
		dpItems = append(dpItems, m)
	}
	glossItems := make([]map[string]any, 0, len(gloss))
	for _, g := range gloss {
		glossItems = append(glossItems, glossaryToMap(g))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"data_products": dpItems,
		"glossary":      glossItems,
		"pii_registry":  piis,
	})
}

func glossaryToMap(g db.GratiaGlossary) map[string]any {
	m := map[string]any{
		"id":             g.ID,
		"term":           g.Term,
		"definition":     g.Definition,
		"synonyms":       g.Synonyms,
		"context":        pgJSONText(g.Context),
		"owner_function": pgJSONText(g.OwnerFunction),
		"status":         g.Status,
		"created_at":     pgJSONTime(g.CreatedAt),
		"updated_at":     pgJSONTime(g.UpdatedAt),
	}
	if g.KnowledgeID.Valid {
		m["knowledge_id"] = g.KnowledgeID.UUID.String()
	}
	if g.DataProductID.Valid {
		m["data_product_id"] = g.DataProductID.UUID.String()
	}
	if g.ApprovedBy.Valid {
		m["approved_by"] = g.ApprovedBy.UUID.String()
	}
	if g.ApprovedAt.Valid {
		m["approved_at"] = pgJSONTime(g.ApprovedAt)
	}
	return m
}

// dataProductToMap serializes a data product row with the raw JSONB columns
// (quality_rules, source_config, anchors) decoded as real JSON so the admin
// UI can render contract rules and status directly.
func dataProductToMap(row db.GratiaDataProduct) map[string]any {
	qualityRules := dataproducts.ParseQualityRules(row.QualityRules)
	if qualityRules == nil {
		qualityRules = make([]any, 0, 0)
	}
	var srcCfg any
	if len(row.SourceConfig) > 0 {
		_ = json.Unmarshal(row.SourceConfig, &srcCfg)
	}
	if srcCfg == nil {
		srcCfg = map[string]any{}
	}
	var anchors any
	if len(row.Anchors) > 0 {
		_ = json.Unmarshal(row.Anchors, &anchors)
	}
	if anchors == nil {
		anchors = make([]any, 0, 0)
	}
	attr, _ := dataproducts.ParseAttributeSchema(row.AttributeSchema)
	m := map[string]any{
		"id":                row.ID,
		"name":              row.Name,
		"display_name":      row.DisplayName,
		"description":       pgJSONText(row.Description),
		"version":           row.Version,
		"status":            row.Status,
		"kind":              row.Kind,
		"owner_function":    pgJSONText(row.OwnerFunction),
		"formula":           pgJSONText(row.Formula),
		"grain":             pgJSONText(row.Grain),
		"anchors":           anchors,
		"source_type":       row.SourceType,
		"source_config":     srcCfg,
		"knowledge_id":      row.KnowledgeID,
		"pii_handling":      pgJSONText(row.PiiHandling),
		"quality_rules":     qualityRules,
		"last_checked_at":   pgJSONTime(row.LastCheckedAt),
		"validation_status": row.ValidationStatus,
		"attribute_schema":  attr,
		"records_enabled":   row.RecordsEnabled,
		"records_relation":  pgJSONText(row.RecordsRelation),
		"product_key":       pgJSONText(row.ProductKey),
		"created_at":        pgJSONTime(row.CreatedAt),
		"updated_at":        pgJSONTime(row.UpdatedAt),
	}
	var pending any
	if len(row.PendingFields) > 0 {
		_ = json.Unmarshal(row.PendingFields, &pending)
	}
	if pending == nil {
		pending = []any{}
	}
	m["pending_fields"] = pending
	dpExtraFields(m, row)
	if row.OwnerUserID.Valid {
		m["owner_user_id"] = row.OwnerUserID.UUID
	}
	if row.KnowledgeID.Valid {
		m["knowledge_id"] = row.KnowledgeID.UUID
	}
	return m
}

// ListAllDataProductsForPicker GET /api/v1/knowledge/catalog/products
// Lists every data product regardless of knowledge for the agent binding
// picker and the global catalog view. Admins only.
func ListAllDataProductsForPicker(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	var kid uuid.NullUUID
	if s := strings.TrimSpace(r.URL.Query().Get("knowledge_id")); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid knowledge_id")
			return
		}
		kid = uuid.NullUUID{UUID: id, Valid: true}
	}
	var status pgtype.Text
	if s := strings.TrimSpace(r.URL.Query().Get("status")); s != "" {
		status = pgtype.Text{String: s, Valid: true}
	}
	var hasPending pgtype.Bool
	switch strings.TrimSpace(r.URL.Query().Get("has_pending")) {
	case "1", "true", "yes":
		hasPending = pgtype.Bool{Bool: true, Valid: true}
	}
	dps, err := q.ListDataProductsFiltered(ctx, db.ListDataProductsFilteredParams{
		KnowledgeID: kid,
		Status:      status,
		HasPending:  hasPending,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/catalog", err)
		return
	}
	items := make([]map[string]any, 0, len(dps))
	for _, dp := range dps {
		items = append(items, dataProductToMap(dp))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"data_products": items,
		"items":         items,
	})
}

// parseDataProductFilter reads status, knowledge_id, has_pending query params.
func parseDataProductFilter(r *http.Request) (db.ListDataProductsFilteredParams, error) {
	var p db.ListDataProductsFilteredParams
	qs := r.URL.Query()
	if v := strings.TrimSpace(qs.Get("status")); v != "" {
		switch v {
		case "draft", "suggested", "in_review", "production", "published", "deprecated", "archived", "rejected":
			p.Status = pgtype.Text{String: v, Valid: true}
		default:
			return p, errors.New("invalid status")
		}
	}
	if v := strings.TrimSpace(qs.Get("knowledge_id")); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return p, errors.New("invalid knowledge_id")
		}
		p.KnowledgeID = uuid.NullUUID{UUID: id, Valid: true}
	}
	if v := strings.TrimSpace(qs.Get("has_pending")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return p, errors.New("invalid has_pending")
		}
		p.HasPending = pgtype.Bool{Bool: b, Valid: true}
	}
	return p, nil
}

// ListAllGlossaryForPicker GET /api/v1/knowledge/catalog/glossary
// Lists production glossary terms for agent binding.
func ListAllGlossaryForPicker(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	rows, err := q.ListProductionGlossary(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/catalog", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"glossary": rows,
		"items":    rows,
	})
}

// GetDataProduct GET /api/v1/knowledge/catalog/products/{id}
func GetDataProduct(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	id, err := uuid.Parse(chi.URLParam(r, "pid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	row, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dataProductToMap(row))
}

// CertifyDataProduct POST /api/v1/knowledge/catalog/products/{id}/certify
// Runs the CertifyGate and promotes to production when the contract is met.
// The response always includes the gate checklist so the admin sees exactly
// what is missing when it does not pass.
func CertifyDataProduct(w http.ResponseWriter, r *http.Request) {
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
	if !dataproducts.StatusIsCertifiable(dp.Status) {
		httpx.WriteError(w, http.StatusConflict, "data product status cannot be certified")
		return
	}

	// Linked PII: any PII registry rows scoped to this knowledge.
	hasPii := false
	if dp.KnowledgeID.Valid {
		piis, perr := q.ListPiiRegistryByKnowledge(ctx, dp.KnowledgeID)
		if perr == nil && len(piis) > 0 {
			hasPii = true
		}
	}

	qrules := dataproducts.ParseQualityRules(dp.QualityRules)
	var anchors any
	if len(dp.Anchors) > 0 {
		_ = json.Unmarshal(dp.Anchors, &anchors)
	}
	attrSchema, _ := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
	glossCount, _ := q.CountProductionGlossaryByDataProduct(ctx, uuid.NullUUID{UUID: dp.ID, Valid: true})
	gate := dataproducts.CertifyGate(dataproducts.CertifyInput{
		Kind:                    dp.Kind,
		Formula:                 pgTextOrEmpty(dp.Formula),
		Grain:                   pgTextOrEmpty(dp.Grain),
		OwnerFunction:           pgTextOrEmpty(dp.OwnerFunction),
		QualityRules:            qrules,
		HasLinkedPii:            hasPii,
		RequireQualityRules:     true,
		RequireReconciliationOk: false,
		RequireOntologyShape:    true,
		Anchors:                 anchors,
		EntityLabel:             dp.Kind,
		RecordsEnabled:          dp.RecordsEnabled,
		AttributeSchema:         attrSchema,
		RequireAttrSchema:       dp.RecordsEnabled,
		HasGlossaryLink:         glossCount > 0,
	})

	status := "in_review"
	if gate.Passed {
		status = "production"
	}
	up, uerr := q.UpdateDataProductCertify(ctx, db.UpdateDataProductCertifyParams{
		ID:               dp.ID,
		Status:           status,
		ValidationStatus: dp.ValidationStatus,
		OwnerFunction:    dp.OwnerFunction,
	})
	if uerr != nil {
		httpx.WriteInternalError(w, "handlers/certify", uerr)
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action: "data_product.certify", ResourceType: "data_product",
		ResourceID: dp.ID.String(), ResourceName: dp.Name,
		Summary: "certify gate " + map[bool]string{true: "passed", false: "failed"}[gate.Passed],
		Detail: map[string]any{
			"passed":        gate.Passed,
			"hard_failures": gate.HardFailures,
			"status":        status,
			"kind":          dp.Kind,
		},
	})
	if gate.Passed && dp.RecordsEnabled {
		relName := dataproducts.SanitizeRelationName(dp.Name)
		if dp.RecordsRelation.Valid && dp.RecordsRelation.String != "" {
			relName = relationLeaf(dp.RecordsRelation.String)
		} else if ok, _ := dataproducts.RelationExists(ctx, db.Pool, relName); ok {
			relName = dataproducts.SanitizeRelationName(dp.Name + "_" + dp.ID.String()[:8])
		}
		if err := dataproducts.CreateRecordsTable(ctx, db.Pool, relName, attrSchema); err != nil {
			httpx.WriteInternalError(w, "handlers/certify-ddl", err)
			return
		}
		fullRel := "gratia_records." + relName
		up, uerr = q.UpdateDataProductRecordsRelation(ctx, db.UpdateDataProductRecordsRelationParams{
			ID:              dp.ID,
			RecordsRelation: pgtype.Text{String: fullRel, Valid: true},
			Status:          pgtype.Text{String: "production", Valid: true},
		})
		if uerr != nil {
			httpx.WriteInternalError(w, "handlers/certify-rel", uerr)
			return
		}
		if dp.KnowledgeID.Valid {
			_, _ = q.UpsertKnowledgeDataProductLink(ctx, db.UpsertKnowledgeDataProductLinkParams{
				KnowledgeID:          dp.KnowledgeID.UUID,
				DataProductID:        dp.ID,
				MaterializeOnReindex: true,
			})
			// Fill rows now; later reindexes refresh when mat:on.
			if _, merr := enqueueMaterializeRecords(ctx, q, dp.ID, &dp.KnowledgeID.UUID); merr != nil {
				log.Printf("[certify] enqueue materialize dp=%s: %v", dp.ID, merr)
			}
		}
	}
	if gate.Passed && dp.KnowledgeID.Valid {
		_ = discovery.MaybeMaterializeGraphEntity(ctx, q, dp.KnowledgeID.UUID, dp.Kind, dp.DisplayName, dp.Name)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"data_product": dataProductToMap(up),
		"gate":         gate,
	})
}

// PatchDataProductMetricContract PATCH /api/v1/knowledge/catalog/products/{pid}/metric-contract
// Updates formula/grain/anchors/owner on a certifiable data product (metric harden P1).
func PatchDataProductMetricContract(w http.ResponseWriter, r *http.Request) {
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
	if !dataproducts.StatusIsCertifiable(dp.Status) {
		httpx.WriteError(w, http.StatusConflict, "data product status cannot be edited")
		return
	}
	var req struct {
		Formula       *string `json:"formula"`
		Grain         *string `json:"grain"`
		Anchors       any     `json:"anchors"`
		OwnerFunction *string `json:"owner_function"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	params := db.UpdateDataProductMetricContractParams{ID: id}
	if req.Formula != nil {
		params.Formula = pgtype.Text{String: strings.TrimSpace(*req.Formula), Valid: true}
	}
	if req.Grain != nil {
		params.Grain = pgtype.Text{String: strings.TrimSpace(*req.Grain), Valid: true}
	}
	if req.OwnerFunction != nil {
		params.OwnerFunction = pgtype.Text{String: strings.TrimSpace(*req.OwnerFunction), Valid: true}
	}
	if req.Anchors != nil {
		raw, merr := json.Marshal(req.Anchors)
		if merr != nil {
			httpx.WriteError(w, http.StatusBadRequest, "anchors must be JSON")
			return
		}
		params.Anchors = raw
	}
	up, uerr := q.UpdateDataProductMetricContract(ctx, params)
	if uerr != nil {
		httpx.WriteInternalError(w, "handlers/metric-contract", uerr)
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action: "data_product.metric_contract", ResourceType: "data_product",
		ResourceID: id.String(), ResourceName: up.Name,
		Summary: "updated metric contract fields",
		Detail: map[string]any{
			"kind":    up.Kind,
			"formula": pgTextOrEmpty(up.Formula),
			"grain":   pgTextOrEmpty(up.Grain),
		},
	})
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"data_product": dataProductToMap(up),
	})
}

// UpdateDataProductQualityRules PATCH /api/v1/knowledge/catalog/products/{id}/quality
// Replaces quality_rules and re-runs the QualityCheckJob for that product.
func UpdateDataProductQualityRules(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	id, err := uuid.Parse(chi.URLParam(r, "pid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req struct {
		QualityRules json.RawMessage `json:"quality_rules,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	var rules any
	if len(req.QualityRules) > 0 && string(req.QualityRules) != "null" {
		if err := json.Unmarshal(req.QualityRules, &rules); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "quality_rules must be valid JSON")
			return
		}
	}
	qrRaw, nerr := dataproducts.NormalizeQualityRules(rules)
	if nerr != nil {
		httpx.WriteError(w, http.StatusBadRequest, nerr.Error())
		return
	}
	up, uerr := q.UpdateDataProductQuality(ctx, db.UpdateDataProductQualityParams{
		ID:               id,
		QualityRules:     qrRaw,
		LastCheckedAt:    pgtype.Timestamptz{Valid: false},
		ValidationStatus: pgtype.Text{Valid: false},
	})
	if uerr != nil {
		httpx.WriteInternalError(w, "handlers/quality", uerr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"data_product": dataProductToMap(up),
	})
}

// pgTextOrEmpty returns the text value or empty string for a nullable text.
func pgTextOrEmpty(t pgtype.Text) string {
	if t.Valid {
		return t.String
	}
	return ""
}

// ListDataLineage GET /api/v1/knowledge/catalog/products/{id}/lineage
func ListDataLineage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	id, err := uuid.Parse(chi.URLParam(r, "pid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if _, err := q.GetDataProductByID(ctx, id); err != nil {
		http.NotFound(w, r)
		return
	}
	rows, err := q.ListDataLineageByDataProduct(ctx, id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/lineage", err)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, l := range rows {
		items = append(items, dataLineageToMap(l))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// ListDataLineageByKnowledge GET /api/v1/knowledge/{id}/lineage
func ListDataLineageByKnowledge(w http.ResponseWriter, r *http.Request) {
	knowledgeID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if _, err := q.GetKnowledgeByID(ctx, knowledgeID); err != nil {
		http.NotFound(w, r)
		return
	}
	rows, err := q.ListDataLineageByKnowledge(ctx, uuid.NullUUID{UUID: knowledgeID, Valid: true})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/lineage", err)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, l := range rows {
		items = append(items, dataLineageToMap(l))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func dataLineageToMap(row db.GratiaDataLineage) map[string]any {
	m := map[string]any{
		"id":              row.ID,
		"data_product_id": row.DataProductID,
		"source_type":     row.SourceType,
		"source_name":     pgJSONText(row.SourceName),
		"transform":       pgJSONText(row.Transform),
		"created_at":      pgJSONTime(row.CreatedAt),
	}
	if row.SourceID.Valid {
		m["source_id"] = row.SourceID.UUID
	}
	return m
}

func parseKnowledgeFindingIDs(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	knowledgeID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return uuid.Nil, uuid.Nil, false
	}
	findingID, err := uuid.Parse(chi.URLParam(r, "fid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid finding id")
		return uuid.Nil, uuid.Nil, false
	}
	return knowledgeID, findingID, true
}

func validateFindingStatusTransition(from, to string) error {
	return discovery.ValidateFindingStatusTransition(from, to)
}

func findingToMap(row db.GratiaDiscoveryFinding) map[string]any {
	var payload any
	if len(row.Payload) > 0 {
		_ = json.Unmarshal(row.Payload, &payload)
	}
	if payload == nil {
		payload = map[string]any{}
	}
	var evidence any
	if len(row.Evidence) > 0 {
		_ = json.Unmarshal(row.Evidence, &evidence)
	}
	if evidence == nil {
		evidence = map[string]any{}
	}
	m := map[string]any{
		"id":             row.ID,
		"knowledge_id":   row.KnowledgeID,
		"finding_type":   row.FindingType,
		"status":         row.Status,
		"payload":        payload,
		"evidence":       evidence,
		"confidence":     row.Confidence,
		"detected_by":    row.DetectedBy,
		"fingerprint":    row.Fingerprint,
		"owner_function": pgJSONText(row.OwnerFunction),
		"pii_handling":   pgJSONText(row.PiiHandling),
		"created_at":     pgJSONTime(row.CreatedAt),
		"updated_at":     pgJSONTime(row.UpdatedAt),
	}
	if row.RunID.Valid {
		m["run_id"] = row.RunID.UUID
	}
	if row.DocumentID.Valid {
		m["document_id"] = row.DocumentID.UUID
	}
	if row.PromotedTo.Valid {
		m["promoted_to"] = row.PromotedTo.UUID
	}
	return m
}
