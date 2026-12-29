package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gratia/internal/agentrun"
	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/metrics"
	"gratia/internal/rbac"
	"gratia/internal/sandbox/egressproxy"
	"gratia/internal/sandbox/operator"
	"gratia/internal/sandbox/workspace"
	"gratia/internal/storage"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func hasAgentSandboxEnablePerm(r *http.Request, queries *db.Queries) bool {
	uidStr, err := auth.CurrentUserID(r.Context())
	if err != nil {
		return false
	}
	uid, err := uuid.Parse(uidStr)
	if err != nil {
		return false
	}
	ok, _ := rbac.Shared(queries).HasPermission(r.Context(), uid, rbac.PermSandboxesAgentEnable)
	return ok
}

func isSandboxAdmin(r *http.Request, queries *db.Queries, uid uuid.UUID) bool {
	if uid == uuid.Nil {
		return false
	}
	svc := rbac.Shared(queries)
	if ok, _ := svc.HasPermission(r.Context(), uid, "sandboxes.deploy"); ok {
		return true
	}
	ok, _ := svc.HasPermission(r.Context(), uid, rbac.PermSandboxesAgentEnable)
	return ok
}

// GetChatSessionSandbox handles GET /api/v1/chat/sessions/{id}/sandbox.
func GetChatSessionSandbox(w http.ResponseWriter, r *http.Request) {
	chatID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid chat session id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	sess, ok := requireSessionOwner(w, r, queries, chatID)
	if !ok {
		return
	}

	mgr := workspace.DefaultManager(queries)
	gs := mgr.LoadSettings(ctx)

	var sbRow *db.GratiaAgentSandboxSession
	if active, err := queries.GetActiveAgentSandboxSessionByChat(ctx, chatID); err == nil {
		sbRow = &active
	} else if latest, err := queries.GetLatestAgentSandboxSessionByChat(ctx, chatID); err == nil {
		sbRow = &latest
	}

	arts, _ := queries.ListAgentSandboxArtifactsByChat(ctx, chatID)
	artOut := make([]map[string]any, 0, len(arts))
	for _, a := range arts {
		artOut = append(artOut, map[string]any{
			"id":           a.ID.String(),
			"file_name":    a.FileName,
			"version":      a.Version,
			"content_type": a.ContentType,
			"size_bytes":   a.SizeBytes,
			"sha256":       a.Sha256,
			"download_url": "/api/v1/chat/sandbox/artifacts/" + a.ID.String(),
			"created_at":   a.CreatedAt.Time,
			"expires_at":   a.ExpiresAt.Time,
		})
	}

	resp := map[string]any{
		"chat_session_id": chatID.String(),
		"runtime_enabled": mgr.Runtime.Enabled(),
		"global_enabled":  gs.Enabled && !gs.EmergencyStop,
		"emergency_stop":  gs.EmergencyStop,
		"artifacts":       artOut,
		"session":         nil,
		"commands":        []any{},
		"data_manifest":   []any{},
		"workspace_files":     []any{},
		"data_files":          []any{},
		"persistent_snapshot": nil,
	}
	if sess.AgentID.Valid {
		if snap, serr := mgr.GetSnapshot(ctx, sess.AgentID.UUID, sess.UserID); serr == nil && snap != nil {
			resp["persistent_snapshot"] = snap
		}
	}

	if sbRow != nil {
		var cmds []workspace.CommandRecord
		_ = json.Unmarshal(sbRow.Commands, &cmds)
		var manifest []workspace.ManifestEntry
		_ = json.Unmarshal(sbRow.DataManifest, &manifest)

		resp["session"] = map[string]any{
			"id":               sbRow.ID.String(),
			"status":           sbRow.Status,
			"runtime":          sbRow.Runtime,
			"slot":             sbRow.Slot.Int32,
			"agent_id":         sbRow.AgentID.String(),
			"agent_version":    sbRow.AgentVersion,
			"cancel_requested": sbRow.CancelRequested,
			"created_at":       sbRow.CreatedAt.Time,
			"last_active_at":   sbRow.LastActiveAt.Time,
			"expires_at":       sbRow.ExpiresAt.Time,
			"close_reason":     sbRow.CloseReason.String,
		}
		resp["commands"] = cmds
		resp["data_manifest"] = manifest

		if (sbRow.Status == "ready" || sbRow.Status == "running") && sbRow.RuntimeID.Valid && mgr.Runtime.Enabled() {
			if wf, werr := mgr.Runtime.ListFiles(ctx, sbRow.RuntimeID.String, "workspace", ""); werr == nil {
				resp["workspace_files"] = wf
			}
			if df, derr := mgr.Runtime.ListFiles(ctx, sbRow.RuntimeID.String, "data", ""); derr == nil {
				resp["data_files"] = df
			}
		}
	}

	// Include any pending HITL approval requests for this chat session so the user can approve local actions.
	if pending, perr := queries.ListPendingHITLRequests(ctx, 50); perr == nil {
		var approvals []map[string]any
		for _, p := range pending {
			if !workspace.IsSandboxTool(p.ToolName) {
				continue
			}
			var cp struct {
				SessionID string `json:"session_id"`
			}
			_ = json.Unmarshal(p.Checkpoint, &cp)
			if cp.SessionID == chatID.String() {
				approvals = append(approvals, map[string]any{
					"id":           p.ID.String(),
					"tool_name":    p.ToolName,
					"risk_tier":    p.RiskTier,
					"args_preview": p.ArgsPreview,
					"expires_at":   p.ExpiresAt.Time,
					"created_at":   p.CreatedAt.Time,
					"owner_id":     sess.UserID.String(),
				})
			}
		}
		resp["pending_approvals"] = approvals
	}

	httpx.WriteJSON(w, http.StatusOK, resp)
}

