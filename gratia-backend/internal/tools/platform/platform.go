// Package platform implements in-process GratiaMesh ops tools (tool_type=platform).
// Tools are catalog rows assigned via agent_tools; handlers live in a registry keyed by config.action.
package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"gratia/internal/agents"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/rbac"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	defaultListLimit = 30
	maxListLimit     = 50
)

type platformActionPermissionKey struct{}

func withPlatformActionPermission(ctx context.Context, permission string) context.Context {
	return context.WithValue(ctx, platformActionPermissionKey{}, permission)
}

func permissionForNestedAdminCheck(ctx context.Context) string {
	if permission, ok := ctx.Value(platformActionPermissionKey{}).(string); ok && permission != "" {
		return permission
	}
	return rbac.PermUIAdminAccess
}

// Config is stored in gratia.tools.config for tool_type=platform.
type Config struct {
	Action      string                 `json:"action"`
	InputSchema map[string]interface{} `json:"input_schema"`
}

type actionFunc func(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error)

var registry = map[string]actionFunc{}

func register(action string, fn actionFunc) {
	registry[action] = fn
}

// HasAction reports whether a platform action is registered.
func HasAction(action string) bool {
	_, ok := registry[strings.TrimSpace(action)]
	return ok
}

// KnownActions returns registered platform action names (sorted).
func KnownActions() []string {
	out := make([]string, 0, len(registry))
	for k := range registry {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// actionRequiredPerm maps platform actions to the HTTP-equivalent permission.
// Empty means the action has no policy and must be denied.
func actionRequiredPerm(action string) string {
	switch {
	case action == "platform.actions":
		return "platform_assistant.use"
	case strings.HasPrefix(action, "catalog.dp."):
		return "chat.execute"
	case action == "system.health":
		return "metrics.view"
	case action == "sessions.compact" || strings.HasPrefix(action, "quotas."):
		// No dedicated chat-session/quota management permission exists yet.
		// Use an existing write-level permission rather than shell access.
		return "users.manage"
	case strings.HasPrefix(action, "storage."):
		return "knowledge.read"
	case action == "sandboxes.commands" || action == "sandboxes.commands.get" || action == "sandboxes.runtime_stats":
		return "sandboxes.read"
	case action == "sandboxes.commands.test":
		return "sandboxes.invoke"
	case action == "sandboxes.logs":
		return "sandboxes.logs"
	case action == "sandboxes.stop" || action == "sandboxes.restart":
		return "sandboxes.runtime"
	case action == "sandboxes.publish":
		return "sandboxes.publish"
	case strings.HasPrefix(action, "sandboxes.commands."):
		return "sandboxes.commands"
	case strings.HasPrefix(action, "agents."):
		switch action {
		case "agents.create":
			return "agents.create"
		case "agents.delete":
			return "agents.delete"
		}
		if strings.Contains(action, "list") || strings.HasSuffix(action, ".get") {
			return "agents.read"
		}
		return "agents.update"
	case strings.HasPrefix(action, "knowledge."):
		if action == "knowledge.list" || action == "knowledge.get" || action == "knowledge.documents" {
			return "knowledge.read"
		}
		if action == "knowledge.reindex" {
			return "knowledge.reindex"
		}
		if action == "knowledge.sync" {
			return "knowledge.sync"
		}
		if action == "knowledge.create" {
			return "knowledge.create"
		}
		if action == "knowledge.delete" {
			return "knowledge.delete"
		}
		if action == "knowledge.di.run" {
			return "knowledge.discovery_scan"
		}
		return "knowledge.update"
	case strings.HasPrefix(action, "llms.providers."):
		return "providers.manage"
	case strings.HasPrefix(action, "llms."):
		switch action {
		case "llms.create":
			return "llms.create"
		case "llms.delete":
			return "llms.delete"
		}
		if strings.Contains(action, "list") || strings.HasSuffix(action, ".get") || action == "llms.catalog" || action == "llms.analyze" || action == "llms.recommendations" || action == "llms.sync_status" {
			return "llms.read"
		}
		return "llms.update"
	case action == "datasources.create":
		return "datasources.create"
	case action == "datasources.delete":
		return "datasources.delete"
	case strings.HasPrefix(action, "datasources."):
		if action == "datasources.list" || action == "datasources.get" {
			return "datasources.read"
		}
		if action == "datasources.probe" {
			return "datasources.probe"
		}
		return "datasources.update"
	case action == "data_retrievers.create":
		return "data_retrievers.create"
	case action == "data_retrievers.delete":
		return "data_retrievers.delete"
	case action == "data_retrievers.sync":
		return "data_retrievers.sync"
	case strings.HasPrefix(action, "data_retrievers."):
		if action == "data_retrievers.list" || action == "data_retrievers.get" {
			return "data_retrievers.read"
		}
		return "data_retrievers.update"
	case action == "tools.create" || action == "tool_groups.create":
		return "tools.create"
	case action == "tools.delete" || action == "tool_groups.delete":
		return "tools.delete"
	case action == "tools.discover":
		return "tools.read"
	case action == "tools.http.get" || action == "tools.http.update":
		return "tools.http_expose"
	case strings.HasPrefix(action, "tools.") || strings.HasPrefix(action, "tool_groups.") || strings.HasPrefix(action, "tags."):
		if strings.Contains(action, "list") || strings.HasSuffix(action, ".get") {
			return "tools.read"
		}
		return "tools.update"
	case action == "mcp.create":
		return "tools.create"
	case action == "mcp.delete":
		return "tools.delete"
	case strings.HasPrefix(action, "mcp."):
		if action == "mcp.list" || action == "mcp.get" {
			return "tools.read"
		}
		return "tools.update"
	case strings.HasPrefix(action, "sandboxes."):
		switch action {
		case "sandboxes.create":
			return "sandboxes.create"
		case "sandboxes.delete":
			return "sandboxes.delete"
		case "sandboxes.runtime_stats":
			return "sandboxes.runtime"
		case "sandboxes.runtime.test":
			return "sandboxes.invoke"
		case "sandboxes.runtime.get":
			return "sandboxes.read"
		case "sandboxes.runtime.set":
			return "sandboxes.update"
		}
		if strings.Contains(action, "list") || strings.HasSuffix(action, ".get") || action == "sandboxes.logs" {
			return "sandboxes.read"
		}
		if strings.Contains(action, "deploy") || strings.Contains(action, "publish") || strings.Contains(action, "stop") || strings.Contains(action, "restart") {
			return "sandboxes.deploy"
		}
		return "sandboxes.update"
	case strings.HasPrefix(action, "users."):
		if action == "users.list" || action == "users.get" {
			return "users.read"
		}
		return "users.manage"
	case strings.HasPrefix(action, "secrets."):
		switch action {
		case "secrets.list", "secrets.get":
			return "secrets.read"
		case "secrets.bind", "secrets.unbind":
			return "secrets.own"
		default:
			return "secrets.manage"
		}
	case strings.HasPrefix(action, "jobs."):
		if action == "jobs.list" {
			return "jobs.read"
		}
		return "jobs.manage"
	case strings.HasPrefix(action, "webhooks."):
		if strings.Contains(action, "list") || strings.HasSuffix(action, ".get") || action == "webhooks.summary" || action == "webhooks.events.list" {
			return "webhooks.read"
		}
		return "webhooks.manage"
	case strings.HasPrefix(action, "eval."):
		if strings.Contains(action, "list") || strings.HasSuffix(action, ".get") || action == "eval.datasets.analyze" || action == "eval.runs.compare" {
			return rbac.PermEvalRead
		}
		return rbac.PermEvalManage
	case strings.HasPrefix(action, "glossary."):
		if action == "glossary.list" || action == "glossary.get" {
			return "knowledge.read"
		}
		return "knowledge.findings_manage"
	case strings.HasPrefix(action, "data_products."):
		switch action {
		case "data_products.list", "data_products.get", "data_products.pii.get", "data_products.rls.get":
			return "knowledge.read"
		case "data_products.pii.set", "data_products.rls.set":
			return "knowledge.update"
		case "data_products.certify", "data_products.reject", "data_products.create":
			return "knowledge.findings_manage"
		case "data_products.records.list":
			return "data_products.records_read"
		default:
			return "data_products.records_write"
		}
	case strings.HasPrefix(action, "settings."):
		if action == "settings.get" {
			return "settings.read"
		}
		return "settings.manage"
	case strings.HasPrefix(action, "alerts."):
		if action == "alerts.status" || action == "alerts.rules.list" ||
			action == "alerts.firings.list" || action == "alerts.firings.get" {
			return "settings.read"
		}
		return "settings.manage"
	case action == "audit.search" || strings.HasPrefix(action, "tool_invocations."):
		return rbac.PermAuditRead
	case strings.HasPrefix(action, "usage.") || strings.HasPrefix(action, "dashboard.") || strings.HasPrefix(action, "metrics."):
		return "metrics.view"
	default:
		return ""
	}
}

func authorizePlatformAction(ctx context.Context, queries *db.Queries, action string) error {
	// Sandbox-runtime allowlist is the authz gate (sb_*); skip user RBAC.
	if _, ok := auth.SandboxIDFromContext(ctx); ok {
		return nil
	}
	permission := actionRequiredPerm(action)
	if permission == "" {
		return fmt.Errorf("platform action %q has no permission policy", action)
	}
	return requirePerm(ctx, queries, permission)
}

// KnownActionsForUser returns actions the caller may invoke given effective permissions.
func KnownActionsForUser(ctx context.Context, queries *db.Queries) ([]string, error) {
	uid, err := auth.CurrentUserID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(uid)
	if err != nil {
		return nil, err
	}
	svc := rbac.Shared(queries)
	perms, err := svc.ListEffective(ctx, id)
	if err != nil {
		return nil, err
	}
	set := make(map[string]struct{}, len(perms))
	for _, p := range perms {
		set[p] = struct{}{}
	}
	out := make([]string, 0, len(registry))
	for action := range registry {
		need := actionRequiredPerm(action)
		if need == "" {
			continue
		}
		if _, ok := set[need]; ok {
			out = append(out, action)
		}
	}
	sort.Strings(out)
	return out, nil
}

// PlatformTool builds an agents.Tool from a catalog row (tool_type must be platform).
func PlatformTool(_ context.Context, queries *db.Queries, row db.GratiaTool) (agents.Tool, error) {
	cfg, err := parseConfig(row.Config)
	if err != nil {
		return agents.Tool{}, err
	}
	fn, ok := registry[cfg.Action]
	if !ok {
		return agents.Tool{}, fmt.Errorf("tool %s: unknown platform action %q", row.Name, cfg.Action)
	}

	schema := cfg.InputSchema
	if schema == nil {
		schema = map[string]interface{}{"type": "object", "properties": map[string]interface{}{}}
	}
	description := strings.TrimSpace(row.Description.String)
	if description == "" {
		description = "GratiaMesh platform tool: " + cfg.Action
	}

	toolID := row.ID
	toolName := row.Name
	toolType := row.ToolType
	action := cfg.Action

	return agents.Tool{
		Name:        row.Name,
		Description: description,
		Parameters:  schema,
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			if err := authorizePlatformAction(ctx, queries, action); err != nil {
				return "", err
			}
			ctx = withPlatformActionPermission(ctx, actionRequiredPerm(action))
			ctx = agents.WithToolExecMeta(ctx, agents.ToolExecMeta{
				Backend:  "platform",
				ToolType: toolType,
			})
			ctx = agents.WithToolInvocationTool(ctx, toolID, toolName)
			start := time.Now()
			out, err := fn(ctx, queries, args)
			recordPlatformInvocation(ctx, queries, toolID, toolName, toolType, args, out, time.Since(start), err)
			if err != nil {
				return "", fmt.Errorf("%s: %w", action, err)
			}
			return out, nil
		},
	}, nil
}

// recordPlatformInvocation mirrors MCP audit into tool_invocations (Operate UI / gm_list_tool_invocations).
func recordPlatformInvocation(
	ctx context.Context,
	queries *db.Queries,
	toolID uuid.UUID,
	toolName, toolType string,
	args json.RawMessage,
	result string,
	latency time.Duration,
	callErr error,
) {
	if queries == nil {
		return
	}
	scope, _ := agents.ToolInvocationScopeFromContext(ctx)
	ok := callErr == nil
	errCode := pgtype.Text{}
	errMsg := pgtype.Text{}
	if callErr != nil {
		msg := callErr.Error()
		if len(msg) > 500 {
			msg = msg[:500]
		}
		errCode = pgtype.Text{String: "platform_error", Valid: true}
		errMsg = pgtype.Text{String: msg, Valid: true}
	}
	argsHash := ""
	if len(args) > 0 {
		sum := sha256.Sum256(args)
		argsHash = hex.EncodeToString(sum[:])
	}
	argsJSON := []byte(nil)
	if len(args) > 0 && len(args) <= 8192 {
		argsJSON = args
	}
	resultStored := pgtype.Text{}
	if r := strings.TrimSpace(result); r != "" {
		if len(r) > 16384 {
			r = r[:16384]
		}
		resultStored = pgtype.Text{String: r, Valid: true}
	}
	ms := int32(latency.Milliseconds())
	if ms < 0 {
		ms = 0
	}
	_, err := queries.InsertToolInvocation(ctx, db.InsertToolInvocationParams{
		RequestID:    pgtype.Text{String: scope.RequestID, Valid: scope.RequestID != ""},
		AgentID:      nullUUID(scope.AgentID),
		RunID:        nullUUID(scope.RunID),
		SessionID:    nullUUID(scope.SessionID),
		ToolID:       nullUUID(toolID),
		ToolName:     toolName,
		ToolType:     toolType,
		ArgsHash:     pgtype.Text{String: argsHash, Valid: argsHash != ""},
		ArgsJSON:     argsJSON,
		ResultText:   resultStored,
		LatencyMs:    ms,
		Ok:           ok,
		ErrorCode:    errCode,
		ErrorMessage: errMsg,
	})
	if err != nil {
		log.Printf("[tools/platform] event=audit_fail tool=%q err=%v", toolName, err)
	}
}

func nullUUID(id uuid.UUID) uuid.NullUUID {
	if id == uuid.Nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: id, Valid: true}
}

func parseConfig(raw []byte) (Config, error) {
	cfg := Config{}
	if len(raw) == 0 {
		return cfg, fmt.Errorf("empty config")
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("decode platform config: %w", err)
	}
	cfg.Action = strings.TrimSpace(cfg.Action)
	if cfg.Action == "" {
		return cfg, fmt.Errorf("missing action")
	}
	return cfg, nil
}

func encodeJSON(v interface{}) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func clampLimit(n int) int32 {
	if n <= 0 {
		return defaultListLimit
	}
	if n > maxListLimit {
		return maxListLimit
	}
	return int32(n)
}

func emptyArgs(args json.RawMessage) json.RawMessage {
	if len(args) == 0 || string(args) == "null" {
		return []byte("{}")
	}
	return args
}
