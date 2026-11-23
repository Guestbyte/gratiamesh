package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/jobqueue"
	"gratia/internal/jobs"
	"gratia/internal/metrics"
	sandboxruntime "gratia/internal/sandbox/runtime"
	"gratia/internal/sandbox/sbconfig"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const (
	sandboxRuntimeMaxDepth     = sbconfig.DefaultMaxDepth
	sandboxRuntimeSyncTimeout  = 110 * time.Second
	sandboxHelperJobMaxAttempt = int32(3)
)

// SandboxRuntimeKeyMiddleware authenticates Bearer sb_* for sandbox-runtime routes.
func SandboxRuntimeKeyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" || !strings.HasPrefix(token, auth.SandboxKeyPrefix) {
			httpx.WriteError(w, http.StatusUnauthorized, "sandbox runtime key required")
			return
		}
		q := db.New(db.Pool)
		sandbox, err := auth.ResolveSandboxKey(r.Context(), q, token)
		if err != nil {
			httpx.WriteError(w, http.StatusUnauthorized, "invalid sandbox key")
			return
		}
		ctx := auth.WithSandboxID(r.Context(), sandbox.ID)
		if tb := strings.TrimSpace(r.Header.Get("X-Gratia-Triggered-By")); tb != "" {
			ctx = auth.WithSandboxTriggeredBy(ctx, tb)
		}
		if d := strings.TrimSpace(r.Header.Get("X-Gratia-Sandbox-Depth")); d != "" {
			if n, err := strconv.Atoi(d); err == nil {
				ctx = auth.WithSandboxDepth(ctx, n)
			}
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func bearerToken(r *http.Request) string {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(h) < 8 || !strings.EqualFold(h[:7], "bearer ") {
		return ""
	}
	return strings.TrimSpace(h[7:])
}

// SandboxRuntimeInvoke handles POST /api/v1/sandbox-runtime/invoke.
func SandboxRuntimeInvoke(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sandboxID, ok := auth.SandboxIDFromContext(ctx)
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "sandbox identity required")
		return
	}
	q := db.New(db.Pool)
	sandbox, err := q.GetSandboxByID(ctx, sandboxID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "sandbox not found")
		return
	}
	if isExternallyManagedSandbox(sandbox) {
		httpx.WriteError(w, http.StatusBadRequest, "helpers only available for operated sandboxes")
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	var req sandboxruntime.Request
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid json")
			return
		}
	}
	depth := auth.SandboxDepthFromContext(ctx)
	if req.Depth > depth {
		depth = req.Depth
	}
	if depth > sandboxRuntimeMaxDepth {
		metrics.IncSandboxHelper(req.Kind, "forbidden")
		httpx.WriteError(w, http.StatusForbidden, "sandbox reentry depth exceeded")
		return
	}
	ctx = auth.WithSandboxDepth(ctx, depth)

	if req.Background {
		job, jerr := jobqueue.EnqueueReturning(ctx, q, jobs.KindSandboxHelperInvoke, map[string]any{
			"sandbox_id":   sandbox.ID.String(),
			"kind":         req.Kind,
			"name":         req.Name,
			"input":        req.Input,
			"depth":        depth,
			"triggered_by": auth.SandboxTriggeredByFromContext(ctx),
		}, sandboxHelperJobMaxAttempt)
		if jerr != nil {
			httpx.WriteInternalError(w, "handlers/sandbox_runtime_invoke", jerr)
			return
		}
		audit.Record(ctx, q, audit.Event{
			Action:       "sandbox.runtime.invoke",
			ResourceType: "sandbox",
			ResourceID:   sandbox.ID.String(),
			ResourceName: sandbox.Name,
			Summary:      "sandbox helper enqueued",
			Detail: map[string]any{
				"kind": req.Kind, "name": req.Name, "result": "queued",
				"job_id": job.ID, "triggered_by": auth.SandboxTriggeredByFromContext(ctx),
			},
		})
		httpx.WriteJSON(w, http.StatusAccepted, sandboxruntime.Result{
			OK: true, Kind: req.Kind, Name: req.Name, JobID: job.ID,
		})
		return
	}

	callCtx, cancel := context.WithTimeout(ctx, sandboxRuntimeSyncTimeout)
	defer cancel()
	res, err := sandboxruntime.Invoke(callCtx, q, sandbox, req)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sandbox_runtime_invoke", err)
		return
	}
	resultLabel := "ok"
	if !res.OK {
		resultLabel = "error"
		if strings.Contains(res.Error, "allowlist") || strings.Contains(res.Error, "disabled") {
			resultLabel = "forbidden"
		}
	}
	metrics.IncSandboxHelper(req.Kind, resultLabel)
	audit.Record(ctx, q, audit.Event{
		Action:       "sandbox.runtime.invoke",
		ResourceType: "sandbox",
		ResourceID:   sandbox.ID.String(),
		ResourceName: sandbox.Name,
		Summary:      "sandbox helper invoke",
		Detail: map[string]any{
			"kind": req.Kind, "name": req.Name, "result": resultLabel,
			"triggered_by": auth.SandboxTriggeredByFromContext(ctx),
			"latency_ms":   res.LatencyMS,
			"error":        res.Error,
		},
	})
	status := http.StatusOK
	if !res.OK && resultLabel == "forbidden" {
		status = http.StatusForbidden
	} else if !res.OK {
		status = http.StatusBadGateway
	}
	httpx.WriteJSON(w, status, res)
}

