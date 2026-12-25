package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// policyDP parses the {id} path param; validation, ACL, persistence and audit
// live in dataproducts (shared with the platform assistant tools).
func policyDP(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return id, false
	}
	return id, true
}

func writePolicyError(w http.ResponseWriter, r *http.Request, where string, err error) {
	var ve *dataproducts.PolicyValidationError
	switch {
	case errors.Is(err, dataproducts.ErrPolicyDPNotFound):
		http.NotFound(w, r)
	case errors.Is(err, dataproducts.ErrPolicyRestricted):
		httpx.WriteError(w, http.StatusForbidden, "resource restricted")
	case errors.As(err, &ve):
		httpx.WriteError(w, http.StatusBadRequest, ve.Msg)
	default:
		httpx.WriteInternalError(w, where, err)
	}
}

// GetDataProductRowRules GET /api/v1/data-products/{id}/row-rules
func GetDataProductRowRules(w http.ResponseWriter, r *http.Request) {
	id, ok := policyDP(w, r)
	if !ok {
		return
	}
	items, err := dataproducts.GetDPRowRules(r.Context(), db.Pool, db.New(db.Pool), id)
	if err != nil {
		writePolicyError(w, r, "handlers/dp-row-rules-get", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data_product_id": id.String(), "rules": items})
}

// PutDataProductRowRules PUT /api/v1/data-products/{id}/row-rules
func PutDataProductRowRules(w http.ResponseWriter, r *http.Request) {
	id, ok := policyDP(w, r)
	if !ok {
		return
	}
	q := db.New(db.Pool)
	if _, err := dataproducts.LoadPolicyDP(r.Context(), q, id); err != nil {
		writePolicyError(w, r, "handlers/dp-row-rules-put", err)
		return
	}
	var req struct {
		Rules []dataproducts.RowRuleDTO `json:"rules"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	items, err := dataproducts.ReplaceDPRowRules(r.Context(), db.Pool, q, id, req.Rules)
	if err != nil {
		writePolicyError(w, r, "handlers/dp-row-rules-put", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data_product_id": id.String(), "rules": items})
}

// GetDataProductPII GET /api/v1/data-products/{id}/pii
func GetDataProductPII(w http.ResponseWriter, r *http.Request) {
	id, ok := policyDP(w, r)
	if !ok {
		return
	}
	entries, err := dataproducts.GetDPMergedPII(r.Context(), db.Pool, db.New(db.Pool), id)
	if err != nil {
		writePolicyError(w, r, "handlers/dp-pii-get", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data_product_id": id.String(), "entries": entries})
}

// PutDataProductPII PUT /api/v1/data-products/{id}/pii
func PutDataProductPII(w http.ResponseWriter, r *http.Request) {
	id, ok := policyDP(w, r)
	if !ok {
		return
	}
	q := db.New(db.Pool)
	if _, err := dataproducts.LoadPolicyDP(r.Context(), q, id); err != nil {
		writePolicyError(w, r, "handlers/dp-pii-put", err)
		return
	}
	var req struct {
		Entries []dataproducts.PIIEntryDTO `json:"entries"`
		Merge   bool                       `json:"merge,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	entries, err := dataproducts.SetDPRegistryPII(r.Context(), db.Pool, q, id, req.Entries, req.Merge)
	if err != nil {
		writePolicyError(w, r, "handlers/dp-pii-put", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data_product_id": id.String(), "entries": entries})
}
