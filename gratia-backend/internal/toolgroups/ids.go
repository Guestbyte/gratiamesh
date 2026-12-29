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

// writePrefixes classify gm_* mutators into gratia-platform-write.
// Read tools (list/get/metrics/audit/…) stay in gratia-platform-read.
var writePrefixes = []string{
	"gm_create_", "gm_update_", "gm_delete_",
	"gm_bind_", "gm_unbind_", "gm_set_", "gm_move_",
	"gm_reindex_", "gm_retry_", "gm_cancel_", "gm_sync_",
	"gm_publish_", "gm_deploy_", "gm_stop_", "gm_restart_", "gm_test_", "gm_probe_",
	"gm_rotate_", "gm_emit_",
	"gm_start_", "gm_schedule_", "gm_compare_",
}

// PlatformGroupForName returns the system platform group for gm_* and system catalog tools.
func PlatformGroupForName(name string) (uuid.UUID, bool) {
	switch name {
	case "create_data_product", "extend_data_product", "alter_data_product_column", "delete_data_product_column":
		return PlatformWriteID, true
	}
	if !strings.HasPrefix(name, "gm_") {
		return uuid.Nil, false
	}
	for _, p := range writePrefixes {
		if strings.HasPrefix(name, p) {
			return PlatformWriteID, true
		}
	}
	return PlatformReadID, true
}
