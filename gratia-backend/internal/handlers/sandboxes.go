package handlers

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/sandbox/operator"
	"gratia/internal/sandbox/sbconfig"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type SandboxRequest struct {
	Name            string          `json:"name"`
	RuntimeLanguage string          `json:"runtime_language"`
	Status          string          `json:"status"`
	MCPServerID     *uuid.UUID      `json:"mcp_server_id,omitempty"`
	InternalBaseURL string          `json:"internal_base_url,omitempty"`
	Config          json.RawMessage `json:"config,omitempty"`
}

// sandboxConfigNeedsSecurity is true when config sets high-risk policy (open scripts / web egress).
func sandboxConfigNeedsSecurity(cfg []byte) bool {
	if len(cfg) == 0 {
		return false
	}
	var m map[string]any
	if err := json.Unmarshal(cfg, &m); err != nil {
		return false
	}
	if sp, ok := m["script_policy"].(string); ok && strings.EqualFold(strings.TrimSpace(sp), "open") {
		return true
	}
	if eg, ok := m["egress"].(string); ok && strings.EqualFold(strings.TrimSpace(eg), "web") {
		return true
	}
	return false
}

type SandboxCommandRequest struct {
	Name                string          `json:"name"`
	Description         string          `json:"description,omitempty"`
	InputSchema         json.RawMessage `json:"input_schema,omitempty"`
	OutputSchema        json.RawMessage `json:"output_schema,omitempty"`
	SourceCode          string          `json:"source_code"`
	SourceLanguage      string          `json:"source_language,omitempty"`
	Enabled             *bool           `json:"enabled,omitempty"` // nil → true on create
	ExecutionTimeoutSec int             `json:"execution_timeout_sec,omitempty"`
}

type sandboxCommandSnapshot struct {
	Name                string          `json:"name"`
	Description         string          `json:"description,omitempty"`
	InputSchema         json.RawMessage `json:"input_schema"`
	SourceCode          string          `json:"source_code"`
	ExecutionTimeoutSec int             `json:"execution_timeout_sec,omitempty"`
}

type sandboxPublishedSnapshot struct {
	Name            string                   `json:"name"`
	RuntimeLanguage string                   `json:"runtime_language"`
	Commands        []sandboxCommandSnapshot `json:"commands"`
	Runtime         sbconfig.Allowlist       `json:"runtime,omitempty"`
}

func MCPInternalKeyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimSpace(r.Header.Get("X-Gratia-MCP-Key"))
		if strings.HasPrefix(got, auth.SandboxKeyPrefix) {
			q := db.New(db.Pool)
			sandbox, err := auth.ResolveSandboxKey(r.Context(), q, got)
			if err != nil {
				httpx.WriteError(w, http.StatusUnauthorized, "invalid mcp key")
				return
			}
			next.ServeHTTP(w, r.WithContext(auth.WithSandboxID(r.Context(), sandbox.ID)))
			return
		}
		expected, err := resolveMCPPublishKey()
		if err != nil {
			httpx.WriteError(w, http.StatusServiceUnavailable, "mcp publish key not configured")
			return
		}
		if !secureStringEqual(got, expected) {
			httpx.WriteError(w, http.StatusUnauthorized, "invalid mcp key")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// resolveMCPPublishKey returns the shared MCP snapshot key.
// In production-like APP_ENV the key is required (no insecure default).
func resolveMCPPublishKey() (string, error) {
	key := strings.TrimSpace(os.Getenv("GRATIA_MCP_PUBLISH_KEY"))
	if key != "" {
		return key, nil
	}
	if allowInsecureMCPPublishKey() {
		return "dev-mcp-key", nil
	}
	return "", errMCPPublishKeyRequired
}

var errMCPPublishKeyRequired = errString("GRATIA_MCP_PUBLISH_KEY is required")

type errString string

func (e errString) Error() string { return string(e) }

func allowInsecureMCPPublishKey() bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("GRATIA_MCP_ALLOW_INSECURE_PUBLISH_KEY")), "true") {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV"))) {
	case "development", "dev", "local", "test":
		return true
	default:
		return false
	}
}

func secureStringEqual(a, b string) bool {
	ab := []byte(a)
	bb := []byte(b)
	if len(ab) != len(bb) {
		// Compare against self to keep roughly constant work on length mismatch.
		return subtle.ConstantTimeCompare(ab, ab) == 1 && false
	}
	return subtle.ConstantTimeCompare(ab, bb) == 1
}

