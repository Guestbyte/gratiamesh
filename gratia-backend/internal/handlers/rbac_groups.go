package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/rbac"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type groupAPI struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	MemberCount int64     `json:"memberCount"`
	Roles       []string  `json:"roles"`
	CreatedAt   any       `json:"createdAt"`
}

type groupMemberAPI struct {
	ID      uuid.UUID `json:"id"`
	Email   string    `json:"email"`
	Name    string    `json:"name"`
	Enabled bool      `json:"enabled"`
	AddedAt any       `json:"addedAt"`
}

func canViewGroups(w http.ResponseWriter, r *http.Request, q *db.Queries) bool {
	return requireAnyPerm(w, r, q, rbac.PermUsersRead, rbac.PermUsersManage, rbac.PermRBACAssign, rbac.PermRBACManage)
}

func canManageGroups(w http.ResponseWriter, r *http.Request, q *db.Queries) bool {
	return requireAnyPerm(w, r, q, rbac.PermUsersManage, rbac.PermRBACManage)
}

func invalidateGroupMembers(ctx context.Context, q *db.Queries, groupID uuid.UUID) {
	svc := rbac.Shared(q)
	ids, err := q.ListUserGroupMemberIDs(ctx, groupID)
	if err != nil {
		return
	}
	for _, id := range ids {
		svc.Invalidate(id)
	}
}

func groupToAPI(ctx context.Context, q *db.Queries, g db.GratiaUserGroup) groupAPI {
	roles, _ := q.ListUserGroupRoleNames(ctx, g.ID)
	if roles == nil {
		roles = []string{}
	}
	n, _ := q.CountUserGroupMembers(ctx, g.ID)
	return groupAPI{
		ID:          g.ID,
		Name:        g.Name,
		Description: g.Description,
		MemberCount: n,
		Roles:       roles,
		CreatedAt:   g.CreatedAt,
	}
}

func ListUserGroups(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	if !canViewGroups(w, r, q) {
		return
	}
	rows, err := q.ListUserGroups(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/rbac_groups", err)
		return
	}
	out := make([]groupAPI, 0, len(rows))
	for _, g := range rows {
		out = append(out, groupToAPI(ctx, q, g))
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func GetUserGroup(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if !canViewGroups(w, r, q) {
		return
	}
	g, err := q.GetUserGroupByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(groupToAPI(ctx, q, g))
}

func CreateUserGroup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	if !canManageGroups(w, r, q) {
		return
	}
	var req struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		RoleNames   []string `json:"roleNames"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	name := strings.TrimSpace(strings.ToLower(req.Name))
	if name == "" || len(name) > 64 {
		httpx.WriteError(w, http.StatusBadRequest, "name required (max 64, kebab-case recommended)")
		return
	}
	g, err := q.CreateUserGroup(ctx, db.CreateUserGroupParams{
		Name:        name,
		Description: strings.TrimSpace(req.Description),
	})
	if err != nil {
		httpx.WriteError(w, http.StatusConflict, "group already exists")
		return
	}
	if err := replaceGroupRoles(ctx, q, g.ID, req.RoleNames); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action:       "rbac.group.create",
		ResourceType: "user_group",
		ResourceID:   g.ID.String(),
		ResourceName: g.Name,
		Summary:      "created user group",
	})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(groupToAPI(ctx, q, g))
}

func PatchUserGroup(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if !canManageGroups(w, r, q) {
		return
	}
	existing, err := q.GetUserGroupByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	var req struct {
		Name        *string  `json:"name"`
		Description *string  `json:"description"`
		RoleNames   []string `json:"roleNames"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	name := existing.Name
	desc := existing.Description
	if req.Name != nil {
		name = strings.TrimSpace(strings.ToLower(*req.Name))
		if name == "" || len(name) > 64 {
			httpx.WriteError(w, http.StatusBadRequest, "invalid name")
			return
		}
	}
	if req.Description != nil {
		desc = strings.TrimSpace(*req.Description)
	}
	g, err := q.UpdateUserGroup(ctx, db.UpdateUserGroupParams{
		ID:          id,
		Name:        name,
		Description: desc,
	})
	if err != nil {
		httpx.WriteError(w, http.StatusConflict, "name conflict")
		return
	}
	if req.RoleNames != nil {
		if err := replaceGroupRoles(ctx, q, id, req.RoleNames); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		invalidateGroupMembers(ctx, q, id)
	}
	audit.Record(ctx, q, audit.Event{
		Action:       "rbac.group.update",
		ResourceType: "user_group",
		ResourceID:   g.ID.String(),
		ResourceName: g.Name,
		Summary:      "updated user group",
	})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(groupToAPI(ctx, q, g))
}

func DeleteUserGroup(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if !canManageGroups(w, r, q) {
		return
	}
	existing, err := q.GetUserGroupByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	invalidateGroupMembers(ctx, q, id)
	if err := q.DeleteUserGroup(ctx, id); err != nil {
		httpx.WriteInternalError(w, "handlers/rbac_groups", err)
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action:       "rbac.group.delete",
		ResourceType: "user_group",
		ResourceID:   existing.ID.String(),
		ResourceName: existing.Name,
		Summary:      "deleted user group",
	})
	w.WriteHeader(http.StatusNoContent)
}

