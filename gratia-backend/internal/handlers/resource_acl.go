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

type resourceACLEntryInput struct {
	SubjectType string `json:"subject_type"`
	Email       string `json:"email,omitempty"`
	Group       string `json:"group,omitempty"`
	AccessLevel string `json:"access_level,omitempty"`
}

type resourceACLRequest struct {
	ResourceType string                  `json:"resource_type"`
	ResourceID   string                  `json:"resource_id"`
	Emails       []string                `json:"emails"`
	Groups       []string                `json:"groups"`
	AccessLevel  string                  `json:"access_level,omitempty"`
	Entries      []resourceACLEntryInput `json:"entries,omitempty"`
}

type resourceACLEntryResponse struct {
	SubjectType string `json:"subject_type"`
	SubjectID   string `json:"subject_id"`
	Email       string `json:"email,omitempty"`
	Group       string `json:"group,omitempty"`
	AccessLevel string `json:"access_level"`
}

// GetResourceACL returns the allow-list. An empty list means only owner/sponsor and admins have access (deny by default).
func GetResourceACL(w http.ResponseWriter, r *http.Request) {
	resourceType := r.URL.Query().Get("resource_type")
	resourceID, err := uuid.Parse(r.URL.Query().Get("resource_id"))
	if !validACLType(resourceType) || err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "resource_type and resource_id required")
		return
	}
	queries := db.New(db.Pool)
	perm := "agents.read"
	if resourceType == resourceacl.TypeKnowledge || resourceType == resourceacl.TypeDataProduct {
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

// PutResourceACL replaces the allow-list. Empty emails, groups, and entries restrict access to owner/sponsor and admins.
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
	defaultLevel, ok := normalizeAccessLevel(req.AccessLevel)
	if !ok {
		httpx.WriteError(w, http.StatusBadRequest, "access_level must be 'read' or 'write'")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	perm := "agents.update"
	if req.ResourceType == resourceacl.TypeKnowledge || req.ResourceType == resourceacl.TypeDataProduct {
		perm = "knowledge.update"
	}
	if !callerCan(w, r, queries, perm) {
		return
	}
	if !ensureACLResource(w, r, queries, req.ResourceType, resourceID) {
		return
	}

	type subject struct {
		kind  string
		id    uuid.UUID
		level string
	}
	var subjects []subject
	var unknown []string
	addUser := func(email, level string) {
		email = strings.TrimSpace(email)
		if email == "" {
			return
		}
		user, err := queries.GetUserByEmail(ctx, email)
		if err != nil {
			unknown = append(unknown, email)
			return
		}
		subjects = append(subjects, subject{kind: "user", id: user.ID, level: level})
	}
	addGroup := func(name, level string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		group, err := queries.GetUserGroupByName(ctx, name)
		if err != nil {
			unknown = append(unknown, name)
			return
		}
		subjects = append(subjects, subject{kind: "group", id: group.ID, level: level})
	}

	for _, email := range req.Emails {
		addUser(email, defaultLevel)
	}
	for _, name := range req.Groups {
		addGroup(name, defaultLevel)
	}
	for _, entry := range req.Entries {
		lvl := defaultLevel
		if strings.TrimSpace(entry.AccessLevel) != "" {
			var valid bool
			lvl, valid = normalizeAccessLevel(entry.AccessLevel)
			if !valid {
				httpx.WriteError(w, http.StatusBadRequest, "access_level must be 'read' or 'write'")
				return
			}
		}
		switch strings.TrimSpace(entry.SubjectType) {
		case "user":
			addUser(entry.Email, lvl)
		case "group":
			addGroup(entry.Group, lvl)
		default:
			if strings.TrimSpace(entry.Email) != "" {
				addUser(entry.Email, lvl)
			} else if strings.TrimSpace(entry.Group) != "" {
				addGroup(entry.Group, lvl)
			} else {
				httpx.WriteError(w, http.StatusBadRequest, "entry requires subject_type user or group")
				return
			}
		}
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
			AccessLevel:  s.level,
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
	entries := make([]resourceACLEntryResponse, 0, len(rows))
	for _, row := range rows {
		level := row.AccessLevel
		if level == "" {
			level = resourceacl.LevelRead
		}
		entry := resourceACLEntryResponse{
			SubjectType: row.SubjectType,
			SubjectID:   row.SubjectID.String(),
			AccessLevel: level,
		}
		switch row.SubjectType {
		case "user":
			if user, err := queries.GetUserByID(ctx, row.SubjectID); err == nil {
				emails = append(emails, user.Email)
				entry.Email = user.Email
			}
		case "group":
			var name string
			if err := db.Pool.QueryRow(ctx, `SELECT name FROM gratia.user_groups WHERE id = $1`, row.SubjectID).Scan(&name); err == nil && name != "" {
				groups = append(groups, name)
				entry.Group = name
			}
		}
		entries = append(entries, entry)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"resourceType": resourceType,
		"resourceId":   resourceID.String(),
		"restricted":   len(rows) > 0,
		"emails":       emails,
		"groups":       groups,
		"entries":      entries,
	})
}

func validACLType(t string) bool {
	return t == resourceacl.TypeAgent || t == resourceacl.TypeKnowledge || t == resourceacl.TypeDataProduct
}

func normalizeAccessLevel(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", resourceacl.LevelRead:
		return resourceacl.LevelRead, true
	case resourceacl.LevelWrite:
		return resourceacl.LevelWrite, true
	default:
		return "", false
	}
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
	case resourceacl.TypeDataProduct:
		dp, err := q.GetDataProductByID(r.Context(), resourceID)
		if err != nil {
			httpx.WriteError(w, http.StatusNotFound, "not found")
			return false
		}
		owner := uuid.Nil
		if dp.OwnerUserID.Valid {
			owner = dp.OwnerUserID.UUID
		}
		return writeIfRestricted(w, r, q, resourceacl.TypeDataProduct, dp.ID, owner)
	default:
		httpx.WriteError(w, http.StatusBadRequest, "resource_type and resource_id required")
		return false
	}
}
