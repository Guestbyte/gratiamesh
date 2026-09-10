package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"

	"github.com/google/uuid"
)

func init() {
	register("mcp.get", actionGetMCP)
	register("mcp.create", actionCreateMCP)
	register("mcp.update", actionUpdateMCP)
	register("mcp.delete", actionDeleteMCP)
}

func actionGetMCP(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	srv, err := resolveMCP(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	return encodeJSON(mcpSummary(srv, true))
}

func actionCreateMCP(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		Name         string          `json:"name"`
		URL          string          `json:"url"`
		Enabled      *bool           `json:"enabled"`
		Config       json.RawMessage `json:"config"`
		AllowedTools *[]string       `json:"allowed_tools"`
		Confirm      bool            `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "mcp.create"); err != nil {
		return "", err
	}
	name := strings.TrimSpace(params.Name)
	url := strings.TrimSpace(params.URL)
	if name == "" || url == "" {
		return "", fmt.Errorf("name and url are required")
	}
	enabled := true
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	cfg := mergeMCPConfig(params.Config, params.AllowedTools)
	srv, err := queries.CreateMCPServer(ctx, db.CreateMCPServerParams{
		Name: name, URL: url, Enabled: enabled, Config: cfg,
	})
	if err != nil {
		return "", fmt.Errorf("create mcp server: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "create", ResourceType: "mcp_server",
		ResourceID: srv.ID.String(), ResourceName: srv.Name,
		Summary: "created MCP server via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"created": true, "mcpServer": mcpSummary(srv, true)})
}

func actionUpdateMCP(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID           string          `json:"id"`
		Name         string          `json:"name"`
		NewName      string          `json:"new_name"`
		URL          string          `json:"url"`
		Enabled      *bool           `json:"enabled"`
		Config       json.RawMessage `json:"config"`
		AllowedTools *[]string       `json:"allowed_tools"`
		Confirm      bool            `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "mcp.update"); err != nil {
		return "", err
	}
	existing, err := resolveMCP(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	newName := existing.Name
	if n := strings.TrimSpace(params.NewName); n != "" {
		newName = n
	}
	url := existing.URL
	if u := strings.TrimSpace(params.URL); u != "" {
		url = u
	}
	enabled := existing.Enabled
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	cfg := existing.Config
	if (len(params.Config) > 0 && string(params.Config) != "null") || params.AllowedTools != nil {
		base := params.Config
		if len(base) == 0 || string(base) == "null" {
			base = existing.Config
		}
		cfg = mergeMCPConfig(base, params.AllowedTools)
	}
	srv, err := queries.UpdateMCPServer(ctx, db.UpdateMCPServerParams{
		ID: existing.ID, Name: newName, URL: url, Enabled: enabled, Config: cfg,
	})
	if err != nil {
		return "", fmt.Errorf("update mcp server: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "mcp_server",
		ResourceID: srv.ID.String(), ResourceName: srv.Name,
		Summary: "updated MCP server via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"updated": true, "mcpServer": mcpSummary(srv, true)})
}

func actionDeleteMCP(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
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
	if err := requireConfirm(params.Confirm, "mcp.delete"); err != nil {
		return "", err
	}
	srv, err := resolveMCP(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	if err := queries.DeleteMCPServer(ctx, srv.ID); err != nil {
		return "", fmt.Errorf("delete mcp server: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "delete", ResourceType: "mcp_server",
		ResourceID: srv.ID.String(), ResourceName: srv.Name,
		Summary: "deleted MCP server via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"deleted": true, "id": srv.ID.String(), "name": srv.Name})
}

func resolveMCP(ctx context.Context, queries *db.Queries, idStr, name string) (db.GratiaMCPServer, error) {
	if strings.TrimSpace(idStr) != "" {
		id, err := uuid.Parse(strings.TrimSpace(idStr))
		if err != nil {
			return db.GratiaMCPServer{}, fmt.Errorf("invalid id")
		}
		srv, err := queries.GetMCPServerByID(ctx, id)
		if err != nil {
			return db.GratiaMCPServer{}, fmt.Errorf("mcp server not found")
		}
		return srv, nil
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return db.GratiaMCPServer{}, fmt.Errorf("provide id or name")
	}
	srv, err := queries.GetMCPServerByName(ctx, name)
	if err != nil {
		return db.GratiaMCPServer{}, fmt.Errorf("mcp server not found")
	}
	return srv, nil
}

func mergeMCPConfig(cfg json.RawMessage, allowed *[]string) []byte {
	base := map[string]interface{}{}
	if len(cfg) > 0 && string(cfg) != "null" {
		_ = json.Unmarshal(cfg, &base)
	}
	if allowed != nil {
		base["allowed_tools"] = *allowed
	}
	out, err := json.Marshal(base)
	if err != nil || len(out) == 0 {
		return []byte("{}")
	}
	return out
}

func mcpSummary(s db.GratiaMCPServer, withConfig bool) map[string]interface{} {
	out := map[string]interface{}{
		"id": s.ID.String(), "name": s.Name, "url": s.URL, "enabled": s.Enabled,
	}
	if withConfig && len(s.Config) > 0 {
		var cfg interface{}
		if json.Unmarshal(s.Config, &cfg) == nil {
			out["config"] = cfg
		}
	}
	if s.UpdatedAt.Valid {
		out["updatedAt"] = s.UpdatedAt.Time.UTC().Format(timeRFC3339)
	}
	return out
}
