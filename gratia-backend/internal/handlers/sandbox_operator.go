package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"gratia/internal/alerts"
	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/sandbox/operator"
	"gratia/internal/sandbox/sbconfig"
	"gratia/internal/tools"
	"gratia/internal/webhooks"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// maxSandboxCommandSourceBytes caps admin-supplied command source (DoS / oversized snapshots).
const maxSandboxCommandSourceBytes = 128 << 10 // 128 KiB

func validateSandboxSourceCode(source, runtimeLanguage string, policy operator.ScriptPolicy) error {
	if len(source) > maxSandboxCommandSourceBytes {
		return errBadRequest("source_code exceeds 128KiB limit")
	}
	src := strings.TrimSpace(source)
	if src == "" {
		return errBadRequest("source_code is required")
	}
	switch operator.NormalizeLanguage(runtimeLanguage) {
	case "nodejs":
		if !(strings.Contains(src, "function execute") ||
			strings.Contains(src, "execute =") ||
			strings.Contains(src, "exports.execute") ||
			strings.Contains(src, "module.exports")) {
			return errBadRequest("source_code must define execute(input) for nodejs")
		}
	case "go":
		if !strings.Contains(src, "func Execute") {
			return errBadRequest("source_code must define func Execute(...) for go")
		}
	default:
		if !strings.Contains(src, "def execute") {
			return errBadRequest("source_code must define execute(input)")
		}
	}
	if err := operator.ValidateScriptPolicy(src, runtimeLanguage, policy); err != nil {
		return errBadRequest(err.Error())
	}
	return nil
}

func sandboxScriptPolicy(sandbox db.GratiaSandbox) operator.ScriptPolicy {
	return operator.ParseDeployConfig(sandbox.Config, sandbox.Name, "", sandbox.RuntimeLanguage).ScriptPolicy
}

type errBadRequest string

func (e errBadRequest) Error() string { return string(e) }

func apiInternalBaseURL() string {
	if v := strings.TrimRight(strings.TrimSpace(os.Getenv("GRATIA_API_INTERNAL_BASE_URL")), "/"); v != "" {
		return v
	}
	return "http://gratiamesh-dev-api.gratiamesh.svc.cluster.local:8080"
}

func mcpPublishKey() (string, error) {
	return resolveMCPPublishKey()
}

func mcpPublishKeySecretName() string {
	return strings.TrimSpace(os.Getenv("GRATIA_MCP_PUBLISH_SECRET_NAME"))
}

func mcpPublishKeySecretKey() string {
	if v := strings.TrimSpace(os.Getenv("GRATIA_MCP_PUBLISH_SECRET_KEY")); v != "" {
		return v
	}
	return "GRATIA_MCP_PUBLISH_KEY"
}

func sandboxSnapshotURL(name string) string {
	return apiInternalBaseURL() + "/api/v1/sandboxes/by-name/" + name + "/published"
}

func deployConfigForSandbox(sandbox db.GratiaSandbox) operator.DeployConfig {
	internalURL := ""
	if sandbox.InternalBaseURL.Valid {
		internalURL = sandbox.InternalBaseURL.String
	}
	return operator.ParseDeployConfig(sandbox.Config, sandbox.Name, internalURL, sandbox.RuntimeLanguage)
}

func updateSandboxStatus(ctx context.Context, q *db.Queries, sandbox db.GratiaSandbox, status string) (db.GratiaSandbox, error) {
	return q.UpdateSandbox(ctx, db.UpdateSandboxParams{
		ID:              sandbox.ID,
		Name:            sandbox.Name,
		RuntimeLanguage: sandbox.RuntimeLanguage,
		Status:          status,
		MCPServerID:     sandbox.MCPServerID,
		InternalBaseURL: sandbox.InternalBaseURL,
		Config:          sandbox.Config,
	})
}