func ListSandboxes(w http.ResponseWriter, r *http.Request) {
	items, err := db.New(db.Pool).ListSandboxes(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sandboxes", err)
		return
	}
	writeSandboxesJSON(w, items)
}

func CreateSandbox(w http.ResponseWriter, r *http.Request) {
	var req SandboxRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name required")
		return
	}
	runtime := strings.TrimSpace(req.RuntimeLanguage)
	if runtime == "" {
		runtime = "python"
	}
	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = "draft"
	}
	cfg := req.Config
	if len(cfg) == 0 {
		cfg = []byte("{}")
	}
	mode := sandboxDeploymentMode()
	allowRemote := mode == operator.ModeNone
	cfg, vErr := validateSandboxRequestConfig(mode, strings.TrimSpace(req.Name), runtime, strings.TrimSpace(req.InternalBaseURL), cfg, allowRemote)
	if vErr != nil {
		writeConfigValidationError(w, vErr)
		return
	}
	if sandboxConfigNeedsSecurity(cfg) && !requirePermission(w, r, db.New(db.Pool), "sandboxes.security") {
		return
	}
	var mcpID uuid.NullUUID
	if req.MCPServerID != nil && *req.MCPServerID != uuid.Nil {
		mcpID = uuid.NullUUID{UUID: *req.MCPServerID, Valid: true}
	}
	internalURL := strings.TrimSpace(req.InternalBaseURL)
	if mode == operator.ModeDocker {
		internalURL = ""
	}
	item, err := db.New(db.Pool).CreateSandbox(r.Context(), db.CreateSandboxParams{
		Name:            strings.TrimSpace(req.Name),
		RuntimeLanguage: runtime,
		Status:          status,
		MCPServerID:     mcpID,
		InternalBaseURL: pgtype.Text{String: internalURL, Valid: internalURL != ""},
		Config:          cfg,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sandboxes", err)
		return
	}
	writeSandboxJSON(w, http.StatusCreated, item)
}

func GetSandbox(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	item, err := db.New(db.Pool).GetSandboxByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	writeSandboxJSON(w, http.StatusOK, item)
}

func UpdateSandbox(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req SandboxRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	cfg := req.Config
	if len(cfg) == 0 {
		cfg = []byte("{}")
	}
	runtime := strings.TrimSpace(req.RuntimeLanguage)
	if runtime == "" {
		runtime = "python"
	}
	mode := sandboxDeploymentMode()
	existing, gErr := db.New(db.Pool).GetSandboxByID(r.Context(), id)
	if gErr != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	allowRemote := mode == operator.ModeNone
	if mode == operator.ModeDocker && isExternallyManagedSandbox(existing) {
		allowRemote = true
	}
	cfg, vErr := validateSandboxRequestConfig(mode, strings.TrimSpace(req.Name), runtime, strings.TrimSpace(req.InternalBaseURL), cfg, allowRemote)
	if vErr != nil {
		writeConfigValidationError(w, vErr)
		return
	}
	if sandboxConfigNeedsSecurity(cfg) && !requirePermission(w, r, db.New(db.Pool), "sandboxes.security") {
		return
	}
	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = "draft"
	}
	var mcpID uuid.NullUUID
	if req.MCPServerID != nil && *req.MCPServerID != uuid.Nil {
		mcpID = uuid.NullUUID{UUID: *req.MCPServerID, Valid: true}
	}
	internalURL := strings.TrimSpace(req.InternalBaseURL)
	if mode == operator.ModeDocker && !allowRemote {
		if existing.InternalBaseURL.Valid {
			internalURL = existing.InternalBaseURL.String
		} else {
			internalURL = ""
		}
	}
	item, err := db.New(db.Pool).UpdateSandbox(r.Context(), db.UpdateSandboxParams{
		ID:              id,
		Name:            strings.TrimSpace(req.Name),
		RuntimeLanguage: runtime,
		Status:          status,
		MCPServerID:     mcpID,
		InternalBaseURL: pgtype.Text{String: internalURL, Valid: internalURL != ""},
		Config:          cfg,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sandboxes", err)
		return
	}
	writeSandboxJSON(w, http.StatusOK, item)
}

