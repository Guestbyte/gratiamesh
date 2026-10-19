package oidc

import (
	"net"
	"strings"
	"unicode"
)

// NormalizeEmail trims and lowercases; rejects values without exactly one '@'.
func NormalizeEmail(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", ErrEmailMissing
	}
	at := strings.Count(s, "@")
	if at != 1 {
		return "", ErrEmailMissing
	}
	local, host, ok := strings.Cut(s, "@")
	if !ok || local == "" || host == "" {
		return "", ErrEmailMissing
	}
	return s, nil
}

// EmailDomain returns the host part of an already-normalized email.
func EmailDomain(email string) string {
	_, host, ok := strings.Cut(email, "@")
	if !ok {
		return ""
	}
	return host
}

// DomainAllowed is an exact host match (no suffix / wildcard).
func DomainAllowed(host string, list []string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	for _, d := range list {
		if host == strings.ToLower(strings.TrimSpace(d)) {
			return true
		}
	}
	return false
}

// NormalizeDomains lowercases, strips @ and spaces, and validates each entry.
func NormalizeDomains(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	seen := map[string]struct{}{}
	for _, r := range raw {
		d := strings.ToLower(strings.TrimSpace(r))
		d = strings.TrimPrefix(d, "@")
		d = strings.Trim(d, ".")
		if d == "" {
			continue
		}
		if err := validateDomain(d); err != nil {
			return nil, err
		}
		if _, ok := seen[d]; ok {
			continue
		}
		seen[d] = struct{}{}
		out = append(out, d)
	}
	return out, nil
}

func validateDomain(d string) error {
	if strings.ContainsAny(d, " *@/") || strings.Contains(d, "..") {
		return ErrInvalidDomain
	}
	if strings.HasPrefix(d, "*.") || strings.HasPrefix(d, ".") {
		return ErrInvalidDomain
	}
	if net.ParseIP(d) != nil {
		return ErrInvalidDomain
	}
	if strings.Contains(d, ":") {
		return ErrInvalidDomain
	}
	if !strings.Contains(d, ".") {
		return ErrInvalidDomain
	}
	for _, r := range d {
		if unicode.Is(unicode.Mn, r) {
			return ErrInvalidDomain
		}
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '.' && r != '-' {
			return ErrInvalidDomain
		}
	}
	labels := strings.Split(d, ".")
	for _, lab := range labels {
		if lab == "" || lab[0] == '-' || lab[len(lab)-1] == '-' {
			return ErrInvalidDomain
		}
	}
	return nil
}

// OverlappingDomains returns the first domain present in both slices (normalized).
func OverlappingDomains(a, b []string) string {
	seen := map[string]struct{}{}
	for _, d := range a {
		seen[strings.ToLower(strings.TrimSpace(d))] = struct{}{}
	}
	for _, d := range b {
		d = strings.ToLower(strings.TrimSpace(d))
		if d == "" {
			continue
		}
		if _, ok := seen[d]; ok {
			return d
		}
	}
	return ""
}