func DeploySandbox(w http.ResponseWriter, r *http.Request) {
	sandboxID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	op := operator.Default()
	if !op.Enabled() {
		httpx.WriteError(w, http.StatusNotImplemented, "sandbox operator disabled (set GRATIA_SANDBOX_OPERATOR=k8s or docker)")
		return
	}

	ctx := r.Context()
	q := db.New(db.Pool)
	sandbox, err := q.GetSandboxByID(ctx, sandboxID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "sandbox not found")
		return
	}
	if isExternallyManagedSandbox(sandbox) {
		httpx.WriteError(w, http.StatusBadRequest, "remote sandbox cannot be deployed by the platform operator")
		return
	}
	mode := sandboxDeploymentMode()
	cfgJSON, vErr := validateSandboxRequestConfig(mode, sandbox.Name, sandbox.RuntimeLanguage, "", sandbox.Config, false)
	if vErr != nil {
		writeConfigValidationError(w, vErr)
		return
	}
	sandbox.Config = cfgJSON

	if len(sandbox.PublishedSnapshot) == 0 {
		snapshot, snapErr := buildSandboxSnapshot(ctx, q, sandbox)
		if snapErr != nil {
			httpx.WriteInternalError(w, "handlers/sandbox_operator", snapErr)
			return
		}
		raw, mErr := json.Marshal(snapshot)
		if mErr != nil {
			httpx.WriteInternalError(w, "handlers/sandbox_operator", mErr)
			return
		}
		sandbox, err = q.PublishSandbox(ctx, db.PublishSandboxParams{ID: sandboxID, PublishedSnapshot: raw})
		if err != nil {
			httpx.WriteInternalError(w, "handlers/sandbox_operator", err)
			return
		}
	}

	cfg := deployConfigForSandbox(sandbox)
	seed := sandbox.PublishedSnapshot
	if len(seed) == 0 {
		seed = []byte(`{"name":"","runtime_language":"python","commands":[]}`)
	}

	if deploying, derr := updateSandboxStatus(ctx, q, sandbox, "deploying"); derr == nil {
		sandbox = deploying
	}

	// One sb_* identity per sandbox (snapshot + MCP + helpers); plain only for host env.
	runtimePlain, sandbox, mintErr := sbconfig.MintKey(ctx, q, sandbox.ID)
	if mintErr != nil {
		httpx.WriteInternalError(w, "handlers/sandbox_operator", mintErr)
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action: "sandbox.runtime.mint", ResourceType: "sandbox",
		ResourceID: sandbox.ID.String(), ResourceName: sandbox.Name,
		Summary: "sandbox runtime key minted on deploy",
		Detail:  map[string]any{"prefix": sandbox.RuntimeKeyPrefix.String},
	})
	apiBase := apiInternalBaseURL()
	result, err := op.Deploy(ctx, operator.DeployInput{
		SandboxName:      sandbox.Name,
		RuntimeLanguage:  sandbox.RuntimeLanguage,
		K8sName:          cfg.K8sName,
		Replicas:         cfg.Replicas,
		Image:            cfg.Image,
		CPURequest:       cfg.CPURequest,
		MemoryRequest:    cfg.MemoryRequest,
		CPULimit:         cfg.CPULimit,
		MemoryLimit:      cfg.MemoryLimit,
		SnapshotURL:      sandboxSnapshotURL(sandbox.Name),
		PublishKey:       runtimePlain, // sb_* — host only; Execute spawn must strip
		SnapshotTTLSec:   cfg.SnapshotTTLSec,
		SeedJSON:         seed,
		NetworkPolicy:    cfg.NetworkPolicy,
		AllowEgressHTTPS: cfg.AllowEgressHTTPS,
		APIBaseURL:       apiBase,
		RuntimePort:      "9414",
	})
	if err != nil {
		if failed, ferr := updateSandboxStatus(ctx, q, sandbox, "failed"); ferr == nil {
			sandbox = failed
		}
		webhooks.EmitSandboxDeployFinished(ctx, sandbox.ID, sandbox.Name, "failed", err.Error())
		alerts.MaybeSandboxDeployFailed(ctx, db.New(db.Pool), sandbox.ID, sandbox.Name, err.Error())
		httpx.WriteInternalError(w, "handlers/sandbox_operator", err)
		return
	}

	internalURL := pgtype.Text{String: result.InternalMCPURL, Valid: true}
	updated, err := q.UpdateSandbox(ctx, db.UpdateSandboxParams{
		ID:              sandbox.ID,
		Name:            sandbox.Name,
		RuntimeLanguage: sandbox.RuntimeLanguage,
		Status:          "running",
		MCPServerID:     sandbox.MCPServerID,
		InternalBaseURL: internalURL,
		Config:          sandbox.Config,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sandbox_operator", err)
		return
	}
	if sandbox.MCPServerID.Valid {
		if mcp, merr := q.GetMCPServerByID(ctx, sandbox.MCPServerID.UUID); merr == nil {
			mcpCfg := mcp.Config
			if mode == operator.ModeDocker {
				mcpCfg = mergeMCPServerGratiaKeyAuth(mcp.Config)
			}
			_, _ = q.UpdateMCPServer(ctx, db.UpdateMCPServerParams{
				ID:      mcp.ID,
				Name:    mcp.Name,
				URL:     result.InternalMCPURL,
				Enabled: mcp.Enabled,
				Config:  mcpCfg,
			})
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"sandbox": newSandboxResponse(updated),
		"deploy":  result,
	})
	webhooks.EmitSandboxDeployFinished(ctx, updated.ID, updated.Name, "running", "")
}

