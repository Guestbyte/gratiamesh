package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/sandbox/operator"
	"gratia/internal/tools"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const maxSandboxCommandSourceBytes = 128 << 10 // 128 KiB

func init() {
	register("sandboxes.commands.get", actionGetSandboxCommand)
	register("sandboxes.commands.create", actionCreateSandboxCommand)
	register("sandboxes.commands.update", actionUpdateSandboxCommand)
	register("sandboxes.commands.delete", actionDeleteSandboxCommand)
	register("sandboxes.commands.validate", actionValidateSandboxCommand)
	register("sandboxes.commands.test", actionTestSandboxCommand)
	register("sandboxes.runtime_stats", actionSandboxRuntimeStats)
}

func actionGetSandboxCommand(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		SandboxID     string `json:"sandbox_id"`
		SandboxName   string `json:"sandbox_name"`
		ID            string `json:"id"`
		Name          string `json:"name"`
		CommandID     string `json:"command_id"`
		CommandName   string `json:"command_name"`
		IncludeSource *bool  `json:"include_source"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	sandbox, err := resolveSandbox(ctx, queries, params.SandboxID, params.SandboxName)
	if err != nil {
		return "", err
	}
	cmd, err := resolveSandboxCommand(ctx, queries, sandbox.ID, firstNonEmpty(params.CommandID, params.ID), params.CommandName)
	if err != nil {
		return "", err
	}
	includeSource := true
	if params.IncludeSource != nil {
		includeSource = *params.IncludeSource
	}
	return encodeJSON(map[string]interface{}{
		"command":     sandboxCommandDetail(cmd, includeSource),
		"sandboxId":   sandbox.ID.String(),
		"sandboxName": sandbox.Name,
	})
}

func actionCreateSandboxCommand(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		SandboxID           string          `json:"sandbox_id"`
		SandboxName         string          `json:"sandbox_name"`
		Name                string          `json:"name"`
		Description         string          `json:"description"`
		InputSchema         json.RawMessage `json:"input_schema"`
		OutputSchema        json.RawMessage `json:"output_schema"`
		SourceCode          string          `json:"source_code"`
		SourceLanguage      string          `json:"source_language"`
		Enabled             *bool           `json:"enabled"`
		ExecutionTimeoutSec int             `json:"execution_timeout_sec"`
		Confirm             bool            `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "sandboxes.commands.create"); err != nil {
		return "", err
	}
	sandbox, err := resolveSandbox(ctx, queries, params.SandboxID, params.SandboxName)
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(params.Name)
	if name == "" {
		return "", fmt.Errorf("name is required")
	}
	lang := strings.TrimSpace(params.SourceLanguage)
	if lang == "" {
		lang = sandbox.RuntimeLanguage
	}
	if lang == "" {
		lang = "python"
	}
	if err := validatePlatformSandboxSourceCode(params.SourceCode, lang, sandboxScriptPolicy(sandbox)); err != nil {
		return "", err
	}
	inputSchema := params.InputSchema
	if len(inputSchema) == 0 {
		inputSchema = []byte(`{"type":"object"}`)
	}
	enabled := true
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	item, err := queries.CreateSandboxCommand(ctx, db.CreateSandboxCommandParams{
		SandboxID:           sandbox.ID,
		Name:                name,
		Description:         pgtype.Text{String: strings.TrimSpace(params.Description), Valid: strings.TrimSpace(params.Description) != ""},
		InputSchema:         inputSchema,
		OutputSchema:        params.OutputSchema,
		SourceCode:          params.SourceCode,
		SourceLanguage:      lang,
		Version:             1,
		Enabled:             enabled,
		ExecutionTimeoutSec: normalizePlatformExecutionTimeoutSec(params.ExecutionTimeoutSec),
	})
	if err != nil {
		return "", fmt.Errorf("create sandbox command: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "create", ResourceType: "sandbox_command",
		ResourceID: item.ID.String(), ResourceName: item.Name,
		Summary: fmt.Sprintf("created sandbox command on %s via platform assistant", sandbox.Name),
	})
	return encodeJSON(map[string]interface{}{
		"created":   true,
		"command":   sandboxCommandDetail(item, false),
		"sandboxId": sandbox.ID.String(), "sandboxName": sandbox.Name,
	})
}

