package oidc

import (
	"context"
	"fmt"
	"log"
	"strings"

	"gratia/internal/db"
	"gratia/internal/rbac"

	"github.com/google/uuid"
)

const mapKindRole = "role"
const mapKindGroup = "user_group"

// SyncFederatedGrants replaces source=oidc grants for this provider with the
// union of default_role and mapped claims. Local grants are never deleted.
func SyncFederatedGrants(ctx context.Context, q Store, userID uuid.UUID, provider db.GratiaOIDCProvider, claims Claims) error {
	pid := uuid.NullUUID{UUID: provider.ID, Valid: true}
	if err := q.ClearOIDCUserRolesForProvider(ctx, db.ClearOIDCUserRolesForProviderParams{
		UserID:         userID,
		OIDCProviderID: pid,
	}); err != nil {
		return fmt.Errorf("oidc clear roles: %w", err)
	}
	if err := q.ClearOIDCUserGroupMembersForProvider(ctx, db.ClearOIDCUserGroupMembersForProviderParams{
		UserID:         userID,
		OIDCProviderID: pid,
	}); err != nil {
		return fmt.Errorf("oidc clear groups: %w", err)
	}

	if err := assignFloorRole(ctx, q, userID, provider); err != nil {
		return err
	}

	mode := provider.GroupSyncMode
	if mode == "" || mode == "off" {
		return syncLegacyRole(ctx, q, userID)
	}
	if claims.GroupsOverage {
		log.Printf("oidc groups_overage provider_id=%s user_id=%s (floor role only)", provider.ID, userID)
		return syncLegacyRole(ctx, q, userID)
	}

	maps, err := q.ListOIDCGroupMaps(ctx, provider.ID)
	if err != nil {
		return fmt.Errorf("oidc list maps: %w", err)
	}
	tokens := claims.TokenSet(provider.GroupPrefix)
	tokenSet := map[string]struct{}{}
	for _, t := range tokens {
		tokenSet[t] = struct{}{}
	}

	wantRoles := mode == "roles" || mode == "groups_and_roles"
	wantGroups := mode == "groups" || mode == "groups_and_roles"

	for _, m := range maps {
		if _, ok := tokenSet[m.IdpValue]; !ok {
			continue
		}
		switch m.MapKind {
		case mapKindRole:
			if !wantRoles {
				continue
			}
			role, rerr := q.GetRoleByID(ctx, m.TargetID)
			if rerr != nil {
				continue
			}
			if strings.EqualFold(role.Name, rbac.RoleSuperadmin) {
				log.Printf("oidc skip mapped superadmin provider_id=%s", provider.ID)
				continue
			}
			_ = q.AssignOIDCUserRole(ctx, db.AssignOIDCUserRoleParams{
				UserID:         userID,
				RoleID:         role.ID,
				OIDCProviderID: uuid.NullUUID{UUID: provider.ID, Valid: true},
			})
		case mapKindGroup:
			if !wantGroups {
				continue
			}
			if _, gerr := q.GetUserGroupByID(ctx, m.TargetID); gerr != nil {
				continue
			}
			_ = q.AddOIDCUserGroupMember(ctx, db.AddOIDCUserGroupMemberParams{
				GroupID:        m.TargetID,
				UserID:         userID,
				OIDCProviderID: uuid.NullUUID{UUID: provider.ID, Valid: true},
			})
		}
	}
	return syncLegacyRole(ctx, q, userID)
}

func syncLegacyRole(ctx context.Context, q Store, userID uuid.UUID) error {
	codes, err := q.ListEffectivePermissionCodes(ctx, userID)
	if err != nil {
		return nil
	}
	legacy := rbac.LegacyRoleFromPermissions(codes)
	return q.SyncUserLegacyRole(ctx, db.SyncUserLegacyRoleParams{ID: userID, Role: legacy})
}

// ValidateMapTarget rejects mapping IdP values onto superadmin.
func ValidateMapTarget(kind, roleOrGroupName string) error {
	if kind == mapKindRole && strings.EqualFold(strings.TrimSpace(roleOrGroupName), rbac.RoleSuperadmin) {
		return ErrMapSuperadmin
	}
	return nil
}
