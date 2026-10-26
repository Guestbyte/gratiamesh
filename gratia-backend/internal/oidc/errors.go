package oidc

import "errors"

// Typed callback / provisioning failures. Handlers map these to oidc_error query codes.
var (
	ErrEmailMissing         = errors.New("email_missing")
	ErrEmailUnverified      = errors.New("email_unverified")
	ErrDomainBlocked        = errors.New("domain_blocked")
	ErrNotProvisioned       = errors.New("not_provisioned")
	ErrUserDisabled         = errors.New("user_disabled")
	ErrSubConflict          = errors.New("sub_conflict")
	ErrSubjectMissing       = errors.New("subject_missing")
	ErrState                = errors.New("state")
	ErrToken                = errors.New("token")
	ErrDenied               = errors.New("denied")
	ErrSilentFailed         = errors.New("sso_silent_failed")
	ErrDisabled             = errors.New("oidc_disabled")
	ErrProviderDisabled     = errors.New("provider_disabled")
	ErrDefaultRole          = errors.New("default_role_denied")
	ErrDomainConflict       = errors.New("oidc_domain_conflict")
	ErrJITDomains           = errors.New("jit_domains_required")
	ErrInvalidName          = errors.New("invalid_provider_name")
	ErrInvalidIssuer        = errors.New("invalid_issuer")
	ErrInvalidDomain        = errors.New("invalid_domain")
	ErrInvalidGroupSyncMode = errors.New("invalid_group_sync_mode")
	ErrMapSuperadmin        = errors.New("map_superadmin_denied")
)

// ErrorCode returns the stable UI query value for err.
func ErrorCode(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, ErrEmailMissing):
		return "email_missing"
	case errors.Is(err, ErrEmailUnverified):
		return "email_unverified"
	case errors.Is(err, ErrDomainBlocked):
		return "domain_blocked"
	case errors.Is(err, ErrNotProvisioned):
		return "not_provisioned"
	case errors.Is(err, ErrUserDisabled):
		return "user_disabled"
	case errors.Is(err, ErrSubConflict):
		return "sub_conflict"
	case errors.Is(err, ErrSubjectMissing):
		return "subject_missing"
	case errors.Is(err, ErrState):
		return "state"
	case errors.Is(err, ErrToken):
		return "token"
	case errors.Is(err, ErrDenied):
		return "denied"
	case errors.Is(err, ErrSilentFailed):
		return "sso_silent_failed"
	case errors.Is(err, ErrDisabled):
		return "oidc_disabled"
	case errors.Is(err, ErrProviderDisabled):
		return "provider_disabled"
	case errors.Is(err, ErrDefaultRole):
		return "default_role_denied"
	case errors.Is(err, ErrDomainConflict):
		return "oidc_domain_conflict"
	case errors.Is(err, ErrJITDomains):
		return "jit_domains_required"
	case errors.Is(err, ErrInvalidName):
		return "invalid_provider_name"
	case errors.Is(err, ErrInvalidIssuer):
		return "invalid_issuer"
	case errors.Is(err, ErrInvalidDomain):
		return "invalid_domain"
	case errors.Is(err, ErrInvalidGroupSyncMode):
		return "invalid_group_sync_mode"
	case errors.Is(err, ErrMapSuperadmin):
		return "map_superadmin"
	default:
		return "token"
	}
}
