package handlers

import (
	"net/http"

	"gratia/internal/auth"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/resourceacl"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type effectiveAccessKnowledge struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	Allowed             bool   `json:"allowed"`
	RestrictedDocuments int    `json:"restricted_documents,omitempty"`
}

type effectiveAccessDataProduct struct {
	ID              string                    `json:"id"`
	Name            string                    `json:"name"`
	Allowed         bool                      `json:"allowed"`
	AccessLevel     string                    `json:"access_level"`
	RowRules        []dataproducts.RowRuleDTO `json:"row_rules,omitempty"`
	RowAccessDenied bool                      `json:"row_access_denied,omitempty"`
	MaskedColumns   map[string]string         `json:"masked_columns,omitempty"`
}

// GetAgentEffectiveAccess simulates what a target user can access through an agent
// (agent ACL, bound knowledge collections + doc restrictions, and bound data products + RLS/PII).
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
		var ownerID uuid.UUID
		if k, err := q.GetKnowledgeByID(ctx, kid); err == nil {
			name = k.Name
			if k.OwnerUserID.Valid {
				ownerID = k.OwnerUserID.UUID
			}
		}
		restrictedDocs := 0
		if knAllowedSet[kid] {
			userGroups, bypass, serr := resourceacl.DocACLScope(targetCtx, q, ownerID)
			if serr == nil && !bypass {
				if userGroups == nil {
					userGroups = []uuid.UUID{}
				}
				_ = db.Pool.QueryRow(ctx,
					"SELECT count(*) FROM gratia.knowledge_documents WHERE knowledge_id = $1 AND cardinality(allowed_groups) > 0 AND NOT (allowed_groups && $2::uuid[])",
					kid, userGroups,
				).Scan(&restrictedDocs)
			}
		}
		knowledgeItems = append(knowledgeItems, effectiveAccessKnowledge{
			ID:                  kid.String(),
			Name:                name,
			Allowed:             knAllowedSet[kid],
			RestrictedDocuments: restrictedDocs,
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
	dpByID := make(map[uuid.UUID]db.GratiaDataProduct, len(agent.DataProductIds))
	if len(agent.DataProductIds) > 0 {
		if dps, err := q.ListDataProductsByIDs(ctx, agent.DataProductIds); err == nil {
			for _, dp := range dps {
				dpByID[dp.ID] = dp
			}
		}
	}
	dpItems := make([]effectiveAccessDataProduct, 0, len(agent.DataProductIds))
	for _, dpid := range agent.DataProductIds {
		dp, hasDP := dpByID[dpid]
		name := dpid.String()[:8]
		if hasDP {
			name = dp.DisplayName
			if name == "" {
				name = dp.Name
			}
		}
		allowed := dpAllowedSet[dpid]
		level := "none"
		var rowRules []dataproducts.RowRuleDTO
		var rowDenied bool
		var maskedCols map[string]string
		if allowed {
			level = resourceacl.LevelRead
			if dpWritable[dpid] {
				level = resourceacl.LevelWrite
			}
			if hasDP {
				schema, _ := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
				if scope, serr := dataproducts.BuildRecordScope(targetCtx, db.Pool, q, dp, schema); serr == nil && scope != nil {
					if len(scope.AppliedRules) > 0 {
						rowRules = dataproducts.EnrichRowRules(ctx, q, scope.AppliedRules)
					}
					rowDenied = scope.DenyAll
					if len(scope.MaskedCols) > 0 {
						maskedCols = scope.MaskedCols
					}
				}
			}
		}
		dpItems = append(dpItems, effectiveAccessDataProduct{
			ID:              dpid.String(),
			Name:            name,
			Allowed:         allowed,
			AccessLevel:     level,
			RowRules:        rowRules,
			RowAccessDenied: rowDenied,
			MaskedColumns:   maskedCols,
		})
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"user_id":       targetUserID.String(),
		"agent_allowed": agentAllowed,
		"knowledge":     knowledgeItems,
		"data_products": dpItems,
	})
}
