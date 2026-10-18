package handlers

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"gratia/internal/db"
)

var nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)

// slugifyAgentName turns a display name into a stable indicator candidate.
func slugifyAgentName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		return "agent"
	}
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '_' {
			b.WriteByte('-')
		}
	}
	out := nonSlugChars.ReplaceAllString(b.String(), "-")
	out = strings.Trim(out, "-")
	if out == "" {
		return "agent"
	}
	if len(out) > 64 {
		out = strings.Trim(out[:64], "-")
	}
	return out
}

// resolveUniqueIndicator picks a unique indicator, suffixing -2, -3, … on collision.
func resolveUniqueIndicator(ctx context.Context, queries *db.Queries, name, requested string) (string, error) {
	base := strings.TrimSpace(requested)
	if base == "" {
		base = slugifyAgentName(name)
	}
	candidate := base
	for n := 2; ; n++ {
		_, err := queries.GetAgentByIndicator(ctx, candidate)
		if err != nil {
			return candidate, nil
		}
		candidate = fmt.Sprintf("%s-%d", base, n)
	}
}
