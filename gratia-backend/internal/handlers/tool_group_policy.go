package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/toolgroups"

	"github.com/google/uuid"
)

func init() {
	ToolGroupUngroupedID = toolgroups.UngroupedID
	ToolGroupPlatformReadID = toolgroups.PlatformReadID
	ToolGroupPlatformWriteID = toolgroups.PlatformWriteID
}

func platformGroupForToolName(name string) (uuid.UUID, bool) {
	return toolgroups.PlatformGroupForName(name)
}

func resolveCreateGroupID(r *http.Request, toolName, rawGroupID string) (uuid.UUID, error) {
	if gid, ok := platformGroupForToolName(toolName); ok {
		return gid, nil
	}
	return resolveWritableGroupID(r, rawGroupID, true)
}

func resolveWritableGroupID(r *http.Request, raw string, create bool) (uuid.UUID, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		if create {
			return ToolGroupUngroupedID, nil
		}
		return uuid.Nil, fmt.Errorf("group_id required")
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid group_id")
	}
	g, err := db.New(db.Pool).GetToolGroupByID(r.Context(), id)
	if err != nil {
		return uuid.Nil, fmt.Errorf("group not found")
	}
	if isLockedSystemGroup(g) {
		return uuid.Nil, fmt.Errorf("cannot assign tools to system group %s via API (seed-managed)", g.Slug)
	}
	return g.ID, nil
}

func assertGroupMoveAllowed(ctx context.Context, q *db.Queries, tool db.GratiaTool, newGroupID uuid.UUID) error {
	if tool.GroupID == newGroupID {
		return nil
	}
	cur, err := q.GetToolGroupByID(ctx, tool.GroupID)
	if err != nil {
		return fmt.Errorf("current group not found")
	}
	if isLockedSystemGroup(cur) {
		return fmt.Errorf("cannot move tools out of system group %s via API (seed-managed)", cur.Slug)
	}
	dest, err := q.GetToolGroupByID(ctx, newGroupID)
	if err != nil {
		return fmt.Errorf("destination group not found")
	}
	if isLockedSystemGroup(dest) {
		return fmt.Errorf("cannot move tools into system group %s via API (seed-managed)", dest.Slug)
	}
	return nil
}
