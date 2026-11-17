package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/metrics"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func init() {
	register("agents.channels.summary", actionAgentChannelsSummary)
	register("agents.channels.list", actionListAgentChannels)
	register("agents.channels.get", actionGetAgentChannel)
	register("agents.channels.create", actionCreateAgentChannelTool)
	register("agents.channels.update", actionUpdateAgentChannelTool)
	register("agents.channels.delete", actionDeleteAgentChannelTool)
	register("agents.channels.rotate_key", actionRotateAgentChannelKeyTool)
}

func actionAgentChannelsSummary(ctx context.Context, queries *db.Queries, _ json.RawMessage) (string, error) {
	counts, err := queries.CountAgentChannels(ctx)
	if err != nil {
		return "", err
	}
	return encodeJSON(map[string]any{
		"total":         counts.Total,
		"enabled":       counts.Enabled,
		"api_total":     counts.APITotal,
		"api_enabled":   counts.APIEnabled,
		"embed_total":   counts.EmbedTotal,
		"embed_enabled": counts.EmbedEnabled,
	})
}

func actionListAgentChannels(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		AgentID        string `json:"agent_id"`
		AgentIndicator string `json:"agent_indicator"`
		AgentName      string `json:"agent_name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	agent, err := resolveAgentRef(ctx, queries, params.AgentID, params.AgentIndicator, params.AgentName)
	if err != nil {
		return "", err
	}
	rows, err := queries.ListAgentChannelsByAgent(ctx, agent.ID)
	if err != nil {
		return "", err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, ch := range rows {
		out = append(out, agentChannelPublic(ch))
	}
	return encodeJSON(map[string]any{"agent_id": agent.ID.String(), "channels": out})
}

func actionGetAgentChannel(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	ch, err := resolveAgentChannel(ctx, queries, params.ID)
	if err != nil {
		return "", err
	}
	return encodeJSON(agentChannelPublic(ch))
}

func actionCreateAgentChannelTool(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		AgentID         string   `json:"agent_id"`
		AgentIndicator  string   `json:"agent_indicator"`
		AgentName       string   `json:"agent_name"`
		Kind            string   `json:"kind"`
		Name            string   `json:"name"`
		AllowedOrigins  []string `json:"allowed_origins"`
		WelcomeMessage  string   `json:"welcome_message"`
		Confirm         bool     `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "agents.channels.create"); err != nil {
		return "", err
	}
	kind := strings.TrimSpace(params.Kind)
	if kind != "api" && kind != "web_embed" {
		return "", fmt.Errorf("kind must be api or web_embed")
	}
	agent, err := resolveAgentRef(ctx, queries, params.AgentID, params.AgentIndicator, params.AgentName)
	if err != nil {
		return "", err
	}
	userID, err := auth.CurrentUserID(ctx)
	if err != nil {
		return "", err
	}
	uid, err := uuid.Parse(userID)
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(params.Name)
	if name == "" {
		if kind == "api" {
			name = "API"
		} else {
			name = "Web embed"
		}
	}
	createParams := db.CreateAgentChannelParams{
		AgentID:        agent.ID,
		Kind:           kind,
		Name:           name,
		Enabled:        true,
		AllowedOrigins: normalizeOriginsTool(params.AllowedOrigins),
		WelcomeMessage: strings.TrimSpace(params.WelcomeMessage),
		CreatedBy:      uuid.NullUUID{UUID: uid, Valid: true},
	}
	var plain string
	if kind == "api" {
		p, hash, prefix, err := auth.GenerateChannelAPIKey()
		if err != nil {
			return "", err
		}
		plain = p
		createParams.KeyHash = pgtype.Text{String: hash, Valid: true}
		createParams.KeyPrefix = prefix
	}
	ch, err := queries.CreateAgentChannel(ctx, createParams)
	if err != nil {
		return "", fmt.Errorf("create channel: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "create", ResourceType: "agent_channel",
		ResourceID: ch.ID.String(), ResourceName: ch.Name,
		Summary: "created agent channel via assistant",
		Detail:  map[string]any{"kind": kind},
	})
	metrics.IncAgentChannel("create", kind)
	out := agentChannelPublic(ch)
	if plain != "" {
		out["api_key"] = plain
	}
	return encodeJSON(out)
}

