// Package platform implements in-process GratiaMesh ops tools (tool_type=platform).
// Tools are catalog rows assigned via agent_tools; handlers live in a registry keyed by config.action.
package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"gratia/internal/agents"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/rbac"

	"github.com/google/uuid"
)

const (
	defaultListLimit = 30
	maxListLimit     = 50
)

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
// Empty / missing → require ui.admin_access (legacy requireAdmin).
func actionRequiredPerm(action string) string {
	switch {
	case strings.HasPrefix(action, "agents."):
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
		return "knowledge.update"
	case strings.HasPrefix(action, "llms."):
		if strings.Contains(action, "list") || strings.HasSuffix(action, ".get") || action == "llms.catalog" || action == "llms.analyze" || action == "llms.recommendations" || action == "llms.sync_status" {
			return "llms.read"
		}
		return "llms.update"
	case strings.HasPrefix(action, "tools.") || strings.HasPrefix(action, "tool_groups.") || strings.HasPrefix(action, "tags."):
		if strings.Contains(action, "list") || strings.HasSuffix(action, ".get") {
			return "tools.read"
		}
		return "tools.update"
	case strings.HasPrefix(action, "sandboxes."):
		if strings.Contains(action, "list") || strings.HasSuffix(action, ".get") || action == "sandboxes.logs" || action == "sandboxes.commands" {
			return "sandboxes.read"
		}
		if strings.Contains(action, "deploy") || strings.Contains(action, "publish") || strings.Contains(action, "stop") || strings.Contains(action, "restart") {
			return "sandboxes.deploy"
		}
		return "sandboxes.update"
	case strings.HasPrefix(action, "datasources."):
		if action == "datasources.list" || action == "datasources.get" {
			return "datasources.read"
		}
		if action == "datasources.probe" {
			return "datasources.probe"
		}
		return "datasources.update"
	case strings.HasPrefix(action, "users."):
		if action == "users.list" || action == "users.get" {
			return "users.read"
		}
		return "users.manage"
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
	case strings.HasPrefix(action, "mcp."):
		if action == "mcp.list" || action == "mcp.get" {
			return "tools.read"
		}
		return "tools.update"
	case action == "audit.search" || strings.HasPrefix(action, "tool_invocations.") || strings.HasPrefix(action, "usage.") || strings.HasPrefix(action, "dashboard.") || strings.HasPrefix(action, "metrics."):
		if action == "audit.search" {
			return rbac.PermAuditRead
		}
		return "metrics.view"
	case action == "system.health" || action == "platform.actions" || action == "sessions.compact" || strings.HasPrefix(action, "storage.") || strings.HasPrefix(action, "quotas."):
		return rbac.PermUIAdminAccess
	default:
		return rbac.PermUIAdminAccess
	}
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
	svc := rbac.New(queries)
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
			ctx = agents.WithToolExecMeta(ctx, agents.ToolExecMeta{
				Backend:  "platform",
				ToolType: toolType,
			})
			ctx = agents.WithToolInvocationTool(ctx, toolID, toolName)
			out, err := fn(ctx, queries, args)
			if err != nil {
				return "", fmt.Errorf("%s: %w", action, err)
			}
			return out, nil
		},
	}, nil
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
