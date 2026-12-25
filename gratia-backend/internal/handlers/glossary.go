package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// glossaryStoreFn allows unit tests to swap the persistence store without a live DB.
var glossaryStoreFn = func() (dataproducts.GlossaryStore, *db.Queries) {
	q := db.New(db.Pool)
	return q, q
}

func currentApproverID(ctx context.Context) uuid.NullUUID {
	if us, err := auth.CurrentUserID(ctx); err == nil {
		if uid, perr := uuid.Parse(us); perr == nil {
			return uuid.NullUUID{UUID: uid, Valid: true}
		}
	}
	return uuid.NullUUID{}
}

func writeGlossaryErr(w http.ResponseWriter, src string, err error) {
	switch {
	case errors.Is(err, dataproducts.ErrGlossaryNotFound):
		httpx.WriteError(w, http.StatusNotFound, "glossary term not found")
	case errors.Is(err, dataproducts.ErrGlossaryInvalid):
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, dataproducts.ErrGlossaryConflict):
		httpx.WriteError(w, http.StatusConflict, err.Error())
	default:
		httpx.WriteInternalError(w, src, err)
	}
}

func recordGlossaryAudit(ctx context.Context, q *db.Queries, action, id, summary string) {
	if q == nil {
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action:       action,
		ResourceType: "glossary",
		ResourceID:   id,
		Summary:      summary,
	})
}

// ListGlossary GET /api/v1/knowledge/catalog/glossary
// Defaults to status=production for backward compatibility with agent pickers.
// Pass ?status=all|draft|in_review|production|deprecated and/or ?knowledge_id=<uuid>.
func ListGlossary(w http.ResponseWriter, r *http.Request) {
	store, _ := glossaryStoreFn()
	rows, err := dataproducts.ListGlossary(r.Context(), store, dataproducts.GlossaryListFilter{
		Status:      r.URL.Query().Get("status"),
		KnowledgeID: r.URL.Query().Get("knowledge_id"),
	})
	if err != nil {
		writeGlossaryErr(w, "handlers/glossary-list", err)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, dataproducts.GlossaryToMap(row))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"glossary": items,
		"items":    items,
	})
}

// GetGlossary GET /api/v1/knowledge/catalog/glossary/{gid}
func GetGlossary(w http.ResponseWriter, r *http.Request) {
	gid, err := uuid.Parse(chi.URLParam(r, "gid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	store, _ := glossaryStoreFn()
	row, err := dataproducts.GetGlossary(r.Context(), store, gid)
	if err != nil {
		writeGlossaryErr(w, "handlers/glossary-get", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dataproducts.GlossaryToMap(row))
}

// CreateGlossary POST /api/v1/knowledge/catalog/glossary
func CreateGlossary(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Term          string   `json:"term"`
		Definition    string   `json:"definition"`
		Synonyms      []string `json:"synonyms"`
		Context       *string  `json:"context"`
		OwnerFunction *string  `json:"owner_function"`
		KnowledgeID   *string  `json:"knowledge_id"`
		DataProductID *string  `json:"data_product_id"`
		Status        string   `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	ctx := r.Context()
	store, q := glossaryStoreFn()
	row, err := dataproducts.CreateGlossary(ctx, store, dataproducts.GlossaryCreateInput{
		Term:          req.Term,
		Definition:    req.Definition,
		Synonyms:      req.Synonyms,
		Context:       req.Context,
		OwnerFunction: req.OwnerFunction,
		KnowledgeID:   req.KnowledgeID,
		DataProductID: req.DataProductID,
		Status:        req.Status,
	}, currentApproverID(ctx))
	if err != nil {
		writeGlossaryErr(w, "handlers/glossary-create", err)
		return
	}
	recordGlossaryAudit(ctx, q, "glossary.create", row.ID.String(), "created glossary term "+row.Term)
	httpx.WriteJSON(w, http.StatusCreated, dataproducts.GlossaryToMap(row))
}

// UpdateGlossary PATCH /api/v1/knowledge/catalog/glossary/{gid}
func UpdateGlossary(w http.ResponseWriter, r *http.Request) {
	gid, err := uuid.Parse(chi.URLParam(r, "gid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req struct {
		Term          *string   `json:"term"`
		Definition    *string   `json:"definition"`
		Synonyms      *[]string `json:"synonyms"`
		Context       *string   `json:"context"`
		OwnerFunction *string   `json:"owner_function"`
		KnowledgeID   *string   `json:"knowledge_id"`
		DataProductID *string   `json:"data_product_id"`
		Status        *string   `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	ctx := r.Context()
	store, q := glossaryStoreFn()
	row, err := dataproducts.UpdateGlossary(ctx, store, gid, dataproducts.GlossaryPatchInput{
		Term:          req.Term,
		Definition:    req.Definition,
		Synonyms:      req.Synonyms,
		Context:       req.Context,
		OwnerFunction: req.OwnerFunction,
		KnowledgeID:   req.KnowledgeID,
		DataProductID: req.DataProductID,
		Status:        req.Status,
	}, currentApproverID(ctx))
	if err != nil {
		writeGlossaryErr(w, "handlers/glossary-update", err)
		return
	}
	recordGlossaryAudit(ctx, q, "glossary.update", row.ID.String(), "updated glossary term "+row.Term)
	httpx.WriteJSON(w, http.StatusOK, dataproducts.GlossaryToMap(row))
}

// PublishGlossary POST /api/v1/knowledge/catalog/glossary/{gid}/publish
func PublishGlossary(w http.ResponseWriter, r *http.Request) {
	gid, err := uuid.Parse(chi.URLParam(r, "gid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req struct {
		Definition    *string   `json:"definition"`
		Synonyms      *[]string `json:"synonyms"`
		OwnerFunction *string   `json:"owner_function"`
		Context       *string   `json:"context"`
		DataProductID *string   `json:"data_product_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	prod := "production"
	ctx := r.Context()
	store, q := glossaryStoreFn()
	row, err := dataproducts.UpdateGlossary(ctx, store, gid, dataproducts.GlossaryPatchInput{
		Definition:    req.Definition,
		Synonyms:      req.Synonyms,
		OwnerFunction: req.OwnerFunction,
		Context:       req.Context,
		DataProductID: req.DataProductID,
		Status:        &prod,
	}, currentApproverID(ctx))
	if err != nil {
		writeGlossaryErr(w, "handlers/glossary-publish", err)
		return
	}
	recordGlossaryAudit(ctx, q, "glossary.publish", gid.String(), "published glossary term "+row.Term)
	httpx.WriteJSON(w, http.StatusOK, dataproducts.GlossaryToMap(row))
}

// DeleteGlossary DELETE /api/v1/knowledge/catalog/glossary/{gid}
func DeleteGlossary(w http.ResponseWriter, r *http.Request) {
	gid, err := uuid.Parse(chi.URLParam(r, "gid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	store, q := glossaryStoreFn()
	deleted, err := dataproducts.DeleteGlossary(ctx, store, gid)
	if err != nil {
		writeGlossaryErr(w, "handlers/glossary-delete", err)
		return
	}
	recordGlossaryAudit(ctx, q, "glossary.delete", gid.String(), "deleted glossary term "+deleted.Term)
	w.WriteHeader(http.StatusNoContent)
}
