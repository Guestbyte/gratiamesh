// Package slugutil builds stable kebab-case logical IDs for config import/export.
package slugutil

import (
	"strings"
	"unicode"
)

// FromName turns a display name into a kebab-case slug.
// Empty or punctuation-only input returns fallback (default "item").
func FromName(name string, fallback string) string {
	if fallback == "" {
		fallback = "item"
	}
	var b strings.Builder
	prevDash := false
	for _, r := range strings.TrimSpace(name) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(unicode.ToLower(r))
			prevDash = false
		case r == ' ' || r == '-' || r == '_' || r == '.':
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return fallback
	}
	return out
}

// Normalize validates/normalizes an explicit slug from the API.
func Normalize(slug string, fallback string) string {
	s := strings.TrimSpace(strings.ToLower(slug))
	if s == "" {
		return FromName("", fallback)
	}
	return FromName(s, fallback)
}
