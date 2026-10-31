package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"gratia/internal/alerts"
	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/rbac"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type roleAPI struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsSystem    bool      `json:"isSystem"`
	Permissions []string  `json:"permissions,omitempty"`
}

func roleToAPI(r db.GratiaRole, perms []string) roleAPI {
	if perms == nil {
		perms = []string{}
	}
	return roleAPI{
		ID:          r.ID,
		Name:        r.Name,
		Description: r.Description,
		IsSystem:    r.IsSystem,
		Permissions: perms,
	}
}

func requireAnyPerm(w http.ResponseWriter, r *http.Request, queries *db.Queries, codes ...string) bool {
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return false
	}
	id, err := uuid.Parse(userID)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return false
	}
	svc := rbac.Shared(queries)
	for _, code := range codes {
		ok, err := svc.HasPermission(r.Context(), id, code)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "authorization check failed")
			return false
		}
		if ok {
			return true
		}
	}
	if len(codes) > 0 {
		rbac.RecordDenial(r, queries, id, codes[0], "")
	}
	httpx.WriteError(w, http.StatusForbidden, "forbidden")
	return false
}

func replaceRolePermissions(ctx context.Context, q *db.Queries, roleID uuid.UUID, codes []string) error {
	if err := q.ClearRolePermissions(ctx, roleID); err != nil {
		return fmt.Errorf("clear permissions: %w", err)
	}
	seen := map[string]bool{}
	for _, code := range codes {
		code = strings.TrimSpace(code)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		if _, err := q.GetPermissionByCode(ctx, code); err != nil {
			return fmt.Errorf("unknown permission %q", code)
		}
		if err := q.AddRolePermissionByCode(ctx, db.AddRolePermissionByCodeParams{
			RoleID: roleID,
			Code:   code,
		}); err != nil {
			return fmt.Errorf("add permission %q: %w", code, err)
		}
	}
	return nil
}