func actionUpdateSandboxCommand(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		SandboxID           string          `json:"sandbox_id"`
		SandboxName         string          `json:"sandbox_name"`
		CommandID           string          `json:"command_id"`
		CommandName         string          `json:"command_name"`
		Name                string          `json:"name"`
		Description         string          `json:"description"`
		InputSchema         json.RawMessage `json:"input_schema"`
		OutputSchema        json.RawMessage `json:"output_schema"`
		SourceCode          string          `json:"source_code"`
		SourceLanguage      string          `json:"source_language"`
		Enabled             *bool           `json:"enabled"`
		ExecutionTimeoutSec int             `json:"execution_timeout_sec"`
		Confirm             bool            `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "sandboxes.commands.update"); err != nil {
		return "", err
	}
	sandbox, err := resolveSandbox(ctx, queries, params.SandboxID, params.SandboxName)
	if err != nil {
		return "", err
	}
	existing, err := resolveSandboxCommand(ctx, queries, sandbox.ID, params.CommandID, params.CommandName)
	if err != nil {
		return "", err
	}
	newName := existing.Name
	if n := strings.TrimSpace(params.Name); n != "" {
		newName = n
	}
	lang := existing.SourceLanguage
	if l := strings.TrimSpace(params.SourceLanguage); l != "" {
		lang = l
	}
	if lang == "" {
		lang = sandbox.RuntimeLanguage
	}
	sourceCode := existing.SourceCode
	if params.SourceCode != "" {
		sourceCode = params.SourceCode
	}
	if err := validatePlatformSandboxSourceCode(sourceCode, lang, sandboxScriptPolicy(sandbox)); err != nil {
		return "", err
	}
	inputSchema := existing.InputSchema
	if len(params.InputSchema) > 0 && string(params.InputSchema) != "null" {
		inputSchema = params.InputSchema
	}
	outputSchema := existing.OutputSchema
	if len(params.OutputSchema) > 0 && string(params.OutputSchema) != "null" {
		outputSchema = params.OutputSchema
	}
	desc := existing.Description
	if params.Description != "" {
		desc = pgtype.Text{String: strings.TrimSpace(params.Description), Valid: true}
	}
	enabled := existing.Enabled
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	timeout := existing.ExecutionTimeoutSec
	if params.ExecutionTimeoutSec > 0 {
		timeout = normalizePlatformExecutionTimeoutSec(params.ExecutionTimeoutSec)
	}
	sourceVersions := appendPlatformCommandSourceVersion(
		existing.SourceVersions, existing.SourceCode, sourceCode, time.Now().UTC(),
	)
	item, err := queries.UpdateSandboxCommand(ctx, db.UpdateSandboxCommandParams{
		ID:                  existing.ID,
		Name:                newName,
		Description:         desc,
		InputSchema:         inputSchema,
		OutputSchema:        outputSchema,
		SourceCode:          sourceCode,
		SourceLanguage:      lang,
		Enabled:             enabled,
		ExecutionTimeoutSec: timeout,
		SourceVersions:      sourceVersions,
	})
	if err != nil {
		return "", fmt.Errorf("update sandbox command: %w", err)
	}
	synced, syncErr := syncPlatformMCPToolsForCommand(ctx, queries, sandbox, item)
	out := map[string]interface{}{
		"updated":   true,
		"command":   sandboxCommandDetail(item, false),
		"sandboxId": sandbox.ID.String(), "sandboxName": sandbox.Name,
		"mcpToolsSynced": synced,
	}
	if syncErr != nil {
		out["mcpToolsSyncError"] = syncErr.Error()
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "sandbox_command",
		ResourceID: item.ID.String(), ResourceName: item.Name,
		Summary: fmt.Sprintf("updated sandbox command on %s via platform assistant", sandbox.Name),
	})
	return encodeJSON(out)
}

func actionDeleteSandboxCommand(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		SandboxID   string `json:"sandbox_id"`
		SandboxName string `json:"sandbox_name"`
		CommandID   string `json:"command_id"`
		CommandName string `json:"command_name"`
		Confirm     bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "sandboxes.commands.delete"); err != nil {
		return "", err
	}
	sandbox, err := resolveSandbox(ctx, queries, params.SandboxID, params.SandboxName)
	if err != nil {
		return "", err
	}
	cmd, err := resolveSandboxCommand(ctx, queries, sandbox.ID, params.CommandID, params.CommandName)
	if err != nil {
		return "", err
	}
	if err := queries.DeleteSandboxCommand(ctx, cmd.ID); err != nil {
		return "", fmt.Errorf("delete sandbox command: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "delete", ResourceType: "sandbox_command",
		ResourceID: cmd.ID.String(), ResourceName: cmd.Name,
		Summary: fmt.Sprintf("deleted sandbox command from %s via platform assistant", sandbox.Name),
	})
	return encodeJSON(map[string]interface{}{
		"deleted": true,
		"id":      cmd.ID.String(), "name": cmd.Name,
		"sandboxId": sandbox.ID.String(), "sandboxName": sandbox.Name,
	})
}

func actionValidateSandboxCommand(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		SandboxID      string `json:"sandbox_id"`
		SandboxName    string `json:"sandbox_name"`
		SourceCode     string `json:"source_code"`
		SourceLanguage string `json:"source_language"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	sandbox, err := resolveSandbox(ctx, queries, params.SandboxID, params.SandboxName)
	if err != nil {
		return "", err
	}
	lang := strings.TrimSpace(params.SourceLanguage)
	if lang == "" {
		lang = sandbox.RuntimeLanguage
	}
	if lang == "" {
		lang = "python"
	}
	policy := sandboxScriptPolicy(sandbox)
	if err := validatePlatformSandboxSourceCode(params.SourceCode, lang, policy); err != nil {
		return "", err
	}
	return encodeJSON(map[string]interface{}{
		"ok":           true,
		"scriptPolicy": string(policy),
		"language":     lang,
		"sandboxId":    sandbox.ID.String(),
		"sandboxName":  sandbox.Name,
	})
}

