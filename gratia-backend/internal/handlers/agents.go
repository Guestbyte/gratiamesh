package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Agent CRUD handlers. All payload/conversion logic lives in
// agents_params.go so this file only does HTTP plumbing.

func CreateAgent(w http.ResponseWriter, r *http.Request) {
	var req CreateAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	indicator, err := resolveUniqueIndicator(ctx, queries, req.Name, req.Indicator)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agents", err)
		return
	}

	params, err := buildCreateAgentParams(indicator, req)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	agent, err := queries.CreateAgent(ctx, params)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agents", err)
		return
	}

	writeAgentJSON(w, http.StatusCreated, agent)
}

func GetAgent(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAgentID(w, r)
	if !ok {
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	agent, err := queries.GetAgentByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	writeAgentJSON(w, http.StatusOK, agent)
}

func UpdateAgent(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAgentID(w, r)
	if !ok {
		return
	}

	var req UpdateAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	existing, err := queries.GetAgentByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	params, err := buildUpdateAgentParams(id, req, existing.TokenQuota, existing.RunBudget, existing.RequireRagCitation)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	agent, err := queries.UpdateAgent(ctx, params)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agents", err)
		return
	}

	if req.DataProductIDs != nil || req.GlossaryIDs != nil {
		dpIDs := agent.DataProductIds
		glIDs := agent.GlossaryIds
		if req.DataProductIDs != nil {
			parsed, perr := parseKnowledgeIDs(*req.DataProductIDs)
			if perr != nil {
				httpx.WriteError(w, http.StatusBadRequest, "invalid data_product_ids")
				return
			}
			dpIDs = parsed
		}
		if req.GlossaryIDs != nil {
			parsed, perr := parseKnowledgeIDs(*req.GlossaryIDs)
			if perr != nil {
				httpx.WriteError(w, http.StatusBadRequest, "invalid glossary_ids")
				return
			}
			glIDs = parsed
		}
		agent, err = queries.UpdateAgentCatalogBindings(ctx, db.UpdateAgentCatalogBindingsParams{
			ID:             id,
			DataProductIds: dpIDs,
			GlossaryIds:    glIDs,
		})
		if err != nil {
			httpx.WriteInternalError(w, "handlers/agents", err)
			return
		}
	}

	writeAgentJSON(w, http.StatusOK, agent)
}

func DeleteAgent(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAgentID(w, r)
	if !ok {
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	if err := queries.DeleteAgent(ctx, id); err != nil {
		httpx.WriteInternalError(w, "handlers/agents", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func ListAgents(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)

	agents, err := queries.ListAgents(ctx, db.ListAgentsParams{
		Limit:  100,
		Offset: 0,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agents", err)
		return
	}

	writeAgentsJSON(w, agents)
}

// parseAgentID extracts the {id} URL parameter and writes a 400 on
// failure. Returns ok=false to signal the caller should bail out.
func parseAgentID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return uuid.Nil, false
	}
	return id, true
}
