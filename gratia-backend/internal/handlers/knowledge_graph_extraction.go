package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/graphsvc"
	"gratia/internal/httpx"
	"gratia/internal/jobs"
	"gratia/internal/textgraphsvc"

	"github.com/google/uuid"
)

// =============================================================================
// Fase 4 extraction-config + render endpoints (T4.5)
//
// The frontend admin (knowledge.astro → Settings tab) talks to these
// endpoints to read/write the per-collection extraction configuration
// (prompt override, allowed types, embeddings toggle) and to render the
// graph nodes/edges into a Cytoscape-ready payload.
// =============================================================================

// extractionConfigResponse is the wire shape returned by GET and PUT
// /api/v1/knowledge/{id}/graph/extraction-config. It is intentionally
// wider than what the admin needs to expose the tuning knobs the
// worker reads (extraction_llm_id, allowed_entity_types, etc.).
type extractionConfigResponse struct {
	PromptTemplate         string     `json:"prompt_template"`
	DefaultPrompt          string     `json:"default_prompt"`
	AllowedEntityTypes     []string   `json:"allowed_entity_types"`
	AllowedRelTypes        []string   `json:"allowed_rel_types"`
	ExtractionLLMID        *uuid.UUID `json:"extraction_llm_id"`
	ExtractionMaxEntities  int        `json:"extraction_max_entities_per_chunk"`
	ExtractionMaxRels      int        `json:"extraction_max_relationships_per_chunk"`
	EntityEmbeddingEnabled bool       `json:"entity_embedding_enabled"`
	EntityEmbeddingLLMID   *uuid.UUID `json:"entity_embedding_llm_id"`
	RequireShapedTypes     bool       `json:"require_shaped_types"`
}

