package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/rbac"
	"gratia/internal/resourceacl"

	"github.com/google/uuid"
)

type resourceACLRequest struct {
	ResourceType string   `json:"resource_type"`
	ResourceID   string   `json:"resource_id"`
	Emails       []string `json:"emails"`
	Groups       []string `json:"groups"`
}

// GetResourceACL returns the allow-list. An empty list means the resource is still open.
func GetResourceACL(w http.ResponseWriter, r *http.Request) {
	resourceType := r.URL.Query().Get("resource_type")
	resourceID, err := uuid.Parse(r.URL.Query().Get("resource_id"))
	if !validACLType(resourceType) || err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "resource_type and resource_id required")
		return
	}
	queries := db.New(db.Pool)
	perm := "agents.read"
	if resourceType == resourceacl.TypeKnowledge {
		perm = "knowledge.read"
	}
	if !callerCan(w, r, queries, perm) {
		return
	}
	if !ensureACLResource(w, r, queries, resourceType, resourceID) {
		return
	}
	writeACL(w, r, queries, resourceType, resourceID)
}

// PutResourceACL replaces the allow-list. Empty emails and groups make the resource open again.
func PutResourceACL(w http.ResponseWriter, r *http.Request) {
	var req resourceACLRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	resourceID, err := uuid.Parse(req.ResourceID)
	if !validACLType(req.ResourceType) || err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "resource_type and resource_id required")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	perm := "agents.update"
	if req.ResourceType == resourceacl.TypeKnowledge {
		perm = "knowledge.update"
	}
	if !callerCan(w, r, queries, perm) {
		return
	}
	if !ensureACLResource(w, r, queries, req.ResourceType, resourceID) {
		return
	}

	type subject struct {
		kind string
		id   uuid.UUID
	}
	var subjects []subject
	var unknown []string
	for _, email := range req.Emails {
		email = strings.TrimSpace(email)
		if email == "" {
			continue
		}
		user, err := queries.GetUserByEmail(ctx, email)
		if err != nil {
			unknown = append(unknown, email)
			continue
		}
		subjects = append(subjects, subject{kind: "user", id: user.ID})
	}
	for _, name := range req.Groups {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		group, err := queries.GetUserGroupByName(ctx, name)
		if err != nil {
			unknown = append(unknown, name)
			continue
		}
		subjects = append(subjects, subject{kind: "group", id: group.ID})
	}
	if len(unknown) > 0 {
		httpx.WriteError(w, http.StatusBadRequest, "unknown email or group: "+strings.Join(unknown, ", "))
		return
	}

	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/acl", err)
		return
	}
	defer tx.Rollback(ctx)
	qtx := db.New(tx)
	if err := qtx.DeleteResourceACL(ctx, db.DeleteResourceACLParams{ResourceType: req.ResourceType, ResourceID: resourceID}); err != nil {
		httpx.WriteInternalError(w, "handlers/acl", err)
		return
	}
	for _, s := range subjects {
		if err := qtx.InsertResourceACL(ctx, db.InsertResourceACLParams{
			ResourceType: req.ResourceType,
			ResourceID:   resourceID,
			SubjectType:  s.kind,
			SubjectID:    s.id,
		}); err != nil {
			httpx.WriteInternalError(w, "handlers/acl", err)
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.WriteInternalError(w, "handlers/acl", err)
		return
	}
	resourceacl.InvalidateResourceACL(req.ResourceType, resourceID)
	audit.Record(ctx, queries, audit.Event{
		Action: "acl_replaced", ResourceType: req.ResourceType,
		ResourceID: resourceID.String(),
		Summary:    "allow-list replaced",
	})
	writeACL(w, r, queries, req.ResourceType, resourceID)
}

func writeACL(w http.ResponseWriter, r *http.Request, queries *db.Queries, resourceType string, resourceID uuid.UUID) {
	ctx := r.Context()
	rows, err := queries.ListResourceACL(ctx, db.ListResourceACLParams{ResourceType: resourceType, ResourceID: resourceID})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/acl", err)
		return
	}
	emails := []string{}
	groups := []string{}
	for _, row := range rows {
		switch row.SubjectType {
		case "user":
			if user, err := queries.GetUserByID(ctx, row.SubjectID); err == nil {
				emails = append(emails, user.Email)
			}
		case "group":
			var name string
			if err := db.Pool.QueryRow(ctx, `SELECT name FROM gratia.user_groups WHERE id = $1`, row.SubjectID).Scan(&name); err == nil && name != "" {
				groups = append(groups, name)
			}
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"resourceType": resourceType,
		"resourceId":   resourceID.String(),
		"restricted":   len(rows) > 0,
		"emails":       emails,
		"groups":       groups,
	})
}

func validACLType(t string) bool {
	return t == resourceacl.TypeAgent || t == resourceacl.TypeKnowledge
}

func callerCan(w http.ResponseWriter, r *http.Request, q *db.Queries, perm string) bool {
	if hasManage(r, q) {
		return true
	}
	return requirePermission(w, r, q, perm)
}

func hasManage(r *http.Request, q *db.Queries) bool {
	raw, err := auth.CurrentUserID(r.Context())
	if err != nil {
		return false
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return false
	}
	ok, err := rbac.Shared(q).HasPermission(r.Context(), id, "rbac.manage")
	return err == nil && ok
}

func ensureACLResource(w http.ResponseWriter, r *http.Request, q *db.Queries, resourceType string, resourceID uuid.UUID) bool {
	switch resourceType {
	case resourceacl.TypeAgent:
		agent, err := q.GetAgentByID(r.Context(), resourceID)
		if err != nil {
			httpx.WriteError(w, http.StatusNotFound, "not found")
			return false
		}
		return writeIfRestricted(w, r, q, resourceacl.TypeAgent, agent.ID, agent.SponsorID)
	case resourceacl.TypeKnowledge:
		row, err := q.GetKnowledgeByID(r.Context(), resourceID)
		if err != nil {
			httpx.WriteError(w, http.StatusNotFound, "not found")
			return false
		}
		owner := uuid.Nil
		if row.OwnerUserID.Valid {
			owner = row.OwnerUserID.UUID
		}
		return writeIfRestricted(w, r, q, resourceacl.TypeKnowledge, row.ID, owner)
	default:
		httpx.WriteError(w, http.StatusBadRequest, "resource_type and resource_id required")
		return false
	}
}
