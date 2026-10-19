package oidc

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// Claims is the identity + group payload extracted from a verified id_token
// (plus optional unverified access-token group/role claims).
type Claims struct {
	Subject       string
	Issuer        string
	Email         string
	EmailVerified bool
	Name          string
	Groups        []string
	Roles         []string
	GroupsOverage bool
	Raw           map[string]any
}

// ExtraConfig is oidc_providers.extra.
type ExtraConfig struct {
	RolesClaim  string `json:"roles_claim"`
	UseAppRoles bool   `json:"use_app_roles"`
	Tenant      string `json:"tenant"`
}

func ParseExtra(raw []byte) ExtraConfig {
	var e ExtraConfig
	if len(raw) == 0 {
		return e
	}
	_ = json.Unmarshal(raw, &e)
	return e
}

// ParseClaims reads standard + configured claim names from the id_token map.
func ParseClaims(raw map[string]any, emailClaim, nameClaim, groupsClaim string, extra ExtraConfig) Claims {
	if raw == nil {
		raw = map[string]any{}
	}
	if emailClaim == "" {
		emailClaim = "email"
	}
	if nameClaim == "" {
		nameClaim = "name"
	}
	if groupsClaim == "" {
		groupsClaim = "groups"
	}
	c := Claims{Raw: raw}
	c.Subject = firstString(raw, "sub")
	c.Issuer = firstString(raw, "iss")
	c.Email = firstString(raw, emailClaim)
	if c.Email == "" {
		c.Email = firstString(raw, "preferred_username")
	}
	c.Name = firstString(raw, nameClaim)
	c.EmailVerified = parseVerified(raw["email_verified"])
	c.Groups = ExtractClaimValues(raw, groupsClaim)
	rolesClaim := extra.RolesClaim
	if rolesClaim == "" {
		rolesClaim = "roles"
	}
	c.Roles = ExtractClaimValues(raw, rolesClaim)
	if len(c.Roles) == 0 {
		c.Roles = ExtractClaimValues(raw, "realm_access.roles")
	}
	if _, ok := raw["_claim_names"]; ok {
		c.GroupsOverage = true
	}
	if _, ok := raw["_claim_sources"]; ok {
		c.GroupsOverage = true
	}
	return c
}

// MergeAccessTokenClaims adds groups/roles from an access token payload without
// using it for identity (iss/sub/email stay from the verified id_token).
func (c *Claims) MergeAccessTokenClaims(accessToken, groupsClaim, rolesClaim string) {
	payload := decodeJWTPayload(accessToken)
	if payload == nil {
		return
	}
	if _, ok := payload["_claim_names"]; ok {
		c.GroupsOverage = true
		return
	}
	if groupsClaim == "" {
		groupsClaim = "groups"
	}
	if rolesClaim == "" {
		rolesClaim = "roles"
	}
	c.Groups = uniqueStrings(append(c.Groups, ExtractClaimValues(payload, groupsClaim)...))
	c.Roles = uniqueStrings(append(c.Roles, ExtractClaimValues(payload, rolesClaim)...))
	if len(ExtractClaimValues(payload, "realm_access.roles")) > 0 {
		c.Roles = uniqueStrings(append(c.Roles, ExtractClaimValues(payload, "realm_access.roles")...))
	}
}

// TokenSet is groups ∪ roles after optional prefix filter (for SyncFederatedGrants).
func (c Claims) TokenSet(prefix string) []string {
	all := uniqueStrings(append(append([]string{}, c.Groups...), c.Roles...))
	if prefix == "" {
		return all
	}
	out := make([]string, 0, len(all))
	for _, t := range all {
		if strings.HasPrefix(t, prefix) {
			out = append(out, t)
		}
	}
	return out
}

// ExtractClaimValues walks a dotted JSON path and returns string values.
func ExtractClaimValues(claims map[string]any, path string) []string {
	path = strings.TrimSpace(path)
	if path == "" || claims == nil {
		return nil
	}
	var cur any = claims
	for _, p := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[p]
	}
	switch v := cur.(type) {
	case nil:
		return nil
	case string:
		if strings.TrimSpace(v) == "" {
			return nil
		}
		return []string{v}
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, x := range v {
			s := strings.TrimSpace(fmt.Sprint(x))
			if s != "" && s != "<nil>" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func parseVerified(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return strings.EqualFold(t, "true") || t == "1"
	default:
		return false
	}
}

func firstString(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func decodeJWTPayload(raw string) map[string]any {
	parts := strings.Split(raw, ".")
	if len(parts) < 2 {
		return nil
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil
	}
	return m
}

func uniqueStrings(in []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