func StopSandbox(w http.ResponseWriter, r *http.Request) {
	sandboxID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	op := operator.Default()
	if !op.Enabled() {
		httpx.WriteError(w, http.StatusNotImplemented, "sandbox operator disabled")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	sandbox, err := q.GetSandboxByID(ctx, sandboxID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "sandbox not found")
		return
	}
	cfg := deployConfigForSandbox(sandbox)
	if err := op.Stop(ctx, cfg.K8sName); err != nil {
		httpx.WriteInternalError(w, "handlers/sandbox_operator", err)
		return
	}
	updated, err := q.UpdateSandbox(ctx, db.UpdateSandboxParams{
		ID:              sandbox.ID,
		Name:            sandbox.Name,
		RuntimeLanguage: sandbox.RuntimeLanguage,
		Status:          "stopped",
		MCPServerID:     sandbox.MCPServerID,
		InternalBaseURL: sandbox.InternalBaseURL,
		Config:          sandbox.Config,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sandbox_operator", err)
		return
	}
	writeSandboxJSON(w, http.StatusOK, updated)
}

func RestartSandbox(w http.ResponseWriter, r *http.Request) {
	sandboxID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	op := operator.Default()
	if !op.Enabled() {
		httpx.WriteError(w, http.StatusNotImplemented, "sandbox operator disabled")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	sandbox, err := q.GetSandboxByID(ctx, sandboxID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "sandbox not found")
		return
	}
	cfg := deployConfigForSandbox(sandbox)
	if err := op.Restart(ctx, cfg.K8sName); err != nil {
		httpx.WriteInternalError(w, "handlers/sandbox_operator", err)
		return
	}
	writeSandboxJSON(w, http.StatusOK, sandbox)
}

func SandboxLogs(w http.ResponseWriter, r *http.Request) {
	sandboxID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	op := operator.Default()
	if !op.Enabled() {
		httpx.WriteError(w, http.StatusNotImplemented, "sandbox operator disabled")
		return
	}
	tail := int64(200)
	if raw := strings.TrimSpace(r.URL.Query().Get("tail")); raw != "" {
		if n, perr := strconv.ParseInt(raw, 10, 64); perr == nil && n > 0 {
			tail = n
		}
	}
	ctx := r.Context()
	sandbox, err := db.New(db.Pool).GetSandboxByID(ctx, sandboxID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "sandbox not found")
		return
	}
	cfg := deployConfigForSandbox(sandbox)
	logs, err := op.Logs(ctx, cfg.K8sName, tail)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sandbox_operator", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"logs": logs})
}

