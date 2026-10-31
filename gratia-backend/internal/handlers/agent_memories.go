package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"gratia/internal/agentmemory"
	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/jobs"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

var memorySlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)

type agentMemoryRequest struct {
	Slug              string `json:"slug"`
	Name              string `json:"name"`
	Description       string `json:"description"`
	WriteBudgetPerRun *int32 `json:"write_budget_per_run"`
}

type agentMemoryMemberReq struct {
	AgentID  string `json:"agent_id"`
	MemoryID string `json:"memory_id"`
	Access   string `json:"access"`
}

func ListAgentMemories(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	items, err := q.ListAgentMemories(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agent_memories", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]interface{}{"items": items})
}

func CreateAgentMemory(w http.ResponseWriter, r *http.Request) {
	var req agentMemoryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	if !memorySlugRe.MatchString(slug) {
		httpx.WriteError(w, http.StatusBadRequest, "invalid slug")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name required")
		return
	}
	budget := int32(5)
	if req.WriteBudgetPerRun != nil {
		budget = *req.WriteBudgetPerRun
	}
	q := db.New(db.Pool)
	mem, err := q.CreateAgentMemory(r.Context(), db.CreateAgentMemoryParams{
		Slug:              slug,
		Name:              name,
		Description:       strings.TrimSpace(req.Description),
		WriteBudgetPerRun: budget,
		BackendProject:    pgtype.Text{String: "memory-" + slug, Valid: true},
	})
	if err != nil {
		httpx.WriteError(w, http.StatusConflict, err.Error())
		return
	}
	_ = jobs.Enqueue(r.Context(), q, jobs.KindAgentMemorySync, jobs.AgentMemorySyncJobArgs{MemoryID: mem.ID.String()}, 3)
	audit.Record(r.Context(), q, audit.Event{
		Action: "create", ResourceType: "agent_memory",
		ResourceID: mem.ID.String(), ResourceName: mem.Slug,
		Summary: "created shared agent memory",
	})
	httpx.WriteJSON(w, http.StatusCreated, mem)
}

func GetAgentMemory(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	q := db.New(db.Pool)
	mem, err := q.GetAgentMemoryByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	members, _ := q.ListAgentMemoryMembers(r.Context(), id)
	httpx.WriteJSON(w, http.StatusOK, map[string]interface{}{"memory": mem, "members": members})
}

func UpdateAgentMemory(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req agentMemoryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	q := db.New(db.Pool)
	budget := int32(5)
	if req.WriteBudgetPerRun != nil {
		budget = *req.WriteBudgetPerRun
	}
	mem, err := q.UpdateAgentMemory(r.Context(), db.UpdateAgentMemoryParams{
		ID:                id,
		Name:              strings.TrimSpace(req.Name),
		Description:       strings.TrimSpace(req.Description),
		WriteBudgetPerRun: budget,
	})
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, err.Error())
		return
	}
	audit.Record(r.Context(), q, audit.Event{
		Action: "update", ResourceType: "agent_memory",
		ResourceID: mem.ID.String(), ResourceName: mem.Slug,
		Summary: "updated shared agent memory",
	})
	httpx.WriteJSON(w, http.StatusOK, mem)
}

func DeleteAgentMemory(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	q := db.New(db.Pool)
	mem, memErr := q.GetAgentMemoryByID(r.Context(), id)
	if err := q.DeleteAgentMemory(r.Context(), id); err != nil {
		httpx.WriteInternalError(w, "handlers/agent_memories", err)
		return
	}
	name := id.String()
	if memErr == nil {
		name = mem.Slug
	}
	audit.Record(r.Context(), q, audit.Event{
		Action: "delete", ResourceType: "agent_memory",
		ResourceID: id.String(), ResourceName: name,
		Summary: "deleted shared agent memory",
	})
	w.WriteHeader(http.StatusNoContent)
}

