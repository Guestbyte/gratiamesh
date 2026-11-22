package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/sandbox/sbconfig"

	"github.com/google/uuid"
)

func init() {
	register("sandboxes.runtime.get", actionGetSandboxRuntime)
	register("sandboxes.runtime.set", actionSetSandboxRuntime)
	register("sandboxes.runtime.test", actionTestSandboxRuntime)
}

func actionGetSandboxRuntime(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	sb, err := resolveSandboxArg(ctx, queries, args)
	if err != nil {
		return "", err
	}
	allow := sbconfig.ParseAllowlist(sb.Config)
	b, err := json.Marshal(map[string]any{
		"sandbox_id":         sb.ID,
		"name":               sb.Name,
		"allowlist":          allow,
		"helpers_enabled":    !allow.Empty(),
		"has_runtime_key":    sb.RuntimeKeyHash.Valid && sb.RuntimeKeyHash.String != "",
		"runtime_key_prefix": sb.RuntimeKeyPrefix.String,
		"max_depth":          sbconfig.DefaultMaxDepth,
	})
	return string(b), err
}

func actionSetSandboxRuntime(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string   `json:"id"`
		Name    string   `json:"name"`
		Agents  []string `json:"agents"`
		Tools   []string `json:"tools"`
		LLMs    []string `json:"llms"`
		Confirm bool     `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "sandboxes.runtime.set"); err != nil {
		return "", err
	}
	sb, err := resolveSandboxByIDOrName(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	cfg, err := sbconfig.MergeIntoConfig(sb.Config, sbconfig.Allowlist{
		Agents: params.Agents, Tools: params.Tools, LLMs: params.LLMs,
	})
	if err != nil {
		return "", err
	}
	updated, err := queries.UpdateSandbox(ctx, db.UpdateSandboxParams{
		ID: sb.ID, Name: sb.Name, RuntimeLanguage: sb.RuntimeLanguage,
		Status: sb.Status, MCPServerID: sb.MCPServerID,
		InternalBaseURL: sb.InternalBaseURL, Config: cfg,
	})
	if err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "sandbox.runtime.allowlist", ResourceType: "sandbox",
		ResourceID: updated.ID.String(), ResourceName: updated.Name,
		Summary: "sandbox runtime allowlist updated via platform assistant",
	})
	b, err := json.Marshal(map[string]any{"ok": true, "sandbox_id": updated.ID, "allowlist": sbconfig.ParseAllowlist(updated.Config)})
	return string(b), err
}

func actionTestSandboxRuntime(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Kind     string `json:"kind"`
		Resource string `json:"resource"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	sb, err := resolveSandboxByIDOrName(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	allow := sbconfig.ParseAllowlist(sb.Config)
	kind := strings.ToLower(strings.TrimSpace(params.Kind))
	resource := strings.TrimSpace(params.Resource)
	if resource == "" {
		return "", fmt.Errorf("resource is required")
	}
	ok := false
	switch kind {
	case "agent":
		ok = allow.AllowsAgent(resource)
	case "tool":
		ok = allow.AllowsTool(resource)
	case "model":
		ok = allow.AllowsLLM(resource)
	default:
		return "", fmt.Errorf("kind must be agent|tool|model")
	}
	// ponytail: full invoke via HTTP API / CLI (agentrun↔platform import cycle).
	b, err := json.Marshal(map[string]any{
		"ok": ok, "kind": kind, "resource": resource,
		"allowlisted": ok, "helpers_enabled": !allow.Empty(),
		"hint": "execute via POST /api/v1/sandboxes/{id}/runtime/test or `gratiamesh sandbox runtime test`",
	})
	return string(b), err
}

func resolveSandboxArg(ctx context.Context, queries *db.Queries, args json.RawMessage) (db.GratiaSandbox, error) {
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	return resolveSandboxByIDOrName(ctx, queries, params.ID, params.Name)
}

func resolveSandboxByIDOrName(ctx context.Context, queries *db.Queries, id, name string) (db.GratiaSandbox, error) {
	if strings.TrimSpace(id) != "" {
		uid, err := uuid.Parse(strings.TrimSpace(id))
		if err != nil {
			return db.GratiaSandbox{}, fmt.Errorf("invalid id")
		}
		return queries.GetSandboxByID(ctx, uid)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return db.GratiaSandbox{}, fmt.Errorf("id or name is required")
	}
	return queries.GetSandboxByName(ctx, name)
}
