package oidc

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/rbac"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// Outcome labels used in audit logs (oidc_success, oidc_provision, oidc_link).
const (
	OutcomeLogin     = "oidc_success"
	OutcomeProvision = "oidc_provision"
	OutcomeLink      = "oidc_link"
)

// Store is the persistence surface ResolveOrProvision / SyncFederatedGrants need.
type Store interface {
	GetOIDCUserLinkByIssuerSubject(ctx context.Context, arg db.GetOIDCUserLinkByIssuerSubjectParams) (db.GratiaOIDCUserLink, error)
	GetOIDCUserLinkByUserProvider(ctx context.Context, arg db.GetOIDCUserLinkByUserProviderParams) (db.GratiaOIDCUserLink, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (db.GratiaUser, error)
	GetUserByEmail(ctx context.Context, email string) (db.GratiaUser, error)
	CreateOIDCUser(ctx context.Context, arg db.CreateOIDCUserParams) (db.GratiaUser, error)
	InsertOIDCUserLink(ctx context.Context, arg db.InsertOIDCUserLinkParams) (db.GratiaOIDCUserLink, error)
	TouchOIDCUserLink(ctx context.Context, id uuid.UUID) error
	UpdateUserAuthMethod(ctx context.Context, arg db.UpdateUserAuthMethodParams) error
	GetRoleByName(ctx context.Context, name string) (db.GratiaRole, error)
	AssignOIDCUserRole(ctx context.Context, arg db.AssignOIDCUserRoleParams) error
	ListOIDCGroupMaps(ctx context.Context, providerID uuid.UUID) ([]db.GratiaOIDCGroupMap, error)
	ClearOIDCUserRolesForProvider(ctx context.Context, arg db.ClearOIDCUserRolesForProviderParams) error
	ClearOIDCUserGroupMembersForProvider(ctx context.Context, arg db.ClearOIDCUserGroupMembersForProviderParams) error
	GetUserGroupByName(ctx context.Context, name string) (db.GratiaUserGroup, error)
	GetUserGroupByID(ctx context.Context, id uuid.UUID) (db.GratiaUserGroup, error)
	GetRoleByID(ctx context.Context, id uuid.UUID) (db.GratiaRole, error)
	AddOIDCUserGroupMember(ctx context.Context, arg db.AddOIDCUserGroupMemberParams) error
	SyncUserLegacyRole(ctx context.Context, arg db.SyncUserLegacyRoleParams) error
	ListEffectivePermissionCodes(ctx context.Context, userID uuid.UUID) ([]string, error)
}

// ResolveResult is the GM user after JIT / link / returning login.
type ResolveResult struct {
	User    db.GratiaUser
	Outcome string
}

// ResolveOrProvision implements PLAN_OIDC_SSO.md §7.3.
func ResolveOrProvision(ctx context.Context, q Store, provider db.GratiaOIDCProvider, claims Claims) (ResolveResult, error) {
	if strings.TrimSpace(claims.Subject) == "" {
		return ResolveResult{}, ErrSubjectMissing
	}
	email, err := NormalizeEmail(claims.Email)
	if err != nil {
		return ResolveResult{}, ErrEmailMissing
	}
	if provider.RequireEmailVerified && !claims.EmailVerified {
		return ResolveResult{}, ErrEmailUnverified
	}
	host := EmailDomain(email)
	// A non-empty allowlist applies to every login, including an existing (issuer, sub) link.
	// Shrinking the list must lock out returning users. JIT off with an empty list stays invite-only.
	if len(provider.AllowedEmailDomains) > 0 && !DomainAllowed(host, provider.AllowedEmailDomains) {
		return ResolveResult{}, ErrDomainBlocked
	}

	link, err := q.GetOIDCUserLinkByIssuerSubject(ctx, db.GetOIDCUserLinkByIssuerSubjectParams{
		Issuer:  provider.Issuer,
		Subject: claims.Subject,
	})
	if err == nil {
		user, uerr := q.GetUserByID(ctx, link.UserID)
		if uerr != nil {
			return ResolveResult{}, fmt.Errorf("oidc load user: %w", uerr)
		}
		if !user.Enabled {
			return ResolveResult{}, ErrUserDisabled
		}
		_ = q.TouchOIDCUserLink(ctx, link.ID)
		if serr := SyncFederatedGrants(ctx, q, user.ID, provider, claims); serr != nil {
			return ResolveResult{}, serr
		}
		user, _ = q.GetUserByID(ctx, user.ID)
		return ResolveResult{User: user, Outcome: OutcomeLogin}, nil
	}
	if !isNoRows(err) {
		return ResolveResult{}, fmt.Errorf("oidc lookup link: %w", err)
	}

	existing, err := q.GetUserByEmail(ctx, email)
	if err == nil {
		return linkExisting(ctx, q, provider, claims, email, existing)
	}
	if !isNoRows(err) {
		return ResolveResult{}, fmt.Errorf("oidc lookup email: %w", err)
	}
	if !provider.JitEnabled {
		return ResolveResult{}, ErrNotProvisioned
	}
	if !DomainAllowed(host, provider.AllowedEmailDomains) {
		return ResolveResult{}, ErrDomainBlocked
	}

	name := SanitizeText(claims.Name, 120)
	if name == "" {
		name, _, _ = strings.Cut(email, "@")
	}
	user, err := q.CreateOIDCUser(ctx, db.CreateOIDCUserParams{
		Email: email,
		Name:  name,
		Role:  rbac.LegacyRoleUser,
	})
	if err != nil {
		if isUniqueViolation(err) {
			existing, lerr := q.GetUserByEmail(ctx, email)
			if lerr != nil {
				return ResolveResult{}, fmt.Errorf("oidc unique retry: %w", lerr)
			}
			return linkExisting(ctx, q, provider, claims, email, existing)
		}
		return ResolveResult{}, fmt.Errorf("oidc jit create: %w", err)
	}
	if _, err := q.InsertOIDCUserLink(ctx, db.InsertOIDCUserLinkParams{
		UserID:      user.ID,
		ProviderID:  provider.ID,
		Issuer:      provider.Issuer,
		Subject:     claims.Subject,
		EmailAtLink: pgtype.Text{String: email, Valid: true},
	}); err != nil {
		return ResolveResult{}, fmt.Errorf("oidc jit link: %w", err)
	}
	if err := assignFloorRole(ctx, q, user.ID, provider); err != nil {
		return ResolveResult{}, err
	}
	if err := SyncFederatedGrants(ctx, q, user.ID, provider, claims); err != nil {
		return ResolveResult{}, err
	}
	user, _ = q.GetUserByID(ctx, user.ID)
	return ResolveResult{User: user, Outcome: OutcomeProvision}, nil
}

func linkExisting(ctx context.Context, q Store, provider db.GratiaOIDCProvider, claims Claims, email string, existing db.GratiaUser) (ResolveResult, error) {
	if !existing.Enabled {
		return ResolveResult{}, ErrUserDisabled
	}
	host := EmailDomain(email)
	if !DomainAllowed(host, provider.AllowedEmailDomains) {
		// Do not auto-link seed/partner accounts outside the allowlist.
		return ResolveResult{}, ErrDomainBlocked
	}
	if !claims.EmailVerified && provider.RequireEmailVerified {
		return ResolveResult{}, ErrEmailUnverified
	}

	_, err := q.GetOIDCUserLinkByUserProvider(ctx, db.GetOIDCUserLinkByUserProviderParams{
		UserID:     existing.ID,
		ProviderID: provider.ID,
	})
	if err == nil {
		return ResolveResult{}, ErrSubConflict
	}
	if err != nil && !isNoRows(err) {
		return ResolveResult{}, fmt.Errorf("oidc existing link: %w", err)
	}

	if _, err := q.InsertOIDCUserLink(ctx, db.InsertOIDCUserLinkParams{
		UserID:      existing.ID,
		ProviderID:  provider.ID,
		Issuer:      provider.Issuer,
		Subject:     claims.Subject,
		EmailAtLink: pgtype.Text{String: email, Valid: true},
	}); err != nil {
		if isUniqueViolation(err) {
			return ResolveResult{}, ErrSubConflict
		}
		return ResolveResult{}, fmt.Errorf("oidc insert link: %w", err)
	}

	method := existing.AuthMethod
	switch method {
	case "local":
		method = "local_and_oidc"
	case "":
		if existing.PasswordHash != "" {
			method = "local_and_oidc"
		} else {
			method = "oidc"
		}
	case "oidc":
		// second IdP on an OIDC-only user
	default:
		if method != "local_and_oidc" {
			method = "local_and_oidc"
		}
	}
	if err := q.UpdateUserAuthMethod(ctx, db.UpdateUserAuthMethodParams{ID: existing.ID, AuthMethod: method}); err != nil {
		return ResolveResult{}, fmt.Errorf("oidc auth_method: %w", err)
	}
	if err := SyncFederatedGrants(ctx, q, existing.ID, provider, claims); err != nil {
		return ResolveResult{}, err
	}
	user, _ := q.GetUserByID(ctx, existing.ID)
	return ResolveResult{User: user, Outcome: OutcomeLink}, nil
}

func assignFloorRole(ctx context.Context, q Store, userID uuid.UUID, provider db.GratiaOIDCProvider) error {
	roleName := strings.TrimSpace(provider.DefaultRole)
	if roleName == "" {
		roleName = rbac.RoleOperator
	}
	role, err := q.GetRoleByName(ctx, roleName)
	if err != nil {
		return fmt.Errorf("oidc default_role %s: %w", roleName, err)
	}
	return q.AssignOIDCUserRole(ctx, db.AssignOIDCUserRoleParams{
		UserID:         userID,
		RoleID:         role.ID,
		OIDCProviderID: uuid.NullUUID{UUID: provider.ID, Valid: true},
	})
}

func isNoRows(err error) bool {
	return errors.Is(err, pgx.ErrNoRows) || (err != nil && err.Error() == pgx.ErrNoRows.Error())
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return true
	}
	return false
}
