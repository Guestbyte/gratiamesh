// Package resourceacl is a deny-by-default allow-list on agents, knowledge, and data products.
// No rows means only the owner/sponsor and rbac.manage (admin/root) may access the resource.
// Personal collections (knowledge_personal) stay owner-only even for rbac.manage.
package resourceacl

import (
	"context"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/rbac"

	"github.com/google/uuid"
)

const (
	TypeAgent       = "agent"
	TypeKnowledge   = "knowledge"
	TypeDataProduct = "data_product"

	LevelRead  = "read"
	LevelWrite = "write"
)

// Visible reports whether the caller may use this resource.
// Deny by default: 0 ACL rows allows only the resource principal (sponsor/owner) and rbac.manage.
// Fails closed when no user is in context. Personal collections stay owner-only.
func Visible(ctx context.Context, q *db.Queries, resourceType string, resourceID, principal uuid.UUID) (bool, error) {
	if q == nil || resourceID == uuid.Nil {
		return true, nil
	}
	uid, manage, err := callerScope(ctx, q)
	if err != nil {
		return false, err
	}
	if manage {
		// Mis Documentos stay owner-only even for rbac.manage (root).
		if resourceType == TypeKnowledge && isPersonalKnowledge(ctx, resourceID) {
			return uid != uuid.Nil && principal == uid, nil
		}
		return true, nil
	}
	return visibleFor(ctx, q, uid, resourceType, resourceID, principal)
}

// HasACL reports whether the resource has any allow-list rows configured.
func HasACL(ctx context.Context, q *db.Queries, resourceType string, resourceID uuid.UUID) (bool, error) {
	if q == nil || resourceID == uuid.Nil {
		return false, nil
	}
	n, err := aclRowCount(ctx, q, resourceType, resourceID)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// FilterAgents drops agents the caller cannot use.
func FilterAgents(ctx context.Context, q *db.Queries, agents []db.GratiaAgent) ([]db.GratiaAgent, error) {
	if q == nil || len(agents) == 0 {
		return agents, nil
	}
	uid, manage, err := callerScope(ctx, q)
	if err != nil || manage {
		return agents, err
	}
	out := make([]db.GratiaAgent, 0, len(agents))
	for _, agent := range agents {
		ok, err := visibleFor(ctx, q, uid, TypeAgent, agent.ID, agent.SponsorID)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, agent)
		}
	}
	return out, nil
}

// FilterKnowledge drops collections the caller cannot use.
func FilterKnowledge(ctx context.Context, q *db.Queries, items []db.GratiaKnowledge) ([]db.GratiaKnowledge, error) {
	if q == nil || len(items) == 0 {
		return items, nil
	}
	uid, manage, err := callerScope(ctx, q)
	if err != nil {
		return items, err
	}
	out := make([]db.GratiaKnowledge, 0, len(items))
	for _, item := range items {
		ok := manage && !isPersonalKnowledge(ctx, item.ID)
		if !ok {
			var err error
			if ok, err = visibleFor(ctx, q, uid, TypeKnowledge, item.ID, uuidOrNil(item.OwnerUserID)); err != nil {
				return nil, err
			}
		}
		if ok {
			out = append(out, item)
		}
	}
	return out, nil
}

// FilterKnowledgeIDs keeps the knowledge ids the caller may retrieve.
// Missing rows are dropped. Restricted rows fail closed when no user is in context.
func FilterKnowledgeIDs(ctx context.Context, q *db.Queries, ids []uuid.UUID) ([]uuid.UUID, error) {
	if q == nil || len(ids) == 0 {
		return ids, nil
	}
	uid, manage, err := callerScope(ctx, q)
	if err != nil {
		return ids, err
	}
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if manage && !isPersonalKnowledge(ctx, id) {
			out = append(out, id)
			continue
		}
		row, err := q.GetKnowledgeByID(ctx, id)
		if err != nil {
			continue
		}
		ok, err := visibleFor(ctx, q, uid, TypeKnowledge, id, uuidOrNil(row.OwnerUserID))
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, id)
		}
	}
	return out, nil
}

// FilterDataProductIDs keeps the data product ids visible to the caller.
// Missing rows are dropped. Restricted rows fail closed when no user is in context.
func FilterDataProductIDs(ctx context.Context, q *db.Queries, ids []uuid.UUID) ([]uuid.UUID, error) {
	if q == nil || len(ids) == 0 {
		return ids, nil
	}
	uid, manage, err := callerScope(ctx, q)
	if err != nil || manage {
		return ids, err
	}
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		dp, err := q.GetDataProductByID(ctx, id)
		if err != nil {
			continue
		}
		ok, err := visibleFor(ctx, q, uid, TypeDataProduct, id, uuidOrNil(dp.OwnerUserID))
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, id)
		}
	}
	return out, nil
}