type testCommandRequest struct {
	Arguments json.RawMessage `json:"arguments"`
}

func TestSandboxCommand(w http.ResponseWriter, r *http.Request) {
	sandboxID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid sandbox id")
		return
	}
	commandID, err := uuid.Parse(chi.URLParam(r, "commandId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid command id")
		return
	}
	var req testCommandRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if len(req.Arguments) == 0 {
		req.Arguments = []byte("{}")
	}

	ctx := r.Context()
	q := db.New(db.Pool)
	sandbox, err := q.GetSandboxByID(ctx, sandboxID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "sandbox not found")
		return
	}
	cmd, err := q.GetSandboxCommandByID(ctx, commandID)
	if err != nil || cmd.SandboxID != sandboxID {
		httpx.WriteError(w, http.StatusNotFound, "command not found")
		return
	}
	mcpURL := ""
	if sandbox.InternalBaseURL.Valid && sandbox.InternalBaseURL.String != "" {
		mcpURL = sandbox.InternalBaseURL.String
	} else {
		cfg := deployConfigForSandbox(sandbox)
		ns := strings.TrimSpace(os.Getenv("GRATIA_K8S_NAMESPACE"))
		if ns == "" {
			ns = "gratiamesh"
		}
		if cfg.K8sName == "" {
			httpx.WriteError(w, http.StatusBadRequest, "sandbox has no k8s name; set config.k8s_name or deploy first")
			return
		}
		mcpURL = operator.InternalMCPURL(cfg.K8sName, ns)
	}

	if plain, perr := sbconfig.PlainKey(sandbox); perr == nil && plain != "" {
		ctx = tools.WithMCPInvokeKey(ctx, plain)
	}
	result, err := tools.InvokeMCPToolAtURL(ctx, mcpURL, cmd.Name, req.Arguments, int(cmd.ExecutionTimeoutSec)*1000)
	if err != nil {
		httpx.WriteError(w, http.StatusBadGateway, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"result": result})
}

type sandboxRuntimeItem struct {
	SandboxID uuid.UUID `json:"sandboxId"`
	operator.RuntimeStats
}

// runtimeStatsProbeTimeout bounds each live operator probe so one slow or hung
// sandbox cannot hold the sandboxes console for the operator's 120s client timeout.
const runtimeStatsProbeTimeout = 3 * time.Second

// collectRuntimeStats probes every sandbox in parallel. A failed or timed-out
// probe yields empty stats for that sandbox instead of failing the whole list.
func collectRuntimeStats(ctx context.Context, op operator.Operator, names []string) []operator.RuntimeStats {
	out := make([]operator.RuntimeStats, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pctx, cancel := context.WithTimeout(ctx, runtimeStatsProbeTimeout)
			defer cancel()
			st, err := op.RuntimeStats(pctx, name)
			if err != nil {
				st = operator.RuntimeStats{K8sName: name}
			}
			out[i] = st
		}()
	}
	wg.Wait()
	return out
}

func ListSandboxesRuntimeStats(w http.ResponseWriter, r *http.Request) {
	op := operator.Default()
	if !op.Enabled() {
		httpx.WriteError(w, http.StatusNotImplemented, "sandbox operator disabled")
		return
	}
	ctx := r.Context()
	sandboxes, err := db.New(db.Pool).ListSandboxes(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sandbox_operator", err)
		return
	}
	names := make([]string, len(sandboxes))
	for i, sb := range sandboxes {
		names[i] = deployConfigForSandbox(sb).K8sName
	}
	stats := collectRuntimeStats(ctx, op, names)
	out := make([]sandboxRuntimeItem, 0, len(sandboxes))
	for i, sb := range sandboxes {
		out = append(out, sandboxRuntimeItem{SandboxID: sb.ID, RuntimeStats: stats[i]})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