func ListRBACPermissions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	if !requireAnyPerm(w, r, q, rbac.PermRBACAssign, rbac.PermRBACManage, rbac.PermUIAdminAccess) {
		return
	}
	rows, err := q.ListPermissions(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/rbac", err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, p := range rows {
		out = append(out, map[string]any{
			"id":           p.ID,
			"code":         p.Code,
			"description":  p.Description,
			"assignableTo": p.AssignableTo,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func ListRBACRoles(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	if !requireAnyPerm(w, r, q, rbac.PermRBACAssign, rbac.PermRBACManage) {
		return
	}
	roles, err := q.ListRoles(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/rbac", err)
		return
	}
	out := make([]roleAPI, 0, len(roles))
	for _, role := range roles {
		codes, err := q.ListRolePermissionCodes(ctx, role.ID)
		if err != nil {
			httpx.WriteInternalError(w, "handlers/rbac", err)
			return
		}
		out = append(out, roleToAPI(role, codes))
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func GetRBACRole(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if !requireAnyPerm(w, r, q, rbac.PermRBACAssign, rbac.PermRBACManage) {
		return
	}
	role, err := q.GetRoleByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	codes, err := q.ListRolePermissionCodes(ctx, role.ID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/rbac", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(roleToAPI(role, codes))
}

func CreateRBACRole(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	if !requirePermission(w, r, q, rbac.PermRBACManage) {
		return
	}
	var req struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Permissions []string `json:"permissions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	name := strings.TrimSpace(strings.ToLower(req.Name))
	if name == "" || len(name) > 64 {
		httpx.WriteError(w, http.StatusBadRequest, "name required (max 64)")
		return
	}
	role, err := q.CreateRole(ctx, db.CreateRoleParams{
		Name:        name,
		Description: strings.TrimSpace(req.Description),
	})
	if err != nil {
		httpx.WriteError(w, http.StatusConflict, "role already exists")
		return
	}
	if err := replaceRolePermissions(ctx, q, role.ID, req.Permissions); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	codes, _ := q.ListRolePermissionCodes(ctx, role.ID)
	audit.Record(ctx, q, audit.Event{
		Action:       "rbac.role.create",
		ResourceType: "role",
		ResourceID:   role.ID.String(),
		ResourceName: role.Name,
		Summary:      "created custom role",
	})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(roleToAPI(role, codes))
}

func PatchRBACRole(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if !requirePermission(w, r, q, rbac.PermRBACManage) {
		return
	}
	existing, err := q.GetRoleByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if existing.IsSystem {
		httpx.WriteError(w, http.StatusForbidden, "system roles cannot be renamed")
		return
	}
	var req struct {
		Name        *string  `json:"name"`
		Description *string  `json:"description"`
		Permissions []string `json:"permissions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	name := existing.Name
	desc := existing.Description
	if req.Name != nil {
		name = strings.TrimSpace(strings.ToLower(*req.Name))
		if name == "" {
			httpx.WriteError(w, http.StatusBadRequest, "name required")
			return
		}
	}
	if req.Description != nil {
		desc = strings.TrimSpace(*req.Description)
	}
	role, err := q.UpdateRoleMeta(ctx, db.UpdateRoleMetaParams{
		ID:          id,
		Name:        name,
		Description: desc,
	})
	if err != nil {
		httpx.WriteError(w, http.StatusConflict, "update failed")
		return
	}
	if req.Permissions != nil {
		if err := replaceRolePermissions(ctx, q, id, req.Permissions); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	codes, _ := q.ListRolePermissionCodes(ctx, id)
	audit.Record(ctx, q, audit.Event{
		Action:       "rbac.role.update",
		ResourceType: "role",
		ResourceID:   id.String(),
		ResourceName: role.Name,
		Summary:      "updated custom role",
	})
	rbac.Shared(q).InvalidateAll()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(roleToAPI(role, codes))
}

func PutRBACRolePermissions(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if !requirePermission(w, r, q, rbac.PermRBACManage) {
		return
	}
	role, err := q.GetRoleByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if role.IsSystem {
		httpx.WriteError(w, http.StatusForbidden, "system role matrix is immutable")
		return
	}
	var req struct {
		Permissions []string `json:"permissions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if err := replaceRolePermissions(ctx, q, id, req.Permissions); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	codes, _ := q.ListRolePermissionCodes(ctx, id)
	audit.Record(ctx, q, audit.Event{
		Action:       "rbac.role.permissions",
		ResourceType: "role",
		ResourceID:   id.String(),
		ResourceName: role.Name,
		Summary:      "replaced role permissions",
	})
	alerts.MaybeRbacRolePermissionsChanged(ctx, q, id, role.Name, req.Permissions)
	rbac.Shared(q).InvalidateAll()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(roleToAPI(role, codes))
}

func DeleteRBACRole(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if !requirePermission(w, r, q, rbac.PermRBACManage) {
		return
	}
	role, err := q.GetRoleByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if role.IsSystem {
		httpx.WriteError(w, http.StatusForbidden, "system roles cannot be deleted")
		return
	}
	if err := q.DeleteRole(ctx, id); err != nil {
		httpx.WriteInternalError(w, "handlers/rbac", err)
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action:       "rbac.role.delete",
		ResourceType: "role",
		ResourceID:   id.String(),
		ResourceName: role.Name,
		Summary:      "deleted custom role",
	})
	rbac.Shared(q).InvalidateAll()
	w.WriteHeader(http.StatusNoContent)
}

func GetUserRoles(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	caller, ok := currentUser(w, r, q)
	if !ok {
		return
	}
	if caller.ID != id {
		if !requireAnyPerm(w, r, q, rbac.PermUsersRead, rbac.PermRBACAssign, rbac.PermRBACManage) {
			return
		}
	}
	roles, err := q.ListUserRoles(ctx, id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/rbac", err)
		return
	}
	out := make([]roleAPI, 0, len(roles))
	for _, role := range roles {
		out = append(out, roleToAPI(role, nil))
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func PutUserRoles(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	uid, err := auth.CurrentUserID(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	callerID, err := uuid.Parse(uid)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	svc := rbac.Shared(q)
	canManage, _ := svc.HasPermission(ctx, callerID, rbac.PermRBACManage)
	canAssign, _ := svc.HasPermission(ctx, callerID, rbac.PermRBACAssign)
	if !canManage && !canAssign {
		rbac.RecordDenial(r, q, callerID, rbac.PermRBACAssign, "")
		httpx.WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	var req struct {
		RoleIDs   []uuid.UUID `json:"roleIds"`
		RoleNames []string    `json:"roleNames"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if _, err := q.GetUserByID(ctx, id); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "user not found")
		return
	}

	wanted := make([]db.GratiaRole, 0)
	seen := map[uuid.UUID]bool{}
	for _, rid := range req.RoleIDs {
		role, err := q.GetRoleByID(ctx, rid)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "unknown role id")
			return
		}
		if !seen[role.ID] {
			wanted = append(wanted, role)
			seen[role.ID] = true
		}
	}
	for _, name := range req.RoleNames {
		name = strings.TrimSpace(strings.ToLower(name))
		if name == "" {
			continue
		}
		role, err := q.GetRoleByName(ctx, name)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "unknown role: "+name)
			return
		}
		if !seen[role.ID] {
			wanted = append(wanted, role)
			seen[role.ID] = true
		}
	}
	if len(wanted) == 0 {
		httpx.WriteError(w, http.StatusBadRequest, "at least one role required")
		return
	}
	if !canManage {
		for _, role := range wanted {
			if !role.IsSystem {
				httpx.WriteError(w, http.StatusForbidden, "rbac.assign can only assign system roles")
				return
			}
		}
	}

	saRole, err := q.GetRoleByName(ctx, rbac.RoleSuperadmin)
	if err == nil {
		hadSA := false
		cur, _ := q.ListUserRoles(ctx, id)
		for _, rr := range cur {
			if rr.ID == saRole.ID {
				hadSA = true
				break
			}
		}
		willHave := false
		for _, rr := range wanted {
			if rr.ID == saRole.ID {
				willHave = true
				break
			}
		}
		if hadSA && !willHave {
			n, _ := q.CountUsersWithRole(ctx, saRole.ID)
			if n <= 1 {
				httpx.WriteError(w, http.StatusConflict, "cannot remove the last superadmin")
				return
			}
		}
	}

	if err := q.ClearUserRoles(ctx, id); err != nil {
		httpx.WriteInternalError(w, "handlers/rbac", err)
		return
	}
	grantedBy := uuid.NullUUID{UUID: callerID, Valid: true}
	for _, role := range wanted {
		if err := q.AssignUserRole(ctx, db.AssignUserRoleParams{
			UserID:    id,
			RoleID:    role.ID,
			GrantedBy: grantedBy,
		}); err != nil {
			httpx.WriteInternalError(w, "handlers/rbac", err)
			return
		}
	}
	_ = svc.SyncLegacyRole(ctx, id)
	svc.Invalidate(id)

	out := make([]roleAPI, 0, len(wanted))
	names := make([]string, 0, len(wanted))
	for _, role := range wanted {
		out = append(out, roleToAPI(role, nil))
		names = append(names, role.Name)
	}
	audit.Record(ctx, q, audit.Event{
		Action:       "rbac.user.roles",
		ResourceType: "user",
		ResourceID:   id.String(),
		Summary:      "replaced user roles",
		Detail:       map[string]interface{}{"roles": names},
	})
	alerts.MaybeRbacUserRolesChanged(ctx, q, id, names)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
