package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"gratia/internal/agentversions"
	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/httpx"
	"gratia/internal/sandbox/workspace"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Agent versioning endpoints (docs/PLAN_AGENT_VERSIONING.md §3):
// list/get versions, publish draft, restore version, save/discard draft.

// agentVersionJSON is the API shape for a version row (snapshot excluded in
// list; included in detail).
type agentVersionJSON struct {
	ID            uuid.UUID `json:"id"`
	VersionNumber int32     `json:"versionNumber"`
	Source        string    `json:"source"`
	Notes         string    `json:"notes,omitempty"`
	CreatedBy     string    `json:"createdBy,omitempty"`
	CreatedAt     string    `json:"createdAt"`
	// Present only on GET detail.
	ConfigSnapshot *map[string]any `json:"configSnapshot,omitempty"`
	// Eval aggregates (F3): runs targeting this version.
	EvalRuns    int64    `json:"evalRuns"`
	AvgPassRate *float64 `json:"avgPassRate,omitempty"`
}

type agentVersionListResponse struct {
	AgentID            uuid.UUID          `json:"agentId"`
	LiveVersionNumber  int32              `json:"liveVersionNumber"`
	HasPendingDraft    bool               `json:"hasPendingDraft"`
	DraftSavedAt       string             `json:"draftSavedAt,omitempty"`
	CurrentLiveVersion agentVersionJSON   `json:"currentLiveVersion"`
	Versions           []agentVersionJSON `json:"versions"`
}

// agentVersionJSON is the API shape for a version row (snapshot excluded in
// list; included in detail).

func agentVersionToJSON(v db.GratiaAgentVersion, includeSnapshot bool) agentVersionJSON {
	out := agentVersionJSON{
		ID:            v.ID,
		VersionNumber: v.VersionNumber,
		Source:        v.Source,
		CreatedAt:     v.CreatedAt.Time.UTC().Format("2006-01-02T15:04:05Z"),
	}
	if v.Notes.Valid {
		out.Notes = v.Notes.String
	}
	if v.CreatedBy.Valid {
		out.CreatedBy = v.CreatedBy.UUID.String()
	}
	if includeSnapshot {
		var snap map[string]any
		_ = json.Unmarshal(v.ConfigSnapshot, &snap)
		out.ConfigSnapshot = &snap
	}
	return out
}

// agentIDFromURL parses {id} and {versionNumber} path params.
func agentVersionParams(w http.ResponseWriter, r *http.Request) (uuid.UUID, int32, bool) {
	agentID, ok := parseAgentID(w, r)
	if !ok {
		return uuid.Nil, 0, false
	}
	raw := chi.URLParam(r, "versionNumber")
	vn, err := parseInt32Param(raw)
	if err != nil || vn < 1 {
		httpx.WriteError(w, http.StatusBadRequest, "invalid version number")
		return uuid.Nil, 0, false
	}
	return agentID, vn, true
}