// StopChatSessionSandbox handles POST /api/v1/chat/sessions/{id}/sandbox/stop.
func StopChatSessionSandbox(w http.ResponseWriter, r *http.Request) {
	chatID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid chat session id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	sess, ok := requireSessionOwner(w, r, queries, chatID)
	if !ok {
		return
	}
	mgr := workspace.DefaultManager(queries)
	if err := mgr.StopChatSession(ctx, chatID, sess.UserID, isSandboxAdmin(r, queries, sess.UserID)); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "stopped"})
}

// ResetChatSessionSandbox handles POST /api/v1/chat/sessions/{id}/sandbox/reset.
// Body {"action": "close"} closes the sandbox; default resets it to clean state on next use.
func ResetChatSessionSandbox(w http.ResponseWriter, r *http.Request) {
	chatID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid chat session id")
		return
	}
	var body struct {
		Action string `json:"action"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	reason := "user_reset"
	if strings.EqualFold(strings.TrimSpace(body.Action), "close") {
		reason = "user_closed"
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	sess, ok := requireSessionOwner(w, r, queries, chatID)
	if !ok {
		return
	}
	mgr := workspace.DefaultManager(queries)
	if err := mgr.CloseChatSession(ctx, chatID, sess.UserID, isSandboxAdmin(r, queries, sess.UserID), reason); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": reason})
}

// DownloadSandboxArtifact handles GET /api/v1/chat/sandbox/artifacts/{id}.
func DownloadSandboxArtifact(w http.ResponseWriter, r *http.Request) {
	artID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid artifact id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	uidStr, err := auth.CurrentUserID(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	uid, err := uuid.Parse(uidStr)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid user")
		return
	}

	art, err := queries.GetAgentSandboxArtifactByID(ctx, artID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "artifact not found")
		return
	}
	if art.UserID != uid && !isSandboxAdmin(r, queries, uid) {
		httpx.WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	if art.ExpiresAt.Valid && !art.ExpiresAt.Time.After(time.Now().UTC()) {
		httpx.WriteError(w, http.StatusGone, "artifact expired")
		return
	}

	// Re-verify caller still has access to hydrated knowledge sources.
	var sources []workspace.ManifestEntry
	_ = json.Unmarshal(art.Sources, &sources)
	if err := workspace.VerifyManifestAccess(ctx, queries, sources); err != nil {
		httpx.WriteError(w, http.StatusForbidden, err.Error())
		return
	}

	if !storage.Default().Enabled() {
		httpx.WriteError(w, http.StatusServiceUnavailable, "object storage disabled")
		return
	}
	data, ct, err := storage.Default().Get(ctx, art.StorageKey)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "artifact file missing in storage")
		return
	}
	if ct == "" {
		ct = art.ContentType
	}
	audit.Record(ctx, queries, audit.Event{
		Action:       "agent_sandbox.artifact_downloaded",
		ResourceType: "agent_sandbox_artifact",
		ResourceID:   art.ID.String(),
		ResourceName: art.FileName,
		Summary:      fmt.Sprintf("Downloaded %s v%d", art.FileName, art.Version),
	})
	workspace.WriteSafeArtifactHeaders(w, art.FileName, ct)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// GetSandboxCommandLog handles GET /api/v1/chat/sandbox/sessions/{id}/logs/{cmd}.
func GetSandboxCommandLog(w http.ResponseWriter, r *http.Request) {
	sessID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid sandbox session id")
		return
	}
	cmdID := strings.TrimSpace(chi.URLParam(r, "cmd"))
	ctx := r.Context()
	queries := db.New(db.Pool)
	uidStr, err := auth.CurrentUserID(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	uid, _ := uuid.Parse(uidStr)
	row, err := queries.GetAgentSandboxSessionByID(ctx, sessID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "sandbox session not found")
		return
	}
	if row.UserID != uid && !isSandboxAdmin(r, queries, uid) {
		httpx.WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	var cmds []workspace.CommandRecord
	_ = json.Unmarshal(row.Commands, &cmds)
	for _, c := range cmds {
		if c.ID == cmdID {
			httpx.WriteJSON(w, http.StatusOK, c)
			return
		}
	}
	httpx.WriteError(w, http.StatusNotFound, "command log not found")
}

// DecideChatSandboxApproval handles POST /api/v1/chat/sessions/{id}/sandbox/approvals/{hid}.
// Allows the conversation owner to approve or reject local low-risk sandbox tool calls.
func DecideChatSandboxApproval(w http.ResponseWriter, r *http.Request) {
	chatID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid chat session id")
		return
	}
	hid, err := uuid.Parse(chi.URLParam(r, "hid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid approval id")
		return
	}
	var body struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	status := ""
	switch strings.ToLower(strings.TrimSpace(body.Decision)) {
	case "approve", "approved":
		status = "approved"
	case "reject", "rejected":
		status = "rejected"
	default:
		httpx.WriteError(w, http.StatusBadRequest, "decision must be approve or reject")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	sess, ok := requireSessionOwner(w, r, queries, chatID)
	if !ok {
		return
	}
	row, err := queries.GetHITLRequest(ctx, hid)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "approval request not found")
		return
	}
	if !workspace.IsSandboxTool(row.ToolName) {
		httpx.WriteError(w, http.StatusForbidden, "not a sandbox tool approval")
		return
	}
	var cp struct {
		SessionID string `json:"session_id"`
	}
	_ = json.Unmarshal(row.Checkpoint, &cp)
	if cp.SessionID != chatID.String() {
		httpx.WriteError(w, http.StatusForbidden, "approval does not belong to this chat session")
		return
	}

	updated, err := queries.DecideHITLRequest(ctx, db.DecideHITLRequestParams{
		ID:             hid,
		Status:         status,
		DecidedBy:      uuid.NullUUID{UUID: sess.UserID, Valid: true},
		DecisionReason: strings.TrimSpace(body.Reason),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusConflict, "approval request is no longer pending")
			return
		}
		httpx.WriteInternalError(w, "handlers/agent_sandbox", err)
		return
	}
	metrics.IncHITL(status)
	metrics.IncAgentSandboxApproval("owner", status)
	audit.Record(ctx, queries, audit.Event{
		Action:       "agent_sandbox.approval_" + status,
		ResourceType: "hitl_request",
		ResourceID:   updated.ID.String(),
		ResourceName: updated.ToolName,
		Summary:      "chat owner " + status + " " + updated.ToolName,
	})
	if updated.RunID.Valid {
		_ = agentrun.MaybeEnqueueHITLResume(ctx, queries, updated.RunID.UUID)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": updated.ID.String(), "status": updated.Status})
}

// AdminListAgentSandboxes handles GET /api/v1/admin/agent-sandboxes.
func AdminListAgentSandboxes(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if offset < 0 {
		offset = 0
	}
	mgr := workspace.DefaultManager(queries)
	gs := mgr.LoadSettings(ctx)
	rows, err := queries.ListAgentSandboxSessions(ctx, db.ListAgentSandboxSessionsParams{
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agent_sandbox", err)
		return
	}
	activeCount, _ := queries.CountActiveAgentSandboxSessions(ctx)
	items := make([]map[string]any, 0, len(rows))
	for _, s := range rows {
		cfg := workspace.ParseConfig(s.ConfigSnapshot)
		items = append(items, map[string]any{
			"id":              s.ID.String(),
			"chat_session_id": s.ChatSessionID.String(),
			"user_id":         s.UserID.String(),
			"agent_id":        s.AgentID.String(),
			"agent_version":   s.AgentVersion,
			"template":        cfg.Template,
			"network_mode":    cfg.Network.Mode,
			"approval_mode":   cfg.ApprovalMode,
			"runtime":         s.Runtime,
			"runtime_id":      s.RuntimeID.String,
			"slot":            s.Slot.Int32,
			"status":          s.Status,
			"created_at":      s.CreatedAt.Time,
			"last_active_at":  s.LastActiveAt.Time,
			"expires_at":      s.ExpiresAt.Time,
			"closed_at":       s.ClosedAt.Time,
			"close_reason":    s.CloseReason.String,
		})
	}
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days < 1 || days > 365 {
		days = 30
	}
	snaps, _ := mgr.ListSnapshots(ctx, 100)
	if snaps == nil {
		snaps = []workspace.SnapshotRecord{}
	}
	usageSummary, _ := workspace.QueryUsageSummary(ctx, db.Pool, days, gs)
	var ociRuntime any
	if checker, ok := operator.DefaultWorkspace().(operator.WorkspaceHealthChecker); ok {
		ociRuntime = checker.RuntimeHealth(ctx)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"runtime_enabled": operator.DefaultWorkspace().Enabled(),
		"runtime_name":    operator.DefaultWorkspace().RuntimeName(),
		"oci_runtime":     ociRuntime,
		"templates":       gs.AvailableTemplates(),
		"active_count":    activeCount,
		"settings":        gs,
		"sessions":        items,
		"snapshots":       snaps,
		"usage_summary":   usageSummary,
	})
}

// AdminUpdateAgentSandboxSettings handles PUT /api/v1/admin/agent-sandboxes/settings.
func AdminUpdateAgentSandboxSettings(w http.ResponseWriter, r *http.Request) {
	var in workspace.GlobalSettings
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid settings payload")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	mgr := workspace.DefaultManager(queries)
	prev := mgr.LoadSettings(ctx)

	if verr := workspace.ValidateGlobalSettings(&in); verr != nil {
		httpx.WriteError(w, http.StatusBadRequest, verr.Error())
		return
	}
	if len(in.EgressAllowlist) > 0 {
		normDomains, derr := egressproxy.NormalizeAllowlist(in.EgressAllowlist)
		if derr != nil {
			httpx.WriteError(w, http.StatusBadRequest, derr.Error())
			return
		}
		in.EgressAllowlist = normDomains
	}
	b, err := json.Marshal(in)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid settings")
		return
	}
	norm := workspace.ParseGlobalSettings(b)
	normBytes, _ := json.Marshal(norm)
	if _, err := queries.UpdateAgentSandboxSettings(ctx, normBytes); err != nil {
		httpx.WriteInternalError(w, "handlers/agent_sandbox", err)
		return
	}
	if mgr.EgressClient != nil {
		_ = mgr.EgressClient.SyncAllowlist(ctx, norm.EgressAllowlist)
	}

	closedCount := 0
	if norm.EmergencyStop && !prev.EmergencyStop {
		closedCount, _ = mgr.EmergencyStop(ctx, uuid.Nil)
	} else {
		if prev.InternetEnabled && !norm.InternetEnabled {
			n, _ := mgr.CloseInternetSessions(ctx)
			closedCount += n
		}
		for _, aid := range norm.BlockedAgentIDs {
			if !prev.IsAgentBlocked(aid) {
				if parsed, perr := uuid.Parse(strings.TrimSpace(aid)); perr == nil {
					n, _ := mgr.EmergencyStop(ctx, parsed)
					closedCount += n
				}
			}
		}
	}

	audit.Record(ctx, queries, audit.Event{
		Action:       "agent_sandbox.settings_updated",
		ResourceType: "app_settings",
		ResourceID:   "agent_sandbox_settings",
		Summary:      fmt.Sprintf("enabled=%v internet_enabled=%v emergency_stop=%v max_concurrent=%d closed=%d", norm.Enabled, norm.InternetEnabled, norm.EmergencyStop, norm.MaxConcurrent, closedCount),
		Detail: map[string]any{
			"enabled":               norm.Enabled,
			"internet_enabled":      norm.InternetEnabled,
			"prev_internet_enabled": prev.InternetEnabled,
			"internet_toggled":      prev.InternetEnabled != norm.InternetEnabled,
			"emergency_stop":        norm.EmergencyStop,
			"max_concurrent":        norm.MaxConcurrent,
			"sessions_closed":       closedCount,
		},
	})
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"settings":        norm,
		"sessions_closed": closedCount,
	})
}

// AdminCloseAgentSandbox handles DELETE /api/v1/admin/agent-sandboxes/{id}.
func AdminCloseAgentSandbox(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid sandbox session id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	mgr := workspace.DefaultManager(queries)
	if err := mgr.CloseSessionByID(ctx, id, "admin_closed"); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "session not found")
			return
		}
		httpx.WriteInternalError(w, "handlers/agent_sandbox", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "closed"})
}

// DeleteChatSessionSandboxPersistent handles DELETE /api/v1/chat/sessions/{id}/sandbox/persistent.
func DeleteChatSessionSandboxPersistent(w http.ResponseWriter, r *http.Request) {
	chatID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid chat session id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	sess, ok := requireSessionOwner(w, r, queries, chatID)
	if !ok {
		return
	}
	if !sess.AgentID.Valid {
		httpx.WriteError(w, http.StatusBadRequest, "chat session has no agent")
		return
	}
	mgr := workspace.DefaultManager(queries)
	deleted, err := mgr.DeleteSnapshot(ctx, sess.AgentID.UUID, sess.UserID, "user_cleared")
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agent_sandbox", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"deleted": deleted})
}

// AdminDeleteAgentSandboxSnapshot handles DELETE /api/v1/admin/agent-sandboxes/snapshots/{id}.
func AdminDeleteAgentSandboxSnapshot(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid snapshot id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	mgr := workspace.DefaultManager(queries)
	deleted, err := mgr.DeleteSnapshotByID(ctx, id, "admin_deleted")
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agent_sandbox", err)
		return
	}
	if !deleted {
		httpx.WriteError(w, http.StatusNotFound, "snapshot not found")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}