func actionTestSandboxCommand(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		SandboxID   string          `json:"sandbox_id"`
		SandboxName string          `json:"sandbox_name"`
		CommandID   string          `json:"command_id"`
		CommandName string          `json:"command_name"`
		Arguments   json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	sandbox, err := resolveSandbox(ctx, queries, params.SandboxID, params.SandboxName)
	if err != nil {
		return "", err
	}
	cmd, err := resolveSandboxCommand(ctx, queries, sandbox.ID, params.CommandID, params.CommandName)
	if err != nil {
		return "", err
	}
	arguments := params.Arguments
	if len(arguments) == 0 || string(arguments) == "null" {
		arguments = []byte("{}")
	}
	mcpURL, err := platformSandboxMCPURL(sandbox)
	if err != nil {
		return "", err
	}
	result, err := tools.InvokeMCPToolAtURL(
		ctx, mcpURL, cmd.Name, arguments, int(cmd.ExecutionTimeoutSec)*1000,
	)
	if err != nil {
		return "", fmt.Errorf("mcp invoke: %w", err)
	}
	return encodeJSON(map[string]interface{}{
		"ok":          true,
		"result":      truncate(result, 12000),
		"commandName": cmd.Name,
		"mcpUrl":      mcpURL,
		"sandboxId":   sandbox.ID.String(),
		"sandboxName": sandbox.Name,
	})
}

func actionSandboxRuntimeStats(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	op := operator.Default()
	if !op.Enabled() {
		return "", fmt.Errorf("sandbox operator disabled")
	}
	var sandboxes []db.GratiaSandbox
	if strings.TrimSpace(params.ID) != "" || strings.TrimSpace(params.Name) != "" {
		sb, err := resolveSandbox(ctx, queries, params.ID, params.Name)
		if err != nil {
			return "", err
		}
		sandboxes = []db.GratiaSandbox{sb}
	} else {
		rows, err := queries.ListSandboxes(ctx)
		if err != nil {
			return "", fmt.Errorf("list sandboxes: %w", err)
		}
		sandboxes = rows
	}
	items := make([]map[string]interface{}, 0, len(sandboxes))
	for _, sb := range sandboxes {
		cfg := parseSandboxDeployConfig(sb)
		stats, err := op.RuntimeStats(ctx, cfg.K8sName)
		if err != nil {
			return "", fmt.Errorf("runtime stats %s: %w", sb.Name, err)
		}
		items = append(items, map[string]interface{}{
			"sandboxId": sb.ID.String(), "sandboxName": sb.Name,
			"status": sb.Status, "k8sName": cfg.K8sName,
			"podsReady": stats.PodsReady, "podsTotal": stats.PodsTotal,
			"cpuMillicores": stats.CPUMillicores, "memoryBytes": stats.MemoryBytes,
			"cpuLimitMillicores": stats.CPULimitMillicores, "memoryLimitBytes": stats.MemoryLimitBytes,
			"cpuPercent": stats.CPUPercent, "memoryPercent": stats.MemoryPercent,
			"metricsAvailable": stats.MetricsAvailable,
		})
	}
	return encodeJSON(map[string]interface{}{"count": len(items), "sandboxes": items})
}

