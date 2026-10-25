package handlers

import (
	"strings"

	"github.com/google/uuid"
)

// normalizeFavoriteUUIDList accepts JSON string arrays and returns validated UUID strings.
func normalizeFavoriteUUIDList(v any, max int) []string {
	if max <= 0 {
		max = 20
	}
	var raw []string
	switch x := v.(type) {
	case []interface{}:
		for _, item := range x {
			if s, ok := item.(string); ok {
				raw = append(raw, s)
			}
		}
	case []string:
		raw = append(raw, x...)
	}
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, s := range raw {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		id, err := uuid.Parse(s)
		if err != nil {
			continue
		}
		key := id.String()
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
		if len(out) >= max {
			break
		}
	}
	return out
}
