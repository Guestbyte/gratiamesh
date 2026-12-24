package handlers

import (
	"net/http"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/resourceacl"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type effectiveAccessKnowledge struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Allowed bool   `json:"allowed"`
}

type effectiveAccessDataProduct struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Allowed     bool   `json:"allowed"`
	AccessLevel string `json:"access_level"`
}

// GetAgentEffectiveAccess simulates what a target user can access through an agent
// (agent ACL, bound knowledge collections, and bound data products with read/write/none).
// GET /api/v1/agents/{id}/effective-access?user_id=<uuid>
func GetAgentEffectiveAccess(w http.ResponseWriter, r *http.Request) {
	agentID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid agent id")
		return
	}
	targetUserID, err := uuid.Parse(r.URL.Query().Get("user_id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "valid user_id required")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if !callerCan(w, r, q, "users.read") {
		return
	}
	agent, err := q.GetAgentByID(ctx, agentID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "agent not found")
		return
	}
	if !writeIfRestricted(w, r, q, resourceacl.TypeAgent, agent.ID, agent.SponsorID) {
		return
	}
	if _, err := q.GetUserByID(ctx, targetUserID); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "user not found")
		return
	}

	targetCtx := auth.ContextWithUserID(ctx, targetUserID)
	agentAllowed, err := resourceacl.Visible(targetCtx, q, resourceacl.TypeAgent, agent.ID, agent.SponsorID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/effective-access", err)
		return
	}

	knAllowedSet := make(map[uuid.UUID]bool, len(agent.KnowledgeIds))
	if len(agent.KnowledgeIds) > 0 {
		allowed, err := resourceacl.FilterKnowledgeIDs(targetCtx, q, agent.KnowledgeIds)
		if err != nil {
			httpx.WriteInternalError(w, "handlers/effective-access", err)
			return
		}
		for _, id := range allowed {
			knAllowedSet[id] = true
		}
	}
	knowledgeItems := make([]effectiveAccessKnowledge, 0, len(agent.KnowledgeIds))
	for _, kid := range agent.KnowledgeIds {
		name := kid.String()[:8]
		if k, err := q.GetKnowledgeByID(ctx, kid); err == nil {
			name = k.Name
		}
		knowledgeItems = append(knowledgeItems, effectiveAccessKnowledge{
			ID:      kid.String(),
			Name:    name,
			Allowed: knAllowedSet[kid],
		})
	}

	dpAllowedSet := make(map[uuid.UUID]bool, len(agent.DataProductIds))
	var dpWritable map[uuid.UUID]bool
	if len(agent.DataProductIds) > 0 {
		allowed, err := resourceacl.FilterDataProductIDs(targetCtx, q, agent.DataProductIds)
		if err != nil {
			httpx.WriteInternalError(w, "handlers/effective-access", err)
			return
		}
		for _, id := range allowed {
			dpAllowedSet[id] = true
		}
		if len(allowed) > 0 {
			dpWritable, err = resourceacl.WritableDataProductIDs(targetCtx, q, allowed)
			if err != nil {
				httpx.WriteInternalError(w, "handlers/effective-access", err)
				return
			}
		}
	}
	dpNames := make(map[uuid.UUID]string, len(agent.DataProductIds))
	if len(agent.DataProductIds) > 0 {
		if dps, err := q.ListDataProductsByIDs(ctx, agent.DataProductIds); err == nil {
			for _, dp := range dps {
				n := dp.DisplayName
				if n == "" {
					n = dp.Name
				}
				dpNames[dp.ID] = n
			}
		}
	}
	dpItems := make([]effectiveAccessDataProduct, 0, len(agent.DataProductIds))
	for _, dpid := range agent.DataProductIds {
		name := dpNames[dpid]
		if name == "" {
			name = dpid.String()[:8]
		}
		allowed := dpAllowedSet[dpid]
		level := "none"
		if allowed {
			level = resourceacl.LevelRead
			if dpWritable[dpid] {
				level = resourceacl.LevelWrite
			}
		}
		dpItems = append(dpItems, effectiveAccessDataProduct{
			ID:          dpid.String(),
			Name:        name,
			Allowed:     allowed,
			AccessLevel: level,
		})
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"user_id":       targetUserID.String(),
		"agent_allowed": agentAllowed,
		"knowledge":     knowledgeItems,
		"data_products": dpItems,
	})
}
