package webhooks

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// MatchSubscriptionFilters returns true when event data satisfies optional
// subscription filters (agent_id, knowledge_id). Empty filters match all.
func MatchSubscriptionFilters(filtersJSON []byte, data map[string]any) bool {
	if len(filtersJSON) == 0 || string(filtersJSON) == "{}" || string(filtersJSON) == "null" {
		return true
	}
	var filters map[string]string
	if err := json.Unmarshal(filtersJSON, &filters); err != nil {
		return false
	}
	if len(filters) == 0 {
		return true
	}
	for key, want := range filters {
		want = strings.TrimSpace(want)
		if want == "" {
			continue
		}
		got := strings.TrimSpace(stringValue(data[key]))
		if got == "" {
			return false
		}
		if !strings.EqualFold(got, want) {
			return false
		}
	}
	return true
}

func stringValue(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case uuid.UUID:
		return t.String()
	default:
		return fmt.Sprint(t)
	}
}