func ListAgentVersions(w http.ResponseWriter, r *http.Request) {
	agentID, ok := parseAgentID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)

	agent, err := queries.GetAgentByID(ctx, agentID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	versions, err := agentversions.ListVersions(ctx, queries, agentID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agent_versions", err)
		return
	}
	// Eval aggregates keyed by version number (missing → 0 runs).
	evalAgg := map[int32]db.ListAgentVersionEvalsRow{}
	if rows, aerr := queries.ListAgentVersionEvals(ctx, uuid.NullUUID{UUID: agentID, Valid: true}); aerr == nil {
		for _, row := range rows {
			evalAgg[row.VersionNumber] = row
		}
	}

	out := agentVersionListFromRows(agent, versions, evalAgg)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func GetAgentVersion(w http.ResponseWriter, r *http.Request) {
	agentID, vn, ok := agentVersionParams(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)

	if _, err := queries.GetAgentByID(ctx, agentID); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	version, err := agentversions.GetVersion(ctx, queries, agentID, vn)
	if err != nil {
		if errors.Is(err, agentversions.ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "version not found")
			return
		}
		httpx.WriteInternalError(w, "handlers/agent_versions", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, agentVersionToJSON(version, true))
}

type publishAgentRequest struct {
	Notes string `json:"notes,omitempty"`
	Force bool   `json:"force,omitempty"`
}

// PublishAgent POST /api/v1/agents/{id}/publish
func PublishAgent(w http.ResponseWriter, r *http.Request) {
	agentID, ok := parseAgentID(w, r)
	if !ok {
		return
	}
	var req publishAgentRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	createdBy := currentUserUUIDNull(ctx)

	agent, err := queries.GetAgentByID(ctx, agentID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if warn, herr := eval.HardGateWarning(ctx, queries, agent); herr != nil {
		httpx.WriteInternalError(w, "handlers/agent_versions", herr)
		return
	} else if warn != nil && !req.Force {
		httpx.WriteJSON(w, http.StatusConflict, map[string]any{
			"error":        eval.FormatHardGateError(warn),
			"code":         "eval_hard_gate",
			"eval_warning": warn,
		})
		return
	}

	if err := checkSandboxContextLeak(ctx, queries, agent, agent.DraftConfig); err != nil {
		audit.Record(ctx, queries, audit.Event{Action: "agent_sandbox.private_sources_denied", ResourceType: "agent", ResourceID: agentID.String(), Summary: "Rejected publish/restore: internet combined with private sources", Detail: map[string]any{"reason": "internet_private_sources_exclusion"}})
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	res, err := agentversions.Publish(ctx, db.Pool, agentID, agentversions.PublishOpts{
		Notes:     req.Notes,
		CreatedBy: createdBy,
	})
	if err != nil {
		writeAgentVersionError(w, err)
		return
	}
	if workspace.ParseConfig(agent.SandboxConfig).Network.Mode != workspace.ParseConfig(res.Agent.SandboxConfig).Network.Mode {
		_, _ = workspace.DefaultManager(queries).InvalidateSnapshotsForAgent(ctx, agentID, "network_mode_changed_on_publish")
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "publish", ResourceType: "agent",
		ResourceID: agentID.String(), ResourceName: agent.Indicator,
		Summary: "published agent draft as v" + itoaInt32(res.Version.VersionNumber) + " via API",
	})
	httpx.WriteJSON(w, http.StatusOK, publishRestoreResponse(res, "publish"))
}

// RestoreAgent POST /api/v1/agents/{id}/versions/{versionNumber}/restore
func RestoreAgentVersion(w http.ResponseWriter, r *http.Request) {
	agentID, vn, ok := agentVersionParams(w, r)
	if !ok {
		return
	}
	var req publishAgentRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	createdBy := currentUserUUIDNull(ctx)

	agent, err := queries.GetAgentByID(ctx, agentID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if warn, herr := eval.HardGateWarning(ctx, queries, agent); herr != nil {
		httpx.WriteInternalError(w, "handlers/agent_versions", herr)
		return
	} else if warn != nil && !req.Force {
		httpx.WriteJSON(w, http.StatusConflict, map[string]any{
			"error":        eval.FormatHardGateError(warn),
			"code":         "eval_hard_gate",
			"eval_warning": warn,
		})
		return
	}

	if v, verr := agentversions.GetVersion(ctx, queries, agentID, vn); verr == nil {
		if err := checkSandboxContextLeak(ctx, queries, agent, v.ConfigSnapshot); err != nil {
			audit.Record(ctx, queries, audit.Event{Action: "agent_sandbox.private_sources_denied", ResourceType: "agent", ResourceID: agentID.String(), Summary: "Rejected publish/restore: internet combined with private sources", Detail: map[string]any{"reason": "internet_private_sources_exclusion"}})
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	res, err := agentversions.Restore(ctx, db.Pool, agentID, vn, agentversions.PublishOpts{
		Notes:     req.Notes,
		CreatedBy: createdBy,
	})
	if err != nil {
		writeAgentVersionError(w, err)
		return
	}
	if workspace.ParseConfig(agent.SandboxConfig).Network.Mode != workspace.ParseConfig(res.Agent.SandboxConfig).Network.Mode {
		_, _ = workspace.DefaultManager(queries).InvalidateSnapshotsForAgent(ctx, agentID, "network_mode_changed_on_restore")
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "restore", ResourceType: "agent",
		ResourceID: agentID.String(), ResourceName: agent.Indicator,
		Summary: "restored agent version " + itoaInt32(vn) + " as v" + itoaInt32(res.Version.VersionNumber) + " via API",
	})
	httpx.WriteJSON(w, http.StatusOK, publishRestoreResponse(res, "restore"))
}

// SaveAgentDraft PATCH /api/v1/agents/{id}/draft
func SaveAgentDraft(w http.ResponseWriter, r *http.Request) {
	agentID, ok := parseAgentID(w, r)
	if !ok {
		return
	}
	var req agentversions.Snapshot
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)

	if len(req.SandboxConfig) > 0 && string(req.SandboxConfig) != "null" {
		existing, gerr := queries.GetAgentByID(ctx, agentID)
		if gerr == nil {
			prevCfg := workspace.ParseConfig(existing.SandboxConfig)
			nextCfg := workspace.ParseConfig(req.SandboxConfig)
			gs := workspace.DefaultManager(queries).LoadSettings(ctx)
			if verr := workspace.ValidateConfig(&nextCfg, gs); verr != nil {
				httpx.WriteError(w, http.StatusBadRequest, verr.Error())
				return
			}
			draftBindings := workspace.BindingsFromAgent(existing, nextCfg)
			if req.KnowledgeIDs != nil {
				draftBindings.KnowledgeIDs = req.KnowledgeIDs
			}
			if len(req.ContextPolicy) > 0 {
				draftBindings.ContextPolicy = req.ContextPolicy
			}
			if len(req.OrchestrationConfig) > 0 {
				draftBindings.OrchestrationConfig = req.OrchestrationConfig
			}
			if verr := workspace.ValidateNoContextLeak(ctx, queries, draftBindings); verr != nil {
				audit.Record(r.Context(), queries, audit.Event{Action: "agent_sandbox.private_sources_denied", ResourceType: "agent", ResourceID: agentID.String(), Summary: "Rejected sandbox config: internet combined with private sources", Detail: map[string]any{"reason": "internet_private_sources_exclusion"}})
				httpx.WriteError(w, http.StatusBadRequest, verr.Error())
				return
			}
			if workspace.ExpandsPermissions(prevCfg, nextCfg) && !hasAgentSandboxEnablePerm(r, queries) {
				httpx.WriteError(w, http.StatusForbidden, "permission sandboxes.agent_enable required to enable or expand agent sandbox")
				return
			}
			if b, merr := json.Marshal(nextCfg); merr == nil {
				req.SandboxConfig = b
			}
		}
	}
	agent, err := agentversions.SaveDraft(ctx, queries, agentID, req, currentUserUUIDNull(ctx))
	if err != nil {
		writeAgentVersionError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"agentId":         agent.ID,
		"liveVersion":     agent.LiveVersionNumber,
		"hasPendingDraft": true,
	})
}

// DiscardAgentDraft DELETE /api/v1/agents/{id}/draft
func DiscardAgentDraft(w http.ResponseWriter, r *http.Request) {
	agentID, ok := parseAgentID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	agent, err := agentversions.DiscardDraft(ctx, db.New(db.Pool), agentID)
	if err != nil {
		writeAgentVersionError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"agentId":         agent.ID,
		"liveVersion":     agent.LiveVersionNumber,
		"hasPendingDraft": false,
	})
}

// writeAgentVersionError maps domain sentinels to HTTP statuses.
func writeAgentVersionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, agentversions.ErrAgentNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not found")
	case errors.Is(err, agentversions.ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "version not found")
	case errors.Is(err, agentversions.ErrNoPending):
		httpx.WriteJSON(w, http.StatusConflict, map[string]any{"error": "no pending draft", "code": "no_pending_draft"})
	case errors.Is(err, agentversions.ErrAlreadyLive):
		httpx.WriteJSON(w, http.StatusConflict, map[string]any{"error": "version already live", "code": "already_live"})
	default:
		httpx.WriteInternalError(w, "handlers/agent_versions", err)
	}
}

func publishRestoreResponse(res agentversions.Result, action string) map[string]any {
	return map[string]any{
		"agentId":         res.Agent.ID,
		"liveVersion":     res.Version.VersionNumber,
		"previousVersion": res.Version.VersionNumber - 1,
		"source":          res.Version.Source,
		"action":          action,
	}
}

// checkSandboxContextLeak rejects publishing/restoring a snapshot whose sandbox has internet plus private data paths.
func checkSandboxContextLeak(ctx context.Context, queries *db.Queries, agent db.GratiaAgent, snapshot []byte) error {
	snap, ok := agentversions.SnapshotFromDraft(snapshot)
	if !ok {
		return nil
	}
	b := workspace.BindingsFromAgent(agent, workspace.ParseConfig(snap.SandboxConfig))
	b.KnowledgeIDs = snap.KnowledgeIDs
	if len(snap.ContextPolicy) > 0 {
		b.ContextPolicy = snap.ContextPolicy
	}
	if len(snap.OrchestrationConfig) > 0 {
		b.OrchestrationConfig = snap.OrchestrationConfig
	}
	return workspace.ValidateNoContextLeak(ctx, queries, b)
}
