package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"gratia/internal/auth"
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
	if !discovery.ProfileRunsDiscovery(k.DiscoveryProfile) {
		httpx.WriteError(w, http.StatusBadRequest, "discovery_profile is off; set Data Intelligence to Light, Standard, or Deep first")
		return
	}
	if err := knowledgesvc.EnqueueDiscoverKnowledge(ctx, q, knowledgeID, k.DiscoveryProfile, "manual"); err != nil {
		httpx.WriteInternalError(w, "handlers/discovery", err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{
		"queued":       true,
		"knowledge_id": knowledgeID,
		"profile":      k.DiscoveryProfile,
	})
}

// ListKnowledgeCatalog GET /api/v1/knowledge/{id}/catalog
// Returns production data products, glossary terms, and PII registry rows
// promoted from this knowledge's discovery findings.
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
	dps, err := q.ListProductionDataProductsByKnowledge(ctx, kid)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/catalog", err)
		return
	}
	gloss, err := q.ListProductionGlossaryByKnowledge(ctx, kid)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/catalog", err)
		return
	}
	piis, err := q.ListPiiRegistryByKnowledge(ctx, kid)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/catalog", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"data_products": dps,
		"glossary":      gloss,
		"pii_registry":  piis,
	})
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
	switch to {
	case "suggested", "in_review", "validated", "rejected":
	default:
		return errFindingStatus
	}
	if from == to {
		return nil
	}
	// Allow any non-terminal → any; validated/rejected can reopen to in_review only.
	switch from {
	case "validated", "rejected":
		if to != "in_review" && to != "suggested" {
			return errFindingStatusLocked
		}
	}
	return nil
}

type findingStatusError string

func (e findingStatusError) Error() string { return string(e) }

const (
	errFindingStatus       findingStatusError = "status must be suggested|in_review|validated|rejected"
	errFindingStatusLocked findingStatusError = "validated/rejected findings can only move to in_review or suggested"
)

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