// SandboxRuntimeJobStatus handles GET /api/v1/sandbox-runtime/jobs/{id}.
func SandboxRuntimeJobStatus(w http.ResponseWriter, r *http.Request) {
	sandboxID, ok := auth.SandboxIDFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "sandbox identity required")
		return
	}
	jobID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || jobID <= 0 {
		httpx.WriteError(w, http.StatusBadRequest, "invalid job id")
		return
	}
	q := db.New(db.Pool)
	job, err := q.GetBackgroundJobByID(r.Context(), jobID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "job not found")
		return
	}
	if job.Kind != jobs.KindSandboxHelperInvoke {
		httpx.WriteError(w, http.StatusNotFound, "job not found")
		return
	}
	var args struct {
		SandboxID string `json:"sandbox_id"`
	}
	_ = json.Unmarshal(job.Args, &args)
	if args.SandboxID != sandboxID.String() {
		httpx.WriteError(w, http.StatusForbidden, "job not owned by sandbox")
		return
	}
	lastErr := ""
	if job.LastError.Valid {
		lastErr = job.LastError.String
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"id":           job.ID,
		"kind":         job.Kind,
		"status":       job.Status,
		"attempts":     job.Attempts,
		"last_error":   lastErr,
		"args":         json.RawMessage(job.Args),
		"created_at":   job.CreatedAt.Time,
		"completed_at": job.CompletedAt,
	})
}

// PutSandboxRuntimeAllowlist handles PUT /api/v1/sandboxes/{id}/runtime (admin).
func PutSandboxRuntimeAllowlist(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	sandboxID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	sandbox, err := q.GetSandboxByID(ctx, sandboxID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "sandbox not found")
		return
	}
	if isExternallyManagedSandbox(sandbox) {
		httpx.WriteError(w, http.StatusBadRequest, "runtime helpers not supported for remote sandboxes")
		return
	}
	var body sbconfig.Allowlist
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	cfg, err := sbconfig.MergeIntoConfig(sandbox.Config, body)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid config")
		return
	}
	updated, err := q.UpdateSandbox(ctx, db.UpdateSandboxParams{
		ID: sandbox.ID, Name: sandbox.Name, RuntimeLanguage: sandbox.RuntimeLanguage,
		Status: sandbox.Status, MCPServerID: sandbox.MCPServerID,
		InternalBaseURL: sandbox.InternalBaseURL, Config: cfg,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sandbox_runtime_invoke", err)
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action: "sandbox.runtime.allowlist", ResourceType: "sandbox",
		ResourceID: sandbox.ID.String(), ResourceName: sandbox.Name,
		Summary: "sandbox runtime allowlist updated",
		Detail:  map[string]any{"agents": body.Agents, "tools": body.Tools, "llms": body.LLMs},
	})
	httpx.WriteJSON(w, http.StatusOK, newSandboxResponse(updated))
}

// GetSandboxRuntimeAllowlist handles GET /api/v1/sandboxes/{id}/runtime.
func GetSandboxRuntimeAllowlist(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	sandboxID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	sandbox, err := q.GetSandboxByID(ctx, sandboxID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "sandbox not found")
		return
	}
	allow := sbconfig.ParseAllowlist(sandbox.Config)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"sandbox_id":             sandbox.ID,
		"allowlist":              allow,
		"helpers_enabled":        !allow.Empty() && !isExternallyManagedSandbox(sandbox),
		"runtime_key_prefix":     sandbox.RuntimeKeyPrefix.String,
		"has_runtime_key":        sandbox.RuntimeKeyHash.Valid && sandbox.RuntimeKeyHash.String != "",
		"runtime_key_rotated_at": sandbox.RuntimeKeyRotatedAt,
		"max_depth":              sandboxRuntimeMaxDepth,
	})
}

// TestSandboxRuntime handles POST /api/v1/sandboxes/{id}/runtime/test (admin JWT).
func TestSandboxRuntime(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	user, ok := requireAdmin(w, r, q)
	if !ok {
		return
	}
	sandboxID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	sandbox, err := q.GetSandboxByID(ctx, sandboxID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "sandbox not found")
		return
	}
	if isExternallyManagedSandbox(sandbox) {
		httpx.WriteError(w, http.StatusBadRequest, "runtime helpers not supported for remote sandboxes")
		return
	}
	var req sandboxruntime.Request
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
	ctx = auth.WithSandboxID(ctx, sandbox.ID)
	ctx = auth.WithSandboxTriggeredBy(ctx, user.ID.String())
	callCtx, cancel := context.WithTimeout(ctx, sandboxRuntimeSyncTimeout)
	defer cancel()
	res, err := sandboxruntime.Invoke(callCtx, q, sandbox, req)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sandbox_runtime_invoke", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}
