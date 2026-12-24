package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/httpx"
	"gratia/internal/repository/vectorrepo"
	"gratia/internal/resourceacl"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type SearchKnowledgeRequest struct {
	Query string `json:"query"`
	TopK  int    `json:"top_k,omitempty"`
}

type SearchChunkHit struct {
	ID          uuid.UUID `json:"id"`
	KnowledgeID uuid.UUID `json:"knowledge_id"`
	Content     string    `json:"content"`
	Score       float64   `json:"score"`
}

func SearchKnowledge(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	knowledgeID, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req SearchKnowledgeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Query == "" {
		httpx.WriteError(w, http.StatusBadRequest, "query required")
		return
	}
	topK := req.TopK
	if topK <= 0 {
		topK = 10
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	ownerID, allowed := requireKnowledgeReadAccess(w, r, queries, knowledgeID)
	if !allowed {
		return
	}
	spec, err := embedding.ResolveForKnowledgeID(ctx, queries, knowledgeID)
	if err != nil {
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
		return
	}
	if db.Pool == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "embedder not configured")
		return
	}
	emb, err := embedding.NewEmbedderForKnowledge(ctx, queries, knowledgeID, spec)
	if err != nil || emb == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "embedder not configured")
		return
	}
	qvec, err := emb.Embed(ctx, req.Query)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_search", err)
		return
	}
	docGroups, bypassDocACL, err := resourceacl.DocACLScope(ctx, queries, ownerID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_search", err)
		return
	}
	vec := vectorrepo.NewVectorRepo(db.Pool)
	chunks, err := vec.SearchHybridChunksWithDocACL(ctx, qvec, spec.StorageKey, []uuid.UUID{knowledgeID}, req.Query, topK, docGroups, bypassDocACL)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_search", err)
		return
	}
	hits := make([]SearchChunkHit, 0, len(chunks))
	for _, c := range chunks {
		hits = append(hits, SearchChunkHit{
			ID: c.ID, KnowledgeID: c.KnowledgeID, Content: c.Content, Score: c.Score,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"knowledge_id": knowledgeID,
		"results":      hits,
	})
}