// CanWriteDataProduct reports whether the caller has an explicit access_level='write'
// grant in resource_acl for dpID (directly or via group). Fails closed without a user.
func CanWriteDataProduct(ctx context.Context, q *db.Queries, dpID uuid.UUID) (bool, error) {
	if q == nil || dpID == uuid.Nil {
		return false, nil
	}
	uid, ok := userID(ctx)
	if !ok {
		return false, nil
	}
	return q.ResourceACLAllowsUserWrite(ctx, db.ResourceACLAllowsUserWriteParams{
		ResourceType: TypeDataProduct,
		ResourceID:   dpID,
		UserID:       uid,
	})
}

// WritableDataProductIDs returns the subset of ids for which the caller holds an
// explicit access_level='write' grant in resource_acl.
func WritableDataProductIDs(ctx context.Context, q *db.Queries, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	if q == nil || len(ids) == 0 {
		return nil, nil
	}
	var out map[uuid.UUID]bool
	for _, id := range ids {
		ok, err := CanWriteDataProduct(ctx, q, id)
		if err != nil {
			return nil, err
		}
		if ok {
			if out == nil {
				out = make(map[uuid.UUID]bool)
			}
			out[id] = true
		}
	}
	return out, nil
}

func callerScope(ctx context.Context, q *db.Queries) (uid uuid.UUID, manage bool, err error) {
	uid, ok := userID(ctx)
	if !ok {
		return uuid.Nil, false, nil
	}
	manage, err = rbac.Shared(q).HasPermission(ctx, uid, rbac.PermRBACManage)
	if err != nil {
		return uuid.Nil, false, err
	}
	if !manage {
		manage, err = rbac.Shared(q).HasPermission(ctx, uid, rbac.PermUsersManage)
		if err != nil {
			return uuid.Nil, false, err
		}
	}
	return uid, manage, nil
}

func visibleFor(ctx context.Context, q *db.Queries, uid uuid.UUID, resourceType string, resourceID, principal uuid.UUID) (bool, error) {
	if uid != uuid.Nil && principal != uuid.Nil && principal == uid {
		return true, nil
	}
	n, err := aclRowCount(ctx, q, resourceType, resourceID)
	if err != nil {
		return false, err
	}
	// Mis Documentos: owner-only, even with ACL rows (non-owners returned above).
	if resourceType == TypeKnowledge && isPersonalKnowledge(ctx, resourceID) {
		return false, nil
	}
	if n == 0 {
		return false, nil
	}
	if uid == uuid.Nil {
		return false, nil
	}
	return q.ResourceACLAllowsUser(ctx, db.ResourceACLAllowsUserParams{
		ResourceType: resourceType,
		ResourceID:   resourceID,
		UserID:       uid,
	})
}

func isPersonalKnowledge(ctx context.Context, id uuid.UUID) bool {
	if db.Pool == nil {
		return false
	}
	var ok bool
	// Fail closed: on error treat the collection as personal.
	if err := db.Pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM gratia.knowledge_personal WHERE knowledge_id = $1)", id).Scan(&ok); err != nil {
		return true
	}
	return ok
}

func aclRowCount(ctx context.Context, q *db.Queries, resourceType string, resourceID uuid.UUID) (int64, error) {
	if n, ok := cachedACLCount(resourceType, resourceID); ok {
		return n, nil
	}
	n, err := q.CountResourceACL(ctx, db.CountResourceACLParams{
		ResourceType: resourceType,
		ResourceID:   resourceID,
	})
	if err != nil {
		return 0, err
	}
	storeACLCount(resourceType, resourceID, n)
	return n, nil
}

func userID(ctx context.Context) (uuid.UUID, bool) {
	raw, err := auth.CurrentUserID(ctx)
	if err != nil {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

func uuidOrNil(id uuid.NullUUID) uuid.UUID {
	if !id.Valid {
		return uuid.Nil
	}
	return id.UUID
}

// DocACLScope returns the caller's group IDs and whether they bypass document-level ACL
// (rbac.manage permission or matching resource owner). Fails closed (empty groups, no bypass)
// when no user is present in ctx.
func DocACLScope(ctx context.Context, q *db.Queries, ownerID uuid.UUID) ([]uuid.UUID, bool, error) {
	if q == nil {
		return nil, true, nil
	}
	uid, manage, err := callerScope(ctx, q)
	if err != nil {
		return nil, false, err
	}
	if manage || (uid != uuid.Nil && ownerID != uuid.Nil && uid == ownerID) {
		return nil, true, nil
	}
	if uid == uuid.Nil {
		return []uuid.UUID{}, false, nil
	}
	groups, err := q.ListGroupsForUser(ctx, uid)
	if err != nil {
		return nil, false, err
	}
	out := make([]uuid.UUID, 0, len(groups))
	for _, g := range groups {
		out = append(out, g.ID)
	}
	return out, false, nil
}

// DocAllowed reports whether a document with allowedGroups is visible to a caller with userGroups.
func DocAllowed(allowedGroups, userGroups []uuid.UUID, bypass bool) bool {
	if bypass || len(allowedGroups) == 0 {
		return true
	}
	if len(userGroups) == 0 {
		return false
	}
	set := make(map[uuid.UUID]struct{}, len(userGroups))
	for _, g := range userGroups {
		set[g] = struct{}{}
	}
	for _, g := range allowedGroups {
		if _, ok := set[g]; ok {
			return true
		}
	}
	return false
}
