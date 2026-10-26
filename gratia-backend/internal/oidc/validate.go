package oidc

import (
	"fmt"
	"regexp"
	"strings"
)

var providerNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

var defaultRoleDenylist = map[string]struct{}{
	"admin":      {},
	"superadmin": {},
}

var syncModes = map[string]struct{}{
	"off":              {},
	"groups":           {},
	"roles":            {},
	"groups_and_roles": {},
}

// ProviderInput is the admin create/update payload after HTTP decode.
type ProviderInput struct {
	Name                 string
	DisplayName          string
	Issuer               string
	ClientID             string
	RedirectURI          string
	Scopes               string
	Enabled              bool
	IsDefault            bool
	SortOrder            int32
	EmailDomains         []string
	EmailClaim           string
	NameClaim            string
	GroupsClaim          string
	JITEnabled           bool
	DefaultRole          string
	AllowedEmailDomains  []string
	RequireEmailVerified bool
	GroupSyncMode        string
	GroupPrefix          string
}

// NormalizeAndValidate mutates in to canonical form and returns a 422-style error.
func NormalizeAndValidate(in *ProviderInput) error {
	in.Name = strings.ToLower(strings.TrimSpace(in.Name))
	if !providerNameRe.MatchString(in.Name) {
		return fmt.Errorf("%w: use lowercase slug (a-z, 0-9, hyphen)", ErrInvalidName)
	}
	in.DisplayName = SanitizeText(in.DisplayName, 80)
	if in.DisplayName == "" {
		in.DisplayName = in.Name
	}
	in.Issuer = strings.TrimRight(strings.TrimSpace(in.Issuer), "/")
	if err := ValidateIssuerURL(in.Issuer); err != nil {
		return err
	}
	in.ClientID = strings.TrimSpace(in.ClientID)
	if !validClientID(in.ClientID) {
		return fmt.Errorf("%w: client_id required", ErrInvalidIssuer)
	}
	// Ignore any admin-supplied ACS. Authorization and token exchange use this value.
	in.RedirectURI = CanonicalRedirectURI()
	scopes, err := normalizeScopes(in.Scopes)
	if err != nil {
		return err
	}
	in.Scopes = scopes
	if in.EmailClaim == "" {
		in.EmailClaim = "email"
	}
	if in.NameClaim == "" {
		in.NameClaim = "name"
	}
	if in.GroupsClaim == "" {
		in.GroupsClaim = "groups"
	}
	if !ValidClaimName(in.EmailClaim) || !ValidClaimName(in.NameClaim) || !ValidClaimName(in.GroupsClaim) {
		return fmt.Errorf("%w: claim", ErrInvalidIssuer)
	}
	in.GroupPrefix = SanitizeText(in.GroupPrefix, 64)
	if in.DefaultRole == "" {
		in.DefaultRole = "operator"
	}
	in.DefaultRole = strings.ToLower(strings.TrimSpace(in.DefaultRole))
	if err := ValidateDefaultRole(in.DefaultRole); err != nil {
		return err
	}
	if in.GroupSyncMode == "" {
		in.GroupSyncMode = "groups_and_roles"
	}
	if _, ok := syncModes[in.GroupSyncMode]; !ok {
		return fmt.Errorf("%w: %q", ErrInvalidGroupSyncMode, in.GroupSyncMode)
	}
	domains, err := NormalizeDomains(in.AllowedEmailDomains)
	if err != nil {
		return err
	}
	in.AllowedEmailDomains = domains
	hrd, err := NormalizeDomains(in.EmailDomains)
	if err != nil {
		return err
	}
	in.EmailDomains = hrd
	if in.JITEnabled && len(in.AllowedEmailDomains) == 0 {
		return ErrJITDomains
	}
	if in.Enabled && in.JITEnabled && len(in.AllowedEmailDomains) == 0 {
		return ErrJITDomains
	}
	return nil
}

// ValidateDefaultRole rejects JIT floor roles that would mint console admins.
func ValidateDefaultRole(name string) error {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return ErrDefaultRole
	}
	if _, blocked := defaultRoleDenylist[n]; blocked {
		return ErrDefaultRole
	}
	return nil
}

// HRDConflict reports overlapping Home Realm Discovery domains among enabled providers.
func HRDConflict(selfName string, selfDomains []string, others []struct {
	Name    string
	Enabled bool
	Domains []string
}) string {
	if len(selfDomains) == 0 {
		return ""
	}
	for _, o := range others {
		if !o.Enabled || strings.EqualFold(o.Name, selfName) {
			continue
		}
		if hit := OverlappingDomains(selfDomains, o.Domains); hit != "" {
			return hit
		}
	}
	return ""
}
