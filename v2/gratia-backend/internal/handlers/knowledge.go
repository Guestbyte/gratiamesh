package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/httpx"
	"gratia/internal/knowledgesvc"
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

// UpdateKnowledgeRequest is the body accepted by PUT /api/v1/knowledge/{id}.
// Only metadata fields are mutable here; documents/source are managed via
// dedicated endpoints. embedding_llm_id can be changed and triggers a
// synchronous full reindex when it differs from the existing value.
type UpdateKnowledgeRequest struct {
	Name           string `json:"name"`
	Description    string `json:"description,omitempty"`
	EmbeddingLLMID string `json:"embedding_llm_id,omitempty"`
}

// UpdateKnowledgeResponse extends the knowledge row with reindex feedback.
type UpdateKnowledgeResponse struct {
	db.GratiaKnowledge
	Reindexed        bool   `json:"reindexed"`
	EmbeddingWarning string `json:"embedding_warning,omitempty"`
}

func ListKnowledge(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)

	items, err := queries.ListKnowledge(ctx, db.ListKnowledgeParams{
		Limit:  100,
		Offset: 0,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge", err)
		return
	}

	// Enrich with per-collection agent counts via a single query.
	rows, err := db.Pool.Query(ctx,
		"SELECT unnest(knowledge_ids) AS kid, COUNT(*) FROM gratia.agents GROUP BY kid")
	agentCounts := make(map[uuid.UUID]int64)
	if err == nil {
		for rows.Next() {
			var kid uuid.UUID
			var c int64
			if err := rows.Scan(&kid, &c); err == nil {
				agentCounts[kid] += c
			}
		}
		rows.Close()
	}

	resp := make([]map[string]interface{}, len(items))
	for i, k := range items {
		m := map[string]interface{}{
			"id":                 k.ID,
			"name":               k.Name,
			"description":        k.Description,
			"source_type":        k.SourceType,
			"s3_prefix":          k.S3Prefix,
			"s3_bucket":          k.S3Bucket,
			"status":             k.Status,
			"embedding_llm_id":   k.EmbeddingLLMID,
			"created_at":         k.CreatedAt,
			"updated_at":         k.UpdatedAt,
			"document_count":     0,
			"agent_count":        agentCounts[k.ID],
		}
		resp[i] = m
	}

	// Batch document counts.
	if len(items) > 0 {
		ids := make([]uuid.UUID, len(items))
		for i, k := range items {
			ids[i] = k.ID
		}
		rows2, err := db.Pool.Query(ctx,
			"SELECT knowledge_id, COUNT(*) FROM gratia.knowledge_documents WHERE knowledge_id = ANY($1) GROUP BY knowledge_id",
			ids)
		if err == nil {
			for rows2.Next() {
				var kid uuid.UUID
				var c int64
				if err := rows2.Scan(&kid, &c); err == nil {
					for i := range resp {
						if items[i].ID == kid {
							resp[i]["document_count"] = c
							break
						}
					}
				}
			}
			rows2.Close()
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func CreateKnowledge(w http.ResponseWriter, r *http.Request) {
	CreateKnowledgeCollection(w, r)
}

func GetKnowledge(w http.ResponseWriter, r *http.Request) {
	GetKnowledgeDetail(w, r)
}

// UpdateKnowledge edits the metadata of an existing knowledge collection.
// It preserves source_type/s3_*/status/extracted_text (those are managed by
// upload/sync/reindex flows). When embedding_llm_id changes, the collection
// is fully reindexed synchronously so vector dimensions stay consistent.
func UpdateKnowledge(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req UpdateKnowledgeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name required")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	current, err := queries.GetKnowledgeByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	embeddingLLMID := current.EmbeddingLLMID
	embeddingChanged := false
	if trimmed := strings.TrimSpace(req.EmbeddingLLMID); trimmed != "" {
		newID, err := uuid.Parse(trimmed)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "embedding_llm_id must be a UUID")
			return
		}
		if !current.EmbeddingLLMID.Valid || current.EmbeddingLLMID.UUID != newID {
			if err := embedding.ValidateEmbeddingLLMID(ctx, queries, newID); err != nil {
				httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
				return
			}
			embeddingLLMID = uuid.NullUUID{UUID: newID, Valid: true}
			embeddingChanged = true
		}
	}

	k, err := queries.UpdateKnowledgeCollection(ctx, db.UpdateKnowledgeCollectionParams{
		ID:             id,
		Name:           req.Name,
		Description:    pgtype.Text{String: req.Description, Valid: req.Description != ""},
		SourceType:     current.SourceType,
		S3Prefix:       current.S3Prefix,
		S3Bucket:       current.S3Bucket,
		EmbeddingLLMID: embeddingLLMID,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge", err)
		return
	}

	resp := UpdateKnowledgeResponse{GratiaKnowledge: k}
	if embeddingChanged {
		if reErr := knowledgesvc.ReindexKnowledge(ctx, queries, id); reErr != nil {
			if errors.Is(reErr, knowledgesvc.ErrEmbeddingUnavailable) {
				resp.EmbeddingWarning = friendlyEmbeddingError(reErr)
			} else {
				httpx.WriteErrorFromErr(w, http.StatusUnprocessableEntity, reErr)
				return
			}
		}
		resp.Reindexed = true
		if refreshed, err := queries.GetKnowledgeByID(ctx, id); err == nil {
			resp.GratiaKnowledge = refreshed
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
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