func DeleteSandbox(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	sandbox, err := q.GetSandboxByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "sandbox not found")
		return
	}

	// Tear down Kubernetes resources before removing the DB row so pods/MCP
	// endpoints do not outlive the sandbox record.
	op := operator.Default()
	if op.Enabled() {
		cfg := deployConfigForSandbox(sandbox)
		if strings.TrimSpace(cfg.K8sName) != "" {
			if uerr := op.Undeploy(ctx, cfg.K8sName); uerr != nil {
				httpx.WriteInternalError(w, "handlers/sandboxes", fmt.Errorf("undeploy k8s sandbox: %w", uerr))
				return
			}
		}
	}

	if err := q.DeleteSandbox(ctx, id); err != nil {
		httpx.WriteInternalError(w, "handlers/sandboxes", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func ListSandboxCommands(w http.ResponseWriter, r *http.Request) {
	sandboxID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid sandbox id")
		return
	}
	items, err := db.New(db.Pool).ListSandboxCommands(r.Context(), sandboxID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sandboxes", err)
		return
	}
	writeSandboxCommandsJSON(w, items)
}

func CreateSandboxCommand(w http.ResponseWriter, r *http.Request) {
	sandboxID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid sandbox id")
		return
	}
	var req SandboxCommandRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name required")
		return
	}
	q := db.New(db.Pool)
	sandbox, err := q.GetSandboxByID(r.Context(), sandboxID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "sandbox not found")
		return
	}
	lang := strings.TrimSpace(req.SourceLanguage)
	if lang == "" {
		lang = sandbox.RuntimeLanguage
	}
	if lang == "" {
		lang = "python"
	}
	if err := validateSandboxSourceCode(req.SourceCode, lang, sandboxScriptPolicy(sandbox)); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	inputSchema := req.InputSchema
	if len(inputSchema) == 0 {
		inputSchema = []byte(`{"type":"object"}`)
	}
	item, err := q.CreateSandboxCommand(r.Context(), db.CreateSandboxCommandParams{
		SandboxID:           sandboxID,
		Name:                strings.TrimSpace(req.Name),
		Description:         pgtype.Text{String: strings.TrimSpace(req.Description), Valid: strings.TrimSpace(req.Description) != ""},
		InputSchema:         inputSchema,
		OutputSchema:        req.OutputSchema,
		SourceCode:          req.SourceCode,
		SourceLanguage:      lang,
		Version:             1,
		Enabled:             sandboxCommandEnabled(req.Enabled, true),
		ExecutionTimeoutSec: normalizeExecutionTimeoutSec(req.ExecutionTimeoutSec),
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sandboxes", err)
		return
	}
	writeSandboxCommandJSON(w, http.StatusCreated, item)
}

// ValidateSandboxCommand dry-runs script_policy + execute-contract without persisting.
func ValidateSandboxCommand(w http.ResponseWriter, r *http.Request) {
	sandboxID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid sandbox id")
		return
	}
	var req SandboxCommandRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	q := db.New(db.Pool)
	sandbox, err := q.GetSandboxByID(r.Context(), sandboxID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "sandbox not found")
		return
	}
	lang := strings.TrimSpace(req.SourceLanguage)
	if lang == "" {
		lang = sandbox.RuntimeLanguage
	}
	if lang == "" {
		lang = "python"
	}
	if err := validateSandboxSourceCode(req.SourceCode, lang, sandboxScriptPolicy(sandbox)); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"ok":            true,
		"script_policy": string(sandboxScriptPolicy(sandbox)),
		"language":      lang,
	})
}

func UpdateSandboxCommand(w http.ResponseWriter, r *http.Request) {
	sandboxID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid sandbox id")
		return
	}
	cmdID, err := uuid.Parse(chi.URLParam(r, "commandId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid command id")
		return
	}
	var req SandboxCommandRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	sandbox, err := q.GetSandboxByID(ctx, sandboxID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "sandbox not found")
		return
	}
	lang := strings.TrimSpace(req.SourceLanguage)
	if lang == "" {
		lang = sandbox.RuntimeLanguage
	}
	if lang == "" {
		lang = "python"
	}
	if err := validateSandboxSourceCode(req.SourceCode, lang, sandboxScriptPolicy(sandbox)); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	existing, err := q.GetSandboxCommandByID(ctx, cmdID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "command not found")
		return
	}
	if existing.SandboxID != sandboxID {
		httpx.WriteError(w, http.StatusNotFound, "command not found")
		return
	}
	inputSchema := req.InputSchema
	if len(inputSchema) == 0 {
		inputSchema = []byte(`{"type":"object"}`)
	}
	sourceVersions := appendSandboxCommandSourceVersion(
		existing.SourceVersions,
		existing.SourceCode,
		req.SourceCode,
		time.Now().UTC(),
	)
	item, err := q.UpdateSandboxCommand(ctx, db.UpdateSandboxCommandParams{
		ID:                  cmdID,
		Name:                strings.TrimSpace(req.Name),
		Description:         pgtype.Text{String: strings.TrimSpace(req.Description), Valid: strings.TrimSpace(req.Description) != ""},
		InputSchema:         inputSchema,
		OutputSchema:        req.OutputSchema,
		SourceCode:          req.SourceCode,
		SourceLanguage:      lang,
		Enabled:             sandboxCommandEnabled(req.Enabled, existing.Enabled),
		ExecutionTimeoutSec: normalizeExecutionTimeoutSec(req.ExecutionTimeoutSec),
		SourceVersions:      sourceVersions,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sandboxes", err)
		return
	}
	synced := 0
	syncErr := ""
	var syncE error
	synced, syncE = syncMCPToolsForSandboxCommand(ctx, q, sandbox, item)
	if syncE != nil {
		syncErr = syncE.Error()
	}
	writeSandboxCommandSaveJSON(w, http.StatusOK, item, synced, syncErr)
}