func resolveSandboxCommand(
	ctx context.Context, queries *db.Queries, sandboxID uuid.UUID, idStr, name string,
) (db.GratiaSandboxCommand, error) {
	if strings.TrimSpace(idStr) != "" {
		id, err := uuid.Parse(strings.TrimSpace(idStr))
		if err != nil {
			return db.GratiaSandboxCommand{}, fmt.Errorf("invalid command_id")
		}
		cmd, err := queries.GetSandboxCommandByID(ctx, id)
		if err != nil || cmd.SandboxID != sandboxID {
			return db.GratiaSandboxCommand{}, fmt.Errorf("command not found")
		}
		return cmd, nil
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return db.GratiaSandboxCommand{}, fmt.Errorf("provide command_id or command_name")
	}
	cmd, err := queries.GetSandboxCommandByName(ctx, db.GetSandboxCommandByNameParams{
		SandboxID: sandboxID, Name: name,
	})
	if err != nil {
		return db.GratiaSandboxCommand{}, fmt.Errorf("command not found")
	}
	return cmd, nil
}

func sandboxCommandDetail(cmd db.GratiaSandboxCommand, includeSource bool) map[string]interface{} {
	out := map[string]interface{}{
		"id": cmd.ID.String(), "name": cmd.Name, "enabled": cmd.Enabled,
		"version": cmd.Version, "executionTimeoutSec": cmd.ExecutionTimeoutSec,
	}
	if cmd.Description.Valid {
		out["description"] = cmd.Description.String
	}
	if cmd.SourceLanguage != "" {
		out["sourceLanguage"] = cmd.SourceLanguage
	}
	if len(cmd.InputSchema) > 0 {
		var schema interface{}
		if json.Unmarshal(cmd.InputSchema, &schema) == nil {
			out["inputSchema"] = schema
		}
	}
	if includeSource {
		out["sourceCode"] = cmd.SourceCode
	} else {
		out["sourceCodeLength"] = len(cmd.SourceCode)
	}
	if cmd.UpdatedAt.Valid {
		out["updatedAt"] = cmd.UpdatedAt.Time.UTC().Format(timeRFC3339)
	}
	return out
}

func sandboxScriptPolicy(sandbox db.GratiaSandbox) operator.ScriptPolicy {
	return parseSandboxDeployConfig(sandbox).ScriptPolicy
}

func platformSandboxMCPURL(sandbox db.GratiaSandbox) (string, error) {
	if sandbox.InternalBaseURL.Valid && sandbox.InternalBaseURL.String != "" {
		return sandbox.InternalBaseURL.String, nil
	}
	cfg := parseSandboxDeployConfig(sandbox)
	if cfg.K8sName == "" {
		return "", fmt.Errorf("sandbox has no k8s name; deploy first or set config.k8s_name")
	}
	ns := strings.TrimSpace(os.Getenv("GRATIA_K8S_NAMESPACE"))
	if ns == "" {
		ns = "gratiamesh"
	}
	return operator.InternalMCPURL(cfg.K8sName, ns), nil
}

func validatePlatformSandboxSourceCode(source, runtimeLanguage string, policy operator.ScriptPolicy) error {
	if len(source) > maxSandboxCommandSourceBytes {
		return fmt.Errorf("source_code exceeds 128KiB limit")
	}
	src := strings.TrimSpace(source)
	if src == "" {
		return fmt.Errorf("source_code is required")
	}
	switch operator.NormalizeLanguage(runtimeLanguage) {
	case "nodejs":
		if !(strings.Contains(src, "function execute") ||
			strings.Contains(src, "execute =") ||
			strings.Contains(src, "exports.execute") ||
			strings.Contains(src, "module.exports")) {
			return fmt.Errorf("source_code must define execute(input) for nodejs")
		}
	case "go":
		if !strings.Contains(src, "func Execute") {
			return fmt.Errorf("source_code must define func Execute(...) for go")
		}
	default:
		if !strings.Contains(src, "def execute") {
			return fmt.Errorf("source_code must define execute(input)")
		}
	}
	if err := operator.ValidateScriptPolicy(src, runtimeLanguage, policy); err != nil {
		return err
	}
	return nil
}

func normalizePlatformExecutionTimeoutSec(sec int) int32 {
	const defaultSec = 60
	const maxSec = 120
	if sec <= 0 {
		return defaultSec
	}
	if sec > maxSec {
		return maxSec
	}
	return int32(sec)
}

type platformCommandSourceVersion struct {
	Version    int32     `json:"version"`
	SourceCode string    `json:"sourceCode"`
	SavedAt    time.Time `json:"savedAt"`
}

