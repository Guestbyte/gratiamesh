package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/httpx"
	"gratia/internal/knowledgesvc"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type CreateKnowledgeCollectionRequest struct {
	Name           string `json:"name"`
	Description    string `json:"description,omitempty"`
	SourceType     string `json:"source_type"` // files | s3
	S3Prefix       string `json:"s3_prefix,omitempty"`
	S3Bucket       string `json:"s3_bucket,omitempty"`
	EmbeddingLLMID string `json:"embedding_llm_id"`
}

type KnowledgeDetailResponse struct {
	db.GratiaKnowledge
	DocumentCount int64                        `json:"document_count"`
	AgentCount    int64                        `json:"agent_count"`
	Documents     []db.GratiaKnowledgeDocument `json:"documents,omitempty"`
}

func CreateKnowledgeCollection(w http.ResponseWriter, r *http.Request) {
	var req CreateKnowledgeCollectionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name required")
		return
	}
	sourceType := strings.TrimSpace(req.SourceType)
	if sourceType == "" {
		sourceType = "files"
	}
	if sourceType != "files" && sourceType != "s3" {
		httpx.WriteError(w, http.StatusBadRequest, "source_type must be files or s3")
		return
	}
	if sourceType == "s3" && strings.TrimSpace(req.S3Prefix) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "s3_prefix required for s3 knowledge")
		return
	}
	embeddingLLMID, err := uuid.Parse(strings.TrimSpace(req.EmbeddingLLMID))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "embedding_llm_id required (UUID of an embeddings LLM)")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	if err := embedding.ValidateEmbeddingLLMID(ctx, queries, embeddingLLMID); err != nil {
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
		return
	}
	k, err := queries.CreateKnowledgeCollection(ctx, db.CreateKnowledgeCollectionParams{
		Name:           req.Name,
		Description:    pgtype.Text{String: req.Description, Valid: req.Description != ""},
		SourceType:     sourceType,
		S3Prefix:       pgtype.Text{String: strings.Trim(strings.TrimSpace(req.S3Prefix), "/"), Valid: req.S3Prefix != ""},
		S3Bucket:       pgtype.Text{String: strings.TrimSpace(req.S3Bucket), Valid: req.S3Bucket != ""},
		EmbeddingLLMID: uuid.NullUUID{UUID: embeddingLLMID, Valid: true},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_collections", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(k)
}

func GetKnowledgeDetail(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	k, err := queries.GetKnowledgeByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	docs, _ := queries.ListKnowledgeDocuments(ctx, id)
	count, _ := queries.CountKnowledgeDocuments(ctx, id)

	// Count agents referencing this knowledge via pgx (sqlc passes []uuid.UUID
	// which pgx may mis-cast to jsonb for ANY($1) when the column is uuid[]).
	var agentCount int64
	row := db.Pool.QueryRow(ctx, "SELECT COUNT(*) FROM gratia.agents WHERE $1 = ANY(knowledge_ids)", id)
	_ = row.Scan(&agentCount)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(KnowledgeDetailResponse{
		GratiaKnowledge: k,
		DocumentCount:   count,
		AgentCount:      agentCount,
		Documents:       docs,
	})
}

func SyncKnowledgeS3(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	res, err := knowledgesvc.SyncFromS3Prefix(ctx, queries, id, 100)
	if err != nil {
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}
