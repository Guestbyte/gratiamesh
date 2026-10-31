package handlers

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// Well-known system tool group IDs (migration 00052) — set in tool_group_policy init.
var (
	ToolGroupUngroupedID     uuid.UUID
	ToolGroupPlatformReadID  uuid.UUID
	ToolGroupPlatformWriteID uuid.UUID
)

var slugRE = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type toolGroupRequest struct {
	Name        string `json:"name"`
	Slug        string `json:"slug,omitempty"`
	Description string `json:"description,omitempty"`
}

type toolGroupResponse struct {
	ID          uuid.UUID          `json:"id"`
	Name        string             `json:"name"`
	Slug        string             `json:"slug"`
	Description pgtype.Text        `json:"description"`
	IsSystem    bool               `json:"isSystem"`
	ToolCount   int64              `json:"toolCount"`
	CreatedAt   pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt   pgtype.Timestamptz `json:"updatedAt"`
}

func newToolGroupResponse(g db.GratiaToolGroup, count int64) toolGroupResponse {
	return toolGroupResponse{
		ID: g.ID, Name: g.Name, Slug: g.Slug, Description: g.Description,
		IsSystem: g.IsSystem, ToolCount: count,
		CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt,
	}
}

func isLockedSystemGroup(g db.GratiaToolGroup) bool {
	return g.IsSystem && g.Slug != "ungrouped"
}

func ListToolGroups(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	rows, err := q.ListToolGroups(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tool_groups", err)
		return
	}
	out := make([]toolGroupResponse, 0, len(rows))
	for _, g := range rows {
		c, _ := q.CountToolsInGroup(ctx, g.ID)
		out = append(out, newToolGroupResponse(g, c))
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func CreateToolGroup(w http.ResponseWriter, r *http.Request) {
	var req toolGroupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name required")
		return
	}
	slug := strings.TrimSpace(req.Slug)
	if slug == "" {
		slug = toolGroupSlugify(req.Name)
	}
	if !slugRE.MatchString(slug) {
		httpx.WriteError(w, http.StatusBadRequest, "invalid slug (use lowercase kebab-case)")
		return
	}
	g, err := db.New(db.Pool).CreateToolGroup(r.Context(), db.CreateToolGroupParams{
		Name:        req.Name,
		Slug:        slug,
		Description: pgtype.Text{String: strings.TrimSpace(req.Description), Valid: strings.TrimSpace(req.Description) != ""},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tool_groups", err)
		return
	}
	audit.Record(r.Context(), db.New(db.Pool), audit.Event{
		Action: "create", ResourceType: "tool_group",
		ResourceID: g.ID.String(), ResourceName: g.Slug,
		Summary: "created tool group via API",
	})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(newToolGroupResponse(g, 0))
}

func GetToolGroup(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	g, err := q.GetToolGroupByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	c, _ := q.CountToolsInGroup(ctx, g.ID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(newToolGroupResponse(g, c))
}

func UpdateToolGroup(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	existing, err := q.GetToolGroupByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if existing.IsSystem {
		httpx.WriteError(w, http.StatusForbidden, "system tool groups cannot be renamed")
		return
	}
	var req toolGroupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name required")
		return
	}
	g, err := q.UpdateToolGroup(ctx, db.UpdateToolGroupParams{
		ID:          id,
		Name:        req.Name,
		Description: pgtype.Text{String: strings.TrimSpace(req.Description), Valid: strings.TrimSpace(req.Description) != ""},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tool_groups", err)
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action: "update", ResourceType: "tool_group",
		ResourceID: g.ID.String(), ResourceName: g.Slug,
		Summary: "updated tool group via API",
	})
	InvalidateAllAgentToolSnaps()
	c, _ := q.CountToolsInGroup(ctx, g.ID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(newToolGroupResponse(g, c))
}

func DeleteToolGroup(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	existing, err := q.GetToolGroupByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if existing.IsSystem {
		httpx.WriteError(w, http.StatusForbidden, "system tool groups cannot be deleted")
		return
	}
	// Move members to ungrouped before delete.
	tools, _ := q.ListToolsByGroup(ctx, id)
	for _, t := range tools {
		_, _ = q.UpdateTool(ctx, db.UpdateToolParams{
			ID: t.ID, Name: t.Name, ToolType: t.ToolType, Description: t.Description,
			Config: t.Config, Enabled: t.Enabled, GroupID: ToolGroupUngroupedID, Tags: t.Tags,
		})
	}
	n, err := q.DeleteToolGroup(ctx, id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tool_groups", err)
		return
	}
	if n == 0 {
		httpx.WriteError(w, http.StatusForbidden, "system tool groups cannot be deleted")
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action: "delete", ResourceType: "tool_group",
		ResourceID: id.String(), ResourceName: existing.Slug,
		Summary: "deleted tool group via API",
	})
	InvalidateAllAgentToolSnaps()
	w.WriteHeader(http.StatusNoContent)
}

func toolGroupSlugify(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.ReplaceAll(s, " ", "-")
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
	}
	out := b.String()
	for strings.Contains(out, "--") {
		out = strings.ReplaceAll(out, "--", "-")
	}
	return strings.Trim(out, "-")
}
