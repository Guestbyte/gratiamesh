package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/storage"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type CreateKnowledgeRequest struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	SourceType  string `json:"source_type,omitempty"`
	S3Prefix    string `json:"s3_prefix,omitempty"`
	S3Bucket    string `json:"s3_bucket,omitempty"`
}

func ListKnowledge(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)

	knowledge, err := queries.ListKnowledge(ctx, db.ListKnowledgeParams{
		Limit:  100,
		Offset: 0,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(knowledge)
}

func CreateKnowledge(w http.ResponseWriter, r *http.Request) {
	CreateKnowledgeCollection(w, r)
}

func GetKnowledge(w http.ResponseWriter, r *http.Request) {
	GetKnowledgeDetail(w, r)
}

func UpdateKnowledge(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req CreateKnowledgeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	k, err := queries.UpdateKnowledge(ctx, db.UpdateKnowledgeParams{
		ID:          id,
		Name:        req.Name,
		Description: pgtype.Text{String: req.Description, Valid: req.Description != ""},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(k)
}

func DeleteKnowledge(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	storageKey, err := queries.DeleteKnowledge(ctx, id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge", err)
		return
	}
	if storageKey.Valid && storageKey.String != "" {
		_ = storage.Default().Delete(ctx, storageKey.String)
	}
	docs, _ := queries.ListKnowledgeDocuments(ctx, id)
	for _, d := range docs {
		if d.StorageKey.Valid && d.StorageKey.String != "" {
			_ = storage.Default().Delete(ctx, d.StorageKey.String)
		}
	}
	_ = storage.DeletePrefix(ctx, storage.Default(), storage.PrefixKnowledge+"/"+id.String())

	w.WriteHeader(http.StatusNoContent)
}