// GetExtractionConfig GET /api/v1/knowledge/{id}/graph/extraction-config
func GetExtractionConfig(w http.ResponseWriter, r *http.Request) {
	knowledgeID, ok := parseKnowledgeID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	know, ok := requireGraphKnowledge(ctx, q, knowledgeID)
	if !ok {
		httpx.WriteError(w, http.StatusNotFound, "graph knowledge not found")
		return
	}
	if _, ok := requireAdmin(w, r, q); !ok {
		httpx.WriteError(w, http.StatusForbidden, "admin only")
		return
	}

	cfg := graphsvc.ParseConfig(know.GraphConfig)
	resp := extractionConfigResponse{
		PromptTemplate:         cfg.PromptTemplate,
		DefaultPrompt:          textgraphsvc.RenderDefaultPrompt(know.Name, cfg.SchemaHint, cfg.AllowedEntityTypes, cfg.AllowedRelTypes),
		AllowedEntityTypes:     cfg.AllowedEntityTypes,
		AllowedRelTypes:        cfg.AllowedRelTypes,
		ExtractionMaxEntities:  cfg.ExtractionMaxEntities,
		ExtractionMaxRels:      cfg.ExtractionMaxRels,
		EntityEmbeddingEnabled: cfg.EntityEmbeddingEnabled,
		RequireShapedTypes:     cfg.RequireShapedTypes,
	}
	if id := strings.TrimSpace(cfg.ExtractionLLMID); id != "" {
		if parsed, err := uuid.Parse(id); err == nil {
			resp.ExtractionLLMID = &parsed
		}
	}
	if know.EmbeddingLLMID.Valid {
		id := know.EmbeddingLLMID.UUID
		resp.EntityEmbeddingLLMID = &id
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

// PutExtractionConfig PUT /api/v1/knowledge/{id}/graph/extraction-config
func PutExtractionConfig(w http.ResponseWriter, r *http.Request) {
	knowledgeID, ok := parseKnowledgeID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		httpx.WriteError(w, http.StatusForbidden, "admin only")
		return
	}
	var body struct {
		PromptTemplate         *string    `json:"prompt_template"`
		AllowedEntityTypes     []string   `json:"allowed_entity_types"`
		AllowedRelTypes        []string   `json:"allowed_rel_types"`
		ExtractionLLMID        *uuid.UUID `json:"extraction_llm_id"`
		ExtractionMaxEntities  *int       `json:"extraction_max_entities_per_chunk"`
		ExtractionMaxRels      *int       `json:"extraction_max_relationships_per_chunk"`
		EntityEmbeddingEnabled *bool      `json:"entity_embedding_enabled"`
		EntityEmbeddingLLMID   *uuid.UUID `json:"entity_embedding_llm_id"`
		RequireShapedTypes     *bool      `json:"require_shaped_types"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if body.PromptTemplate != nil {
		if err := textgraphsvc.ValidateUserPrompt(*body.PromptTemplate); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	know, ok := requireGraphKnowledge(ctx, q, knowledgeID)
	if !ok {
		httpx.WriteError(w, http.StatusNotFound, "graph knowledge not found")
		return
	}

	// Merge into the existing graph_config JSONB by updating only the
	// fields we received. We do this in memory and PATCH the column
	// back rather than REPLACE so we don't lose unrelated keys.
	cfg := graphsvc.ParseConfig(know.GraphConfig)
	if body.PromptTemplate != nil {
		cfg.PromptTemplate = *body.PromptTemplate
	}
	if body.AllowedEntityTypes != nil {
		cfg.AllowedEntityTypes = body.AllowedEntityTypes
	}
	if body.AllowedRelTypes != nil {
		cfg.AllowedRelTypes = body.AllowedRelTypes
	}
	if body.ExtractionMaxEntities != nil && *body.ExtractionMaxEntities > 0 {
		cfg.ExtractionMaxEntities = *body.ExtractionMaxEntities
	}
	if body.ExtractionMaxRels != nil && *body.ExtractionMaxRels > 0 {
		cfg.ExtractionMaxRels = *body.ExtractionMaxRels
	}
	if body.EntityEmbeddingEnabled != nil {
		cfg.EntityEmbeddingEnabled = *body.EntityEmbeddingEnabled
	}
	if body.RequireShapedTypes != nil {
		cfg.RequireShapedTypes = *body.RequireShapedTypes
	}
	if cfg.RequireShapedTypes && len(cfg.AllowedEntityTypes) == 0 {
		httpx.WriteError(w, http.StatusBadRequest, "allowed_entity_types required when require_shaped_types is enabled (keeps the graph addressable for agents)")
		return
	}
	if body.ExtractionLLMID != nil {
		if *body.ExtractionLLMID == uuid.Nil {
			cfg.ExtractionLLMID = ""
		} else {
			cfg.ExtractionLLMID = body.ExtractionLLMID.String()
		}
	}
	raw, _ := json.Marshal(cfg)
	if _, err := q.UpdateKnowledgeGraphConfig(ctx, db.UpdateKnowledgeGraphConfigParams{
		ID:          knowledgeID,
		GraphConfig: raw,
	}); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "save failed")
		return
	}
	// Embedding LLM is on the knowledge row, not the JSONB config.
	if body.EntityEmbeddingLLMID != nil {
		prev := know.EmbeddingLLMID
		var nullLlm uuid.NullUUID
		if *body.EntityEmbeddingLLMID != uuid.Nil {
			nullLlm = uuid.NullUUID{UUID: *body.EntityEmbeddingLLMID, Valid: true}
		}
		if _, err := q.UpdateKnowledgeEmbeddingLLM(ctx, db.UpdateKnowledgeEmbeddingLLMParams{
			ID:             knowledgeID,
			EmbeddingLLMID: nullLlm,
		}); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "save embedding llm failed")
			return
		}
		changed := prev.Valid != nullLlm.Valid || (prev.Valid && nullLlm.Valid && prev.UUID != nullLlm.UUID)
		if changed && cfg.EntityEmbeddingEnabled {
			_ = jobs.EnqueueReembedGraphEntities(ctx, q, knowledgeID)
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// PostExtractionConfigTest POST /api/v1/knowledge/{id}/graph/extraction-config/test
// Previews the extractor on a chunk of admin-supplied text. Returns the
// raw JSON the LLM would emit (so the UI can show it before saving).
// Does NOT persist anything — admin can iterate the prompt without
// committing to it.
func PostExtractionConfigTest(w http.ResponseWriter, r *http.Request) {
	knowledgeID, ok := parseKnowledgeID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if _, authOK := requireAdmin(w, r, q); !authOK {
		httpx.WriteError(w, http.StatusForbidden, "admin only")
		return
	}
	var body struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if strings.TrimSpace(body.Text) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "empty text")
		return
	}
	know, foundOK := requireGraphKnowledge(ctx, q, knowledgeID)
	if !foundOK {
		httpx.WriteError(w, http.StatusNotFound, "graph knowledge not found")
		return
	}
	cfg := graphsvc.ParseConfig(know.GraphConfig)
	prompt := cfg.PromptTemplate
	if prompt == "" {
		prompt = textgraphsvc.RenderDefaultPrompt(know.Name, cfg.SchemaHint, cfg.AllowedEntityTypes, cfg.AllowedRelTypes)
	}
	// We don't call the LLM in this handler — that would require a
	// Bifrost round-trip from a UI button. Instead we return the prompt
	// the worker WOULD send so the admin can see the rendered text. The
	// UI shows "Run preview" as a separate action when Bifrost is wired.
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"prompt_preview": prompt + body.Text,
		"warning":        "preview-only: live LLM round-trip is performed by the worker, not this endpoint",
	})
}