func PutAgentMemoryMembers(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var body struct {
		Members []agentMemoryMemberReq `json:"members"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	q := db.New(db.Pool)
	if _, err := q.GetAgentMemoryByID(r.Context(), id); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if err := q.DeleteAgentMemoryMembers(r.Context(), id); err != nil {
		httpx.WriteInternalError(w, "handlers/agent_memories", err)
		return
	}
	for _, m := range body.Members {
		aid, err := uuid.Parse(strings.TrimSpace(m.AgentID))
		if err != nil {
			continue
		}
		access := strings.ToLower(strings.TrimSpace(m.Access))
		if access != "write" {
			access = "read"
		}
		_ = q.UpsertAgentMemoryMember(r.Context(), db.UpsertAgentMemoryMemberParams{
			MemoryID: id,
			AgentID:  aid,
			Access:   access,
		})
	}
	_ = jobs.Enqueue(r.Context(), q, jobs.KindAgentMemorySync, jobs.AgentMemorySyncJobArgs{MemoryID: id.String()}, 3)
	members, _ := q.ListAgentMemoryMembers(r.Context(), id)
	audit.Record(r.Context(), q, audit.Event{
		Action: "update", ResourceType: "agent_memory",
		ResourceID: id.String(), ResourceName: id.String(),
		Summary: "updated shared memory members",
	})
	httpx.WriteJSON(w, http.StatusOK, map[string]interface{}{"members": members})
}

func ListAgentMemoryBindings(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	q := db.New(db.Pool)
	items, err := q.ListAgentMemoryMembershipsForAgent(r.Context(), id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agent_memories", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]interface{}{"items": items})
}

func PutAgentMemoryBindings(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var body struct {
		Bindings []agentMemoryMemberReq `json:"bindings"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	q := db.New(db.Pool)
	if _, err := q.GetAgentByID(r.Context(), id); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "agent not found")
		return
	}
	if err := q.DeleteAgentMemoryMembersForAgent(r.Context(), id); err != nil {
		httpx.WriteInternalError(w, "handlers/agent_memories", err)
		return
	}
	seenMem := map[uuid.UUID]struct{}{}
	for _, b := range body.Bindings {
		mid, err := uuid.Parse(strings.TrimSpace(b.MemoryID))
		if err != nil {
			continue
		}
		if _, ok := seenMem[mid]; ok {
			continue
		}
		seenMem[mid] = struct{}{}
		access := strings.ToLower(strings.TrimSpace(b.Access))
		if access != "write" {
			access = "read"
		}
		if err := q.UpsertAgentMemoryMember(r.Context(), db.UpsertAgentMemoryMemberParams{
			MemoryID: mid,
			AgentID:  id,
			Access:   access,
		}); err != nil {
			httpx.WriteInternalError(w, "handlers/agent_memories", err)
			return
		}
		_ = jobs.Enqueue(r.Context(), q, jobs.KindAgentMemorySync, jobs.AgentMemorySyncJobArgs{MemoryID: mid.String()}, 3)
	}
	items, _ := q.ListAgentMemoryMembershipsForAgent(r.Context(), id)
	audit.Record(r.Context(), q, audit.Event{
		Action: "update", ResourceType: "agent",
		ResourceID: id.String(), ResourceName: id.String(),
		Summary: "updated agent shared memory bindings",
	})
	httpx.WriteJSON(w, http.StatusOK, map[string]interface{}{"items": items})
}

func ListAgentMemoriesForAgent(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	q := db.New(db.Pool)
	items, err := q.ListMemoriesForAgent(r.Context(), id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agent_memories", err)
		return
	}
	diag, _ := agentmemory.DiagnosticsForAgent(r.Context(), q, id)
	httpx.WriteJSON(w, http.StatusOK, map[string]interface{}{"items": items, "diagnostics": diag})
}

func GetMemoryHealth(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	raw, err := q.GetMemoryConfig(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agent_memories", err)
		return
	}
	cfg, _ := agentmemory.ParseRuntimeConfig(raw)
	writeMemoryHealth(r.Context(), w, q, cfg, agentmemory.ProbeSidecar(r.Context(), cfg))
}

func writeMemoryHealth(ctx context.Context, w http.ResponseWriter, q *db.Queries, cfg agentmemory.RuntimeConfig, sidecar agentmemory.SidecarHealth) {
	base := strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(cfg.BackendURL), "/"), "/mcp")
	statusCounts := map[string]int64{}
	if rows, err := q.CountAgentMemoriesByStatus(ctx); err == nil {
		for _, row := range rows {
			statusCounts[row.Status] = row.Count
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]interface{}{
		"enabled":                    cfg.Enabled,
		"backend_url":                base,
		"mcp_url":                    agentmemory.MCPURL(cfg.BackendURL),
		"docker_container":           cfg.DockerContainer,
		"provision_mode":             cfg.ProvisionMode,
		"provision_mode_effective":   agentmemory.ResolveProvisionMode(cfg),
		"has_root_token":             cfg.HasRootToken,
		"memory_status":              statusCounts,
		"sidecar_reachable":          sidecar.Reachable,
		"sidecar_admin_ok":           sidecar.AdminOK,
		"sidecar_runtime_state":      sidecar.RuntimeState,
		"sidecar_start_error":        sidecar.StartError,
		"sidecar_probe_error":        sidecar.ProbeError,
	})
}

func PatchMemorySettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled         *bool  `json:"enabled"`
		BackendURL      string `json:"backend_url"`
		DockerContainer string `json:"docker_container"`
		ProvisionMode   string `json:"provision_mode"`
		RootToken       string `json:"root_token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	patch := agentmemory.RuntimeConfig{
		BackendURL:      body.BackendURL,
		DockerContainer: body.DockerContainer,
		ProvisionMode:   body.ProvisionMode,
	}
	if body.Enabled != nil {
		patch.Enabled = *body.Enabled
	}
	q := db.New(db.Pool)
	rawBefore, _ := q.GetMemoryConfig(r.Context())
	wasCfg, _ := agentmemory.ParseRuntimeConfig(rawBefore)
	wasEnabled := wasCfg.Enabled
	if err := agentmemory.PatchMemoryConfig(r.Context(), q, patch, body.RootToken); err != nil {
		httpx.WriteInternalError(w, "handlers/agent_memories", err)
		return
	}
	rawAfter, err := q.GetMemoryConfig(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agent_memories", err)
		return
	}
	cur, _ := agentmemory.ParseRuntimeConfig(rawAfter)
	sidecar := agentmemory.EnsureSidecarAndProbe(r.Context(), cur, wasEnabled)
	audit.Record(r.Context(), q, audit.Event{
		Action: "update", ResourceType: "memory_settings",
		ResourceID: "app_settings", ResourceName: "agent_memory",
		Summary: "updated shared agent memory sidecar settings",
	})
	writeMemoryHealth(r.Context(), w, q, cur, sidecar)
}