func actionUpdateAgentChannelTool(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID             string    `json:"id"`
		Name           *string   `json:"name"`
		Enabled        *bool     `json:"enabled"`
		AllowedOrigins *[]string `json:"allowed_origins"`
		WelcomeMessage *string   `json:"welcome_message"`
		Confirm        bool      `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "agents.channels.update"); err != nil {
		return "", err
	}
	ch, err := resolveAgentChannel(ctx, queries, params.ID)
	if err != nil {
		return "", err
	}
	name, enabled, origins, welcome := ch.Name, ch.Enabled, ch.AllowedOrigins, ch.WelcomeMessage
	if params.Name != nil {
		name = strings.TrimSpace(*params.Name)
	}
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	if params.AllowedOrigins != nil {
		origins = normalizeOriginsTool(*params.AllowedOrigins)
	}
	if params.WelcomeMessage != nil {
		welcome = strings.TrimSpace(*params.WelcomeMessage)
	}
	updated, err := queries.UpdateAgentChannel(ctx, db.UpdateAgentChannelParams{
		ID: ch.ID, Name: name, Enabled: enabled, AllowedOrigins: origins, WelcomeMessage: welcome,
	})
	if err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "agent_channel",
		ResourceID: updated.ID.String(), ResourceName: updated.Name,
		Summary: "updated agent channel via assistant",
	})
	return encodeJSON(agentChannelPublic(updated))
}

func actionDeleteAgentChannelTool(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID      string `json:"id"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "agents.channels.delete"); err != nil {
		return "", err
	}
	ch, err := resolveAgentChannel(ctx, queries, params.ID)
	if err != nil {
		return "", err
	}
	if err := queries.DeleteAgentChannel(ctx, ch.ID); err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "delete", ResourceType: "agent_channel",
		ResourceID: ch.ID.String(), ResourceName: ch.Name,
		Summary: "deleted agent channel via assistant",
	})
	metrics.IncAgentChannel("delete", ch.Kind)
	return encodeJSON(map[string]any{"deleted": true, "id": ch.ID.String()})
}

func actionRotateAgentChannelKeyTool(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID      string `json:"id"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "agents.channels.rotate_key"); err != nil {
		return "", err
	}
	ch, err := resolveAgentChannel(ctx, queries, params.ID)
	if err != nil {
		return "", err
	}
	if ch.Kind != "api" {
		return "", fmt.Errorf("only api channels have keys")
	}
	plain, hash, prefix, err := auth.GenerateChannelAPIKey()
	if err != nil {
		return "", err
	}
	updated, err := queries.SetAgentChannelKey(ctx, db.SetAgentChannelKeyParams{
		ID: ch.ID, KeyHash: pgtype.Text{String: hash, Valid: true}, KeyPrefix: prefix,
	})
	if err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "rotate_secret", ResourceType: "agent_channel",
		ResourceID: updated.ID.String(), ResourceName: updated.Name,
		Summary: "rotated agent channel key via assistant",
	})
	metrics.IncAgentChannel("rotate", "api")
	out := agentChannelPublic(updated)
	out["api_key"] = plain
	return encodeJSON(out)
}

func resolveAgentChannel(ctx context.Context, queries *db.Queries, id string) (db.GratiaAgentChannel, error) {
	uid, err := uuid.Parse(strings.TrimSpace(id))
	if err != nil {
		return db.GratiaAgentChannel{}, fmt.Errorf("invalid id")
	}
	ch, err := queries.GetAgentChannelByID(ctx, uid)
	if err != nil {
		return db.GratiaAgentChannel{}, fmt.Errorf("channel not found")
	}
	return ch, nil
}

func resolveAgentRef(ctx context.Context, queries *db.Queries, id, indicator, name string) (db.GratiaAgent, error) {
	if s := strings.TrimSpace(id); s != "" {
		uid, err := uuid.Parse(s)
		if err != nil {
			return db.GratiaAgent{}, fmt.Errorf("invalid agent_id")
		}
		return queries.GetAgentByID(ctx, uid)
	}
	if s := strings.TrimSpace(indicator); s != "" {
		return queries.GetAgentByIndicator(ctx, s)
	}
	n := strings.TrimSpace(name)
	if n == "" {
		return db.GratiaAgent{}, fmt.Errorf("agent_id, agent_indicator or agent_name is required")
	}
	items, err := queries.ListAgents(ctx, db.ListAgentsParams{Limit: 500, Offset: 0})
	if err != nil {
		return db.GratiaAgent{}, err
	}
	for _, a := range items {
		if strings.EqualFold(a.Name, n) || strings.EqualFold(a.Indicator, n) {
			return a, nil
		}
	}
	return db.GratiaAgent{}, fmt.Errorf("agent %q not found", n)
}

func agentChannelPublic(ch db.GratiaAgentChannel) map[string]any {
	out := map[string]any{
		"id":              ch.ID.String(),
		"agent_id":        ch.AgentID.String(),
		"kind":            ch.Kind,
		"name":            ch.Name,
		"enabled":         ch.Enabled,
		"key_prefix":      ch.KeyPrefix,
		"allowed_origins": ch.AllowedOrigins,
		"welcome_message": ch.WelcomeMessage,
	}
	if ch.AllowedOrigins == nil {
		out["allowed_origins"] = []string{}
	}
	if ch.LastUsedAt.Valid {
		out["last_used_at"] = ch.LastUsedAt.Time.UTC().Format("2006-01-02T15:04:05Z")
	}
	return out
}

func normalizeOriginsTool(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]struct{}{}
	for _, o := range in {
		o = strings.TrimRight(strings.TrimSpace(o), "/")
		if o == "" {
			continue
		}
		k := strings.ToLower(o)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, o)
	}
	return out
}