func appendPlatformCommandSourceVersion(existing []byte, previousSource, nextSource string, now time.Time) []byte {
	const maxVersions = 3
	if previousSource == nextSource {
		if len(existing) == 0 {
			return []byte("[]")
		}
		return existing
	}
	var hist []platformCommandSourceVersion
	_ = json.Unmarshal(existing, &hist)
	maxVer := int32(0)
	for _, h := range hist {
		if h.Version > maxVer {
			maxVer = h.Version
		}
	}
	entry := platformCommandSourceVersion{
		Version: maxVer + 1, SourceCode: previousSource, SavedAt: now.UTC(),
	}
	hist = append([]platformCommandSourceVersion{entry}, hist...)
	if len(hist) > maxVersions {
		hist = hist[:maxVersions]
	}
	b, err := json.Marshal(hist)
	if err != nil {
		return []byte("[]")
	}
	return b
}

func syncPlatformMCPToolsForCommand(
	ctx context.Context, q *db.Queries, sandbox db.GratiaSandbox, cmd db.GratiaSandboxCommand,
) (int, error) {
	serverName := sandbox.Name
	if sandbox.MCPServerID.Valid {
		if srv, err := q.GetMCPServerByID(ctx, sandbox.MCPServerID.UUID); err == nil && srv.Name != "" {
			serverName = srv.Name
		}
	}
	toolsRows, err := q.ListTools(ctx)
	if err != nil {
		return 0, fmt.Errorf("list tools: %w", err)
	}
	desc := ""
	if cmd.Description.Valid {
		desc = cmd.Description.String
	}
	synced := 0
	for _, tool := range toolsRows {
		if tool.ToolType != "mcp" {
			continue
		}
		var cfg struct {
			MCPServerName string                 `json:"mcp_server_name"`
			MCPToolName   string                 `json:"mcp_tool_name"`
			InputSchema   map[string]interface{} `json:"input_schema"`
			TimeoutMS     int                    `json:"timeout_ms"`
		}
		if err := json.Unmarshal(tool.Config, &cfg); err != nil {
			continue
		}
		if cfg.MCPToolName == "" || cfg.MCPServerName != serverName || cfg.MCPToolName != cmd.Name {
			continue
		}
		if len(cmd.InputSchema) > 0 {
			var schema map[string]interface{}
			if err := json.Unmarshal(cmd.InputSchema, &schema); err == nil {
				cfg.InputSchema = schema
			}
		}
		if cmd.ExecutionTimeoutSec > 0 {
			cfg.TimeoutMS = int(cmd.ExecutionTimeoutSec) * 1000
		}
		newCfg, err := json.Marshal(cfg)
		if err != nil {
			return synced, err
		}
		_, err = q.UpdateTool(ctx, db.UpdateToolParams{
			ID: tool.ID, Name: tool.Name, ToolType: tool.ToolType,
			Description: pgtype.Text{String: desc, Valid: desc != ""},
			Config:      newCfg, Enabled: tool.Enabled,
		})
		if err != nil {
			return synced, fmt.Errorf("update tool %s: %w", tool.Name, err)
		}
		synced++
	}
	return synced, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func sandboxDetail(s db.GratiaSandbox) map[string]interface{} {
	out := sandboxSummary(s)
	if len(s.Config) > 0 && string(s.Config) != "null" {
		var cfg interface{}
		if json.Unmarshal(s.Config, &cfg) == nil {
			out["config"] = cfg
		}
	}
	cfg := parseSandboxDeployConfig(s)
	out["deploy"] = map[string]interface{}{
		"k8sName": cfg.K8sName, "replicas": cfg.Replicas, "image": cfg.Image,
		"cpuRequest": cfg.CPURequest, "memoryRequest": cfg.MemoryRequest,
		"cpuLimit": cfg.CPULimit, "memoryLimit": cfg.MemoryLimit,
		"snapshotTtlSec": cfg.SnapshotTTLSec, "networkPolicy": cfg.NetworkPolicy,
		"egress": string(cfg.Egress), "scriptPolicy": string(cfg.ScriptPolicy),
	}
	if len(s.PublishedSnapshot) > 0 {
		var snap platformSandboxSnapshot
		if err := json.Unmarshal(s.PublishedSnapshot, &snap); err == nil {
			out["publishedSnapshot"] = map[string]interface{}{
				"name": snap.Name, "runtimeLanguage": snap.RuntimeLanguage,
				"commandCount": len(snap.Commands),
				"commandNames": snapshotCommandNames(snap.Commands),
			}
		} else {
			out["publishedSnapshot"] = map[string]interface{}{
				"commandCount": -1,
				"parseError":   true,
			}
		}
	}
	return out
}

func snapshotCommandNames(cmds []platformSandboxCmdSnapshot) []string {
	names := make([]string, 0, len(cmds))
	for _, c := range cmds {
		names = append(names, c.Name)
	}
	return names
}