func DeleteSandboxCommand(w http.ResponseWriter, r *http.Request) {
	cmdID, err := uuid.Parse(chi.URLParam(r, "commandId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid command id")
		return
	}
	if err := db.New(db.Pool).DeleteSandboxCommand(r.Context(), cmdID); err != nil {
		httpx.WriteInternalError(w, "handlers/sandboxes", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func PublishSandbox(w http.ResponseWriter, r *http.Request) {
	sandboxID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid sandbox id")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	sandbox, err := q.GetSandboxByID(ctx, sandboxID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "sandbox not found")
		return
	}
	policy := sandboxScriptPolicy(sandbox)
	cmds, listErr := q.ListSandboxCommands(ctx, sandboxID)
	if listErr != nil {
		httpx.WriteInternalError(w, "handlers/sandboxes", listErr)
		return
	}
	for _, cmd := range cmds {
		if !cmd.Enabled {
			continue
		}
		lang := strings.TrimSpace(cmd.SourceLanguage)
		if lang == "" {
			lang = sandbox.RuntimeLanguage
		}
		if err := validateSandboxSourceCode(cmd.SourceCode, lang, policy); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("command %q: %s", cmd.Name, err.Error()))
			return
		}
	}
	snapshot, err := buildSandboxSnapshot(ctx, q, sandbox)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sandboxes", err)
		return
	}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sandboxes", err)
		return
	}
	updated, err := q.PublishSandbox(ctx, db.PublishSandboxParams{
		ID:                sandboxID,
		PublishedSnapshot: raw,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sandboxes", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"sandbox":  newSandboxResponse(updated),
		"snapshot": snapshot,
	})
}

func GetPublishedSandboxByName(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(chi.URLParam(r, "name"))
	if name == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name required")
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	sandbox, err := q.GetSandboxByName(ctx, name)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "sandbox not found")
		return
	}
	if sid, ok := auth.SandboxIDFromContext(ctx); ok && sid != sandbox.ID {
		httpx.WriteError(w, http.StatusForbidden, "sandbox key mismatch")
		return
	}
	if len(sandbox.PublishedSnapshot) > 0 {
		w.Header().Set("Content-Type", "application/json")
		w.Write(sandbox.PublishedSnapshot)
		return
	}
	snapshot, err := buildSandboxSnapshot(ctx, q, sandbox)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sandboxes", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(snapshot)
}

func buildSandboxSnapshot(ctx context.Context, q *db.Queries, sandbox db.GratiaSandbox) (sandboxPublishedSnapshot, error) {
	commands, err := q.ListEnabledSandboxCommands(ctx, sandbox.ID)
	if err != nil {
		return sandboxPublishedSnapshot{}, err
	}
	out := sandboxPublishedSnapshot{
		Name:            sandbox.Name,
		RuntimeLanguage: sandbox.RuntimeLanguage,
		Commands:        make([]sandboxCommandSnapshot, 0, len(commands)),
		Runtime:         sbconfig.ParseAllowlist(sandbox.Config),
	}
	for _, cmd := range commands {
		desc := ""
		if cmd.Description.Valid {
			desc = cmd.Description.String
		}
		schema := cmd.InputSchema
		if len(schema) == 0 {
			schema = []byte(`{"type":"object"}`)
		}
		out.Commands = append(out.Commands, sandboxCommandSnapshot{
			Name:                cmd.Name,
			Description:         desc,
			InputSchema:         schema,
			SourceCode:          cmd.SourceCode,
			ExecutionTimeoutSec: int(normalizeExecutionTimeoutSec(int(cmd.ExecutionTimeoutSec))),
		})
	}
	return out, nil
}
