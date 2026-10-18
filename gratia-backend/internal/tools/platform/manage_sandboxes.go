package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/sandbox/operator"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func init() {
	register("sandboxes.create", actionCreateSandbox)
	register("sandboxes.update", actionUpdateSandbox)
	register("sandboxes.delete", actionDeleteSandbox)
	register("sandboxes.publish", actionPublishSandbox)
	register("sandboxes.deploy", actionDeploySandbox)
	register("sandboxes.stop", actionStopSandbox)
	register("sandboxes.restart", actionRestartSandbox)
	register("sandboxes.commands", actionListSandboxCommands)
}

func actionCreateSandbox(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		Name            string          `json:"name"`
		RuntimeLanguage string          `json:"runtime_language"`
		Status          string          `json:"status"`
		MCPServerID     string          `json:"mcp_server_id"`
		InternalBaseURL string          `json:"internal_base_url"`
		Config          json.RawMessage `json:"config"`
		Confirm         bool            `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "sandboxes.create"); err != nil {
		return "", err
	}
	name := strings.TrimSpace(params.Name)
	if name == "" {
		return "", fmt.Errorf("name is required")
	}
	runtime := strings.TrimSpace(params.RuntimeLanguage)
	if runtime == "" {
		runtime = "python"
	}
	status := strings.TrimSpace(params.Status)
	if status == "" {
		status = "draft"
	}
	cfg := params.Config
	if len(cfg) == 0 || string(cfg) == "null" {
		cfg = []byte("{}")
	}
	var mcpID uuid.NullUUID
	if strings.TrimSpace(params.MCPServerID) != "" {
		id, err := uuid.Parse(strings.TrimSpace(params.MCPServerID))
		if err != nil {
			return "", fmt.Errorf("invalid mcp_server_id")
		}
		mcpID = uuid.NullUUID{UUID: id, Valid: true}
	}
	item, err := queries.CreateSandbox(ctx, db.CreateSandboxParams{
		Name:            name,
		RuntimeLanguage: runtime,
		Status:          status,
		MCPServerID:     mcpID,
		InternalBaseURL: pgtype.Text{String: strings.TrimSpace(params.InternalBaseURL), Valid: strings.TrimSpace(params.InternalBaseURL) != ""},
		Config:          cfg,
	})
	if err != nil {
		return "", fmt.Errorf("create sandbox: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "create", ResourceType: "sandbox",
		ResourceID: item.ID.String(), ResourceName: item.Name,
		Summary: "created sandbox via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"created": true, "sandbox": sandboxSummary(item)})
}

func actionUpdateSandbox(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID              string          `json:"id"`
		Name            string          `json:"name"`
		NewName         string          `json:"new_name"`
		RuntimeLanguage string          `json:"runtime_language"`
		Status          string          `json:"status"`
		MCPServerID     *string         `json:"mcp_server_id"`
		InternalBaseURL *string         `json:"internal_base_url"`
		Config          json.RawMessage `json:"config"`
		Confirm         bool            `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "sandboxes.update"); err != nil {
		return "", err
	}
	existing, err := resolveSandbox(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	newName := existing.Name
	if n := strings.TrimSpace(params.NewName); n != "" {
		newName = n
	}
	runtime := existing.RuntimeLanguage
	if r := strings.TrimSpace(params.RuntimeLanguage); r != "" {
		runtime = r
	}
	status := existing.Status
	if s := strings.TrimSpace(params.Status); s != "" {
		status = s
	}
	cfg := existing.Config
	if len(params.Config) > 0 && string(params.Config) != "null" {
		cfg = params.Config
	}
	mcpID := existing.MCPServerID
	if params.MCPServerID != nil {
		raw := strings.TrimSpace(*params.MCPServerID)
		if raw == "" {
			mcpID = uuid.NullUUID{}
		} else {
			id, perr := uuid.Parse(raw)
			if perr != nil {
				return "", fmt.Errorf("invalid mcp_server_id")
			}
			mcpID = uuid.NullUUID{UUID: id, Valid: true}
		}
	}
	internalURL := existing.InternalBaseURL
	if params.InternalBaseURL != nil {
		v := strings.TrimSpace(*params.InternalBaseURL)
		internalURL = pgtype.Text{String: v, Valid: v != ""}
	}
	item, err := queries.UpdateSandbox(ctx, db.UpdateSandboxParams{
		ID: existing.ID, Name: newName, RuntimeLanguage: runtime, Status: status,
		MCPServerID: mcpID, InternalBaseURL: internalURL, Config: cfg,
	})
	if err != nil {
		return "", fmt.Errorf("update sandbox: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "sandbox",
		ResourceID: item.ID.String(), ResourceName: item.Name,
		Summary: "updated sandbox via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"updated": true, "sandbox": sandboxSummary(item)})
}

func actionDeleteSandbox(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "sandboxes.delete"); err != nil {
		return "", err
	}
	sandbox, err := resolveSandbox(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	op := operator.Default()
	if op.Enabled() {
		cfg := parseSandboxDeployConfig(sandbox)
		if strings.TrimSpace(cfg.K8sName) != "" {
			if uerr := op.Undeploy(ctx, cfg.K8sName); uerr != nil {
				return "", fmt.Errorf("undeploy k8s sandbox: %w", uerr)
			}
		}
	}
	if err := queries.DeleteSandbox(ctx, sandbox.ID); err != nil {
		return "", fmt.Errorf("delete sandbox: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "delete", ResourceType: "sandbox",
		ResourceID: sandbox.ID.String(), ResourceName: sandbox.Name,
		Summary: "deleted sandbox via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"deleted": true, "id": sandbox.ID.String(), "name": sandbox.Name})
}

func actionPublishSandbox(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "sandboxes.publish"); err != nil {
		return "", err
	}
	sandbox, err := resolveSandbox(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	snapshot, err := buildPlatformSandboxSnapshot(ctx, queries, sandbox)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return "", err
	}
	updated, err := queries.PublishSandbox(ctx, db.PublishSandboxParams{
		ID: sandbox.ID, PublishedSnapshot: raw,
	})
	if err != nil {
		return "", fmt.Errorf("publish sandbox: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "publish", ResourceType: "sandbox",
		ResourceID: updated.ID.String(), ResourceName: updated.Name,
		Summary: "published sandbox snapshot via platform assistant",
	})
	return encodeJSON(map[string]interface{}{
		"published": true, "sandbox": sandboxSummary(updated), "commandCount": len(snapshot.Commands),
	})
}

func actionDeploySandbox(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "sandboxes.deploy"); err != nil {
		return "", err
	}
	op := operator.Default()
	if !op.Enabled() {
		return "", fmt.Errorf("sandbox operator disabled (GRATIA_SANDBOX_OPERATOR=k8s)")
	}
	sandbox, err := resolveSandbox(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	if len(sandbox.PublishedSnapshot) == 0 {
		snapshot, snapErr := buildPlatformSandboxSnapshot(ctx, queries, sandbox)
		if snapErr != nil {
			return "", snapErr
		}
		raw, mErr := json.Marshal(snapshot)
		if mErr != nil {
			return "", mErr
		}
		sandbox, err = queries.PublishSandbox(ctx, db.PublishSandboxParams{ID: sandbox.ID, PublishedSnapshot: raw})
		if err != nil {
			return "", fmt.Errorf("auto-publish before deploy: %w", err)
		}
	}
	cfg := parseSandboxDeployConfig(sandbox)
	seed := sandbox.PublishedSnapshot
	if len(seed) == 0 {
		seed = []byte(`{"name":"","runtime_language":"python","commands":[]}`)
	}
	_, _ = queries.UpdateSandbox(ctx, db.UpdateSandboxParams{
		ID: sandbox.ID, Name: sandbox.Name, RuntimeLanguage: sandbox.RuntimeLanguage,
		Status: "deploying", MCPServerID: sandbox.MCPServerID,
		InternalBaseURL: sandbox.InternalBaseURL, Config: sandbox.Config,
	})
	publishKey := strings.TrimSpace(os.Getenv("GRATIA_MCP_PUBLISH_KEY"))
	if publishKey == "" {
		publishKey = strings.TrimSpace(os.Getenv("GRATIA_MCP_INTERNAL_KEY"))
	}
	if publishKey == "" {
		return "", fmt.Errorf("mcp publish key not configured")
	}
	secretName := strings.TrimSpace(os.Getenv("GRATIA_MCP_PUBLISH_SECRET_NAME"))
	secretKey := strings.TrimSpace(os.Getenv("GRATIA_MCP_PUBLISH_SECRET_KEY"))
	if secretKey == "" {
		secretKey = "GRATIA_MCP_PUBLISH_KEY"
	}
	apiBase := strings.TrimRight(strings.TrimSpace(os.Getenv("GRATIA_API_INTERNAL_BASE_URL")), "/")
	if apiBase == "" {
		apiBase = "http://gratiamesh-dev-api.gratiamesh.svc.cluster.local:8080"
	}
	result, err := op.Deploy(ctx, operator.DeployInput{
		SandboxName:          sandbox.Name,
		RuntimeLanguage:      sandbox.RuntimeLanguage,
		K8sName:              cfg.K8sName,
		Replicas:             cfg.Replicas,
		Image:                cfg.Image,
		CPURequest:           cfg.CPURequest,
		MemoryRequest:        cfg.MemoryRequest,
		CPULimit:             cfg.CPULimit,
		MemoryLimit:          cfg.MemoryLimit,
		SnapshotURL:          apiBase + "/api/v1/sandboxes/by-name/" + sandbox.Name + "/published",
		PublishKey:           publishKey,
		PublishKeySecretName: secretName,
		PublishKeySecretKey:  secretKey,
		SnapshotTTLSec:       cfg.SnapshotTTLSec,
		SeedJSON:             seed,
		NetworkPolicy:        cfg.NetworkPolicy,
		AllowEgressHTTPS:     cfg.AllowEgressHTTPS,
	})
	if err != nil {
		_, _ = queries.UpdateSandbox(ctx, db.UpdateSandboxParams{
			ID: sandbox.ID, Name: sandbox.Name, RuntimeLanguage: sandbox.RuntimeLanguage,
			Status: "failed", MCPServerID: sandbox.MCPServerID,
			InternalBaseURL: sandbox.InternalBaseURL, Config: sandbox.Config,
		})
		return "", err
	}
	internalURL := pgtype.Text{String: result.InternalMCPURL, Valid: true}
	updated, err := queries.UpdateSandbox(ctx, db.UpdateSandboxParams{
		ID: sandbox.ID, Name: sandbox.Name, RuntimeLanguage: sandbox.RuntimeLanguage,
		Status: "running", MCPServerID: sandbox.MCPServerID,
		InternalBaseURL: internalURL, Config: sandbox.Config,
	})
	if err != nil {
		return "", err
	}
	if sandbox.MCPServerID.Valid {
		if mcp, merr := queries.GetMCPServerByID(ctx, sandbox.MCPServerID.UUID); merr == nil {
			_, _ = queries.UpdateMCPServer(ctx, db.UpdateMCPServerParams{
				ID: mcp.ID, Name: mcp.Name, URL: result.InternalMCPURL, Enabled: mcp.Enabled, Config: mcp.Config,
			})
		}
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "deploy", ResourceType: "sandbox",
		ResourceID: updated.ID.String(), ResourceName: updated.Name,
		Summary: "deployed sandbox via platform assistant",
	})
	return encodeJSON(map[string]interface{}{
		"deployed": true, "sandbox": sandboxSummary(updated),
		"internalMcpUrl": result.InternalMCPURL, "k8sName": cfg.K8sName,
	})
}

func actionStopSandbox(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "sandboxes.stop"); err != nil {
		return "", err
	}
	op := operator.Default()
	if !op.Enabled() {
		return "", fmt.Errorf("sandbox operator disabled")
	}
	sandbox, err := resolveSandbox(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	cfg := parseSandboxDeployConfig(sandbox)
	if err := op.Stop(ctx, cfg.K8sName); err != nil {
		return "", err
	}
	updated, err := queries.UpdateSandbox(ctx, db.UpdateSandboxParams{
		ID: sandbox.ID, Name: sandbox.Name, RuntimeLanguage: sandbox.RuntimeLanguage,
		Status: "stopped", MCPServerID: sandbox.MCPServerID,
		InternalBaseURL: sandbox.InternalBaseURL, Config: sandbox.Config,
	})
	if err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "stop", ResourceType: "sandbox",
		ResourceID: updated.ID.String(), ResourceName: updated.Name,
		Summary: "stopped sandbox via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"stopped": true, "sandbox": sandboxSummary(updated)})
}

func actionRestartSandbox(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "sandboxes.restart"); err != nil {
		return "", err
	}
	op := operator.Default()
	if !op.Enabled() {
		return "", fmt.Errorf("sandbox operator disabled")
	}
	sandbox, err := resolveSandbox(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	cfg := parseSandboxDeployConfig(sandbox)
	if err := op.Restart(ctx, cfg.K8sName); err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "restart", ResourceType: "sandbox",
		ResourceID: sandbox.ID.String(), ResourceName: sandbox.Name,
		Summary: "restarted sandbox via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"restarted": true, "sandbox": sandboxSummary(sandbox)})
}

func actionListSandboxCommands(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	sandbox, err := resolveSandbox(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	cmds, err := queries.ListSandboxCommands(ctx, sandbox.ID)
	if err != nil {
		return "", err
	}
	items := make([]map[string]interface{}, 0, len(cmds))
	for _, c := range cmds {
		item := map[string]interface{}{
			"id": c.ID.String(), "name": c.Name, "enabled": c.Enabled,
			"executionTimeoutSec": c.ExecutionTimeoutSec,
		}
		if c.Description.Valid {
			item["description"] = c.Description.String
		}
		if c.SourceLanguage != "" {
			item["sourceLanguage"] = c.SourceLanguage
		}
		items = append(items, item)
	}
	return encodeJSON(map[string]interface{}{
		"sandboxId": sandbox.ID.String(), "sandboxName": sandbox.Name,
		"count": len(items), "commands": items,
	})
}

func resolveSandbox(ctx context.Context, queries *db.Queries, idStr, name string) (db.GratiaSandbox, error) {
	if strings.TrimSpace(idStr) != "" {
		id, err := uuid.Parse(strings.TrimSpace(idStr))
		if err != nil {
			return db.GratiaSandbox{}, fmt.Errorf("invalid id")
		}
		s, err := queries.GetSandboxByID(ctx, id)
		if err != nil {
			return db.GratiaSandbox{}, fmt.Errorf("sandbox not found")
		}
		return s, nil
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return db.GratiaSandbox{}, fmt.Errorf("provide id or name")
	}
	s, err := queries.GetSandboxByName(ctx, name)
	if err != nil {
		return db.GratiaSandbox{}, fmt.Errorf("sandbox not found")
	}
	return s, nil
}

func parseSandboxDeployConfig(sandbox db.GratiaSandbox) operator.DeployConfig {
	internalURL := ""
	if sandbox.InternalBaseURL.Valid {
		internalURL = sandbox.InternalBaseURL.String
	}
	return operator.ParseDeployConfig(sandbox.Config, sandbox.Name, internalURL, sandbox.RuntimeLanguage)
}

type platformSandboxSnapshot struct {
	Name            string                       `json:"name"`
	RuntimeLanguage string                       `json:"runtime_language"`
	Commands        []platformSandboxCmdSnapshot `json:"commands"`
}

type platformSandboxCmdSnapshot struct {
	Name                string          `json:"name"`
	Description         string          `json:"description,omitempty"`
	InputSchema         json.RawMessage `json:"input_schema"`
	SourceCode          string          `json:"source_code"`
	ExecutionTimeoutSec int             `json:"execution_timeout_sec"`
}

func buildPlatformSandboxSnapshot(ctx context.Context, q *db.Queries, sandbox db.GratiaSandbox) (platformSandboxSnapshot, error) {
	commands, err := q.ListEnabledSandboxCommands(ctx, sandbox.ID)
	if err != nil {
		return platformSandboxSnapshot{}, err
	}
	out := platformSandboxSnapshot{
		Name: sandbox.Name, RuntimeLanguage: sandbox.RuntimeLanguage,
		Commands: make([]platformSandboxCmdSnapshot, 0, len(commands)),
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
		timeout := int(cmd.ExecutionTimeoutSec)
		if timeout <= 0 {
			timeout = 30
		}
		if timeout > 120 {
			timeout = 120
		}
		out.Commands = append(out.Commands, platformSandboxCmdSnapshot{
			Name: cmd.Name, Description: desc, InputSchema: schema,
			SourceCode: cmd.SourceCode, ExecutionTimeoutSec: timeout,
		})
	}
	return out, nil
}

func sandboxSummary(s db.GratiaSandbox) map[string]interface{} {
	out := map[string]interface{}{
		"id": s.ID.String(), "name": s.Name,
		"runtimeLanguage": s.RuntimeLanguage, "status": s.Status,
		"published": len(s.PublishedSnapshot) > 0,
	}
	if s.InternalBaseURL.Valid {
		out["internalBaseUrl"] = s.InternalBaseURL.String
	}
	if s.MCPServerID.Valid {
		out["mcpServerId"] = s.MCPServerID.UUID.String()
	}
	if s.UpdatedAt.Valid {
		out["updatedAt"] = s.UpdatedAt.Time.UTC().Format(timeRFC3339)
	}
	return out
}
