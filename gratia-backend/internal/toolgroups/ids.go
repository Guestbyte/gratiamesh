// Package toolgroups holds well-known tool group IDs and GM classification.
package toolgroups

import (
	"strings"

	"github.com/google/uuid"
)

// Stable IDs from migration 00052.
var (
	UngroupedID     = uuid.MustParse("a0000000-0000-4000-8000-000000000001")
	PlatformReadID  = uuid.MustParse("a0000000-0000-4000-8000-000000000002")
	PlatformWriteID = uuid.MustParse("a0000000-0000-4000-8000-000000000003")
)

var writeNames = map[string]struct{}{
	"gm_create_tool": {}, "gm_update_tool": {}, "gm_delete_tool": {},
	"gm_bind_agent_tool": {}, "gm_unbind_agent_tool": {}, "gm_set_agent_tools": {},
	"gm_reindex_knowledge": {}, "gm_retry_job": {}, "gm_cancel_job": {},
}

// PlatformGroupForName returns the system platform group for gm_* tools.
func PlatformGroupForName(name string) (uuid.UUID, bool) {
	if !strings.HasPrefix(name, "gm_") {
		return uuid.Nil, false
	}
	if _, ok := writeNames[name]; ok {
		return PlatformWriteID, true
	}
	return PlatformReadID, true
}