func ListUserGroupMembers(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if !canViewGroups(w, r, q) {
		return
	}
	if _, err := q.GetUserGroupByID(ctx, id); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	rows, err := q.ListUserGroupMembers(ctx, id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/rbac_groups", err)
		return
	}
	out := make([]groupMemberAPI, 0, len(rows))
	for _, m := range rows {
		out = append(out, groupMemberAPI{
			ID:      m.ID,
			Email:   m.Email,
			Name:    m.Name,
			Enabled: m.Enabled,
			AddedAt: m.AddedAt,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func PutUserGroupMembers(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if !canManageGroups(w, r, q) {
		return
	}
	if _, err := q.GetUserGroupByID(ctx, id); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	var req struct {
		UserIDs []uuid.UUID `json:"userIds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	prev, _ := q.ListUserGroupMemberIDs(ctx, id)
	svc := rbac.Shared(q)
	for _, uid := range prev {
		svc.Invalidate(uid)
	}
	if err := q.ClearUserGroupMembers(ctx, id); err != nil {
		httpx.WriteInternalError(w, "handlers/rbac_groups", err)
		return
	}
	caller, _ := auth.CurrentUserID(ctx)
	var addedBy uuid.NullUUID
	if cid, err := uuid.Parse(caller); err == nil {
		addedBy = uuid.NullUUID{UUID: cid, Valid: true}
	}
	seen := map[uuid.UUID]bool{}
	for _, uid := range req.UserIDs {
		if seen[uid] {
			continue
		}
		seen[uid] = true
		if _, err := q.GetUserByID(ctx, uid); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "unknown user: "+uid.String())
			return
		}
		if err := q.AddUserGroupMember(ctx, db.AddUserGroupMemberParams{
			GroupID: id,
			UserID:  uid,
			AddedBy: addedBy,
		}); err != nil {
			httpx.WriteInternalError(w, "handlers/rbac_groups", err)
			return
		}
		svc.Invalidate(uid)
	}
	audit.Record(ctx, q, audit.Event{
		Action:       "rbac.group.members",
		ResourceType: "user_group",
		ResourceID:   id.String(),
		Summary:      "replaced group members",
	})
	ListUserGroupMembers(w, r)
}

func PutUserGroupRoles(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if !canManageGroups(w, r, q) {
		return
	}
	if _, err := q.GetUserGroupByID(ctx, id); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	var req struct {
		RoleNames []string    `json:"roleNames"`
		RoleIDs   []uuid.UUID `json:"roleIds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	names := append([]string{}, req.RoleNames...)
	for _, rid := range req.RoleIDs {
		role, err := q.GetRoleByID(ctx, rid)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "unknown role id")
			return
		}
		names = append(names, role.Name)
	}
	if err := replaceGroupRoles(ctx, q, id, names); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	invalidateGroupMembers(ctx, q, id)
	audit.Record(ctx, q, audit.Event{
		Action:       "rbac.group.roles",
		ResourceType: "user_group",
		ResourceID:   id.String(),
		Summary:      "replaced group roles",
	})
	g, _ := q.GetUserGroupByID(ctx, id)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(groupToAPI(ctx, q, g))
}

func replaceGroupRoles(ctx context.Context, q *db.Queries, groupID uuid.UUID, roleNames []string) error {
	if err := q.ClearUserGroupRoles(ctx, groupID); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, name := range roleNames {
		name = strings.TrimSpace(strings.ToLower(name))
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		role, err := q.GetRoleByName(ctx, name)
		if err != nil {
			return fmt.Errorf("unknown role %q", name)
		}
		if err := q.AddUserGroupRole(ctx, db.AddUserGroupRoleParams{
			GroupID: groupID,
			RoleID:  role.ID,
		}); err != nil {
			return err
		}
	}
	return nil
}
