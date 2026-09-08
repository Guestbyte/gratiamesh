package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
)

func actionListWebhookTriggers(ctx context.Context, queries *db.Queries, _ json.RawMessage) (string, error) {
	items, err := queries.ListWebhookTriggers(ctx)
	if err != nil {
		return "", err
	}
	out := make([]map[string]any, 0, len(items))
	for _, t := range items {
		out = append(out, webhookTriggerSummary(t))
	}
	return encodeJSON(map[string]any{"items": out, "count": len(out)})
}

func actionGetWebhookTrigger(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	t, err := resolveWebhookTrigger(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	return encodeJSON(webhookTriggerSummary(t))
}

func actionCreateWebhookTrigger(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		Name               string          `json:"name"`
		Description        string          `json:"description"`
		AgentID            string          `json:"agent_id"`
		MessageTemplate    string          `json:"message_template"`
		SystemPrefix       string          `json:"system_prefix"`
		ActionConfig       json.RawMessage `json:"action_config"`
		Enabled            *bool           `json:"enabled"`
		MaxBodyBytes       *int32          `json:"max_body_bytes"`
		RateLimitPerMinute *int32          `json:"rate_limit_per_minute"`
		IPAllowlist        []string        `json:"ip_allowlist"`
		Confirm            bool            `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "webhooks.triggers.create"); err != nil {
		return "", err
	}
	name := strings.TrimSpace(params.Name)
	if name == "" {
		return "", fmt.Errorf("name is required")
	}
	agentID, err := uuid.Parse(strings.TrimSpace(params.AgentID))
	if err != nil {
		return "", fmt.Errorf("invalid agent_id")
	}
	if _, err := queries.GetAgentByID(ctx, agentID); err != nil {
		return "", fmt.Errorf("agent not found")
	}
	tpl := params.MessageTemplate
	if strings.TrimSpace(tpl) == "" {
		tpl = "{{body}}"
	}
	if err := webhooks.ValidateTemplate(tpl); err != nil {
		return "", err
	}
	cfg, err := webhooks.MergeActionConfig(params.ActionConfig, params.SystemPrefix)
	if err != nil {
		return "", fmt.Errorf("invalid action_config: %w", err)
	}
	enabled := true
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	maxBody := int32(262144)
	if params.MaxBodyBytes != nil && *params.MaxBodyBytes > 0 {
		maxBody = *params.MaxBodyBytes
	}
	rate := int32(60)
	if params.RateLimitPerMinute != nil && *params.RateLimitPerMinute > 0 {
		rate = *params.RateLimitPerMinute
	}
	allow, err := webhooks.NormalizeIPAllowlist(params.IPAllowlist)
	if err != nil {
		return "", err
	}
	sec, err := webhooks.GenerateSecret()
	if err != nil {
		return "", err
	}
	adminID, _ := currentUserUUID(ctx)
	row, err := queries.CreateWebhookTrigger(ctx, db.CreateWebhookTriggerParams{
		Name:               name,
		Description:        strings.TrimSpace(params.Description),
		SecretHash:         sec.Hash,
		SecretEnc:          sec.Enc,
		SecretPrefix:       sec.Prefix,
		AgentID:            agentID,
		ActionType:         "agent_prompt",
		MessageTemplate:    tpl,
		ActionConfig:       cfg,
		Enabled:            enabled,
		MaxBodyBytes:       maxBody,
		RateLimitPerMinute: rate,
		IPAllowlist:        allow,
		CreatedBy:          uuid.NullUUID{UUID: adminID, Valid: adminID != uuid.Nil},
	})
	if err != nil {
		return "", fmt.Errorf("create webhook trigger: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "create", ResourceType: "webhook_trigger",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "created inbound webhook trigger via platform assistant",
	})
	pub := webhookTriggerSummary(row)
	pub["secret"] = sec.Plain
	return encodeJSON(map[string]any{"created": true, "trigger": pub})
}

func actionUpdateWebhookTrigger(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID                 string          `json:"id"`
		Name               string          `json:"name"`
		NewName            *string         `json:"new_name"`
		Description        *string         `json:"description"`
		AgentID            *string         `json:"agent_id"`
		MessageTemplate    *string         `json:"message_template"`
		SystemPrefix       *string         `json:"system_prefix"`
		ActionConfig       json.RawMessage `json:"action_config"`
		Enabled            *bool           `json:"enabled"`
		MaxBodyBytes       *int32          `json:"max_body_bytes"`
		RateLimitPerMinute *int32          `json:"rate_limit_per_minute"`
		IPAllowlist        *[]string       `json:"ip_allowlist"`
		Confirm            bool            `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "webhooks.triggers.update"); err != nil {
		return "", err
	}
	existing, err := resolveWebhookTrigger(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	name := existing.Name
	if params.NewName != nil {
		name = strings.TrimSpace(*params.NewName)
		if name == "" {
			return "", fmt.Errorf("new_name is required when set")
		}
	}
	desc := existing.Description
	if params.Description != nil {
		desc = strings.TrimSpace(*params.Description)
	}
	agentID := existing.AgentID
	if params.AgentID != nil {
		aid, err := uuid.Parse(strings.TrimSpace(*params.AgentID))
		if err != nil {
			return "", fmt.Errorf("invalid agent_id")
		}
		if _, err := queries.GetAgentByID(ctx, aid); err != nil {
			return "", fmt.Errorf("agent not found")
		}
		agentID = aid
	}
	tpl := existing.MessageTemplate
	if params.MessageTemplate != nil {
		tpl = *params.MessageTemplate
		if strings.TrimSpace(tpl) == "" {
			tpl = "{{body}}"
		}
		if err := webhooks.ValidateTemplate(tpl); err != nil {
			return "", err
		}
	}
	cfg := existing.ActionConfig
	if len(params.ActionConfig) > 0 || params.SystemPrefix != nil {
		base := existing.ActionConfig
		if len(params.ActionConfig) > 0 {
			base = params.ActionConfig
		}
		prefix := webhooks.SystemPrefixFromConfig(existing.ActionConfig)
		if params.SystemPrefix != nil {
			prefix = *params.SystemPrefix
		}
		merged, err := webhooks.MergeActionConfig(base, prefix)
		if err != nil {
			return "", fmt.Errorf("invalid action_config: %w", err)
		}
		if params.SystemPrefix != nil && strings.TrimSpace(*params.SystemPrefix) == "" {
			merged, err = webhooks.ClearActionConfigPrefix(base)
			if err != nil {
				return "", err
			}
		}
		cfg = merged
	}
	enabled := existing.Enabled
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	maxBody := existing.MaxBodyBytes
	if params.MaxBodyBytes != nil && *params.MaxBodyBytes > 0 {
		maxBody = *params.MaxBodyBytes
	}
	rate := existing.RateLimitPerMinute
	if params.RateLimitPerMinute != nil && *params.RateLimitPerMinute > 0 {
		rate = *params.RateLimitPerMinute
	}
	allow := existing.IPAllowlist
	if params.IPAllowlist != nil {
		normalized, err := webhooks.NormalizeIPAllowlist(*params.IPAllowlist)
		if err != nil {
			return "", err
		}
		allow = normalized
	}
	row, err := queries.UpdateWebhookTrigger(ctx, db.UpdateWebhookTriggerParams{
		ID: existing.ID, Name: name, Description: desc, AgentID: agentID,
		ActionType: existing.ActionType, MessageTemplate: tpl, ActionConfig: cfg,
		Enabled: enabled, MaxBodyBytes: maxBody, RateLimitPerMinute: rate, IPAllowlist: allow,
	})
	if err != nil {
		return "", fmt.Errorf("update webhook trigger: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "webhook_trigger",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "updated inbound webhook trigger via platform assistant",
	})
	return encodeJSON(map[string]any{"updated": true, "trigger": webhookTriggerSummary(row)})
}

func actionDeleteWebhookTrigger(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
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
	if err := requireConfirm(params.Confirm, "webhooks.triggers.delete"); err != nil {
		return "", err
	}
	existing, err := resolveWebhookTrigger(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	if err := queries.DeleteWebhookTrigger(ctx, existing.ID); err != nil {
		return "", fmt.Errorf("delete webhook trigger: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "delete", ResourceType: "webhook_trigger",
		ResourceID: existing.ID.String(), ResourceName: existing.Name,
		Summary: "deleted inbound webhook trigger via platform assistant",
	})
	return encodeJSON(map[string]any{"deleted": true, "id": existing.ID.String(), "name": existing.Name})
}

func actionRotateWebhookTriggerSecret(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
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
	if err := requireConfirm(params.Confirm, "webhooks.triggers.rotate_secret"); err != nil {
		return "", err
	}
	existing, err := resolveWebhookTrigger(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	sec, err := webhooks.GenerateSecret()
	if err != nil {
		return "", err
	}
	row, err := queries.RotateWebhookTriggerSecret(ctx, db.RotateWebhookTriggerSecretParams{
		ID: existing.ID, SecretHash: sec.Hash, SecretEnc: sec.Enc, SecretPrefix: sec.Prefix,
	})
	if err != nil {
		return "", fmt.Errorf("rotate webhook secret: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "rotate_secret", ResourceType: "webhook_trigger",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "rotated inbound webhook secret via platform assistant",
	})
	pub := webhookTriggerSummary(row)
	pub["secret"] = sec.Plain
	return encodeJSON(map[string]any{"rotated": true, "trigger": pub})
}

func actionListWebhookDeliveries(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		TriggerID string `json:"trigger_id"`
		Name      string `json:"name"`
		Limit     int32  `json:"limit"`
		Offset    int32  `json:"offset"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	t, err := resolveWebhookTrigger(ctx, queries, params.TriggerID, params.Name)
	if err != nil {
		return "", err
	}
	limit := params.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset := params.Offset
	if offset < 0 {
		offset = 0
	}
	items, err := queries.ListWebhookDeliveriesByTrigger(ctx, db.ListWebhookDeliveriesByTriggerParams{
		TriggerID: t.ID, Limit: limit, Offset: offset,
	})
	if err != nil {
		return "", err
	}
	total, _ := queries.CountWebhookDeliveriesByTrigger(ctx, t.ID)
	out := make([]map[string]any, 0, len(items))
	for _, d := range items {
		out = append(out, webhookInboundDeliverySummary(d, false))
	}
	return encodeJSON(map[string]any{"items": out, "total": total, "trigger_id": t.ID.String()})
}

func actionGetWebhookDelivery(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.ID))
	if err != nil {
		return "", fmt.Errorf("invalid id")
	}
	row, err := queries.GetWebhookDeliveryByID(ctx, id)
	if err != nil {
		return "", fmt.Errorf("delivery not found")
	}
	pub := webhookInboundDeliverySummary(row, true)
	if row.AgentRunID.Valid {
		if run, runErr := queries.GetAgentRunByID(ctx, row.AgentRunID.UUID); runErr == nil {
			pub["agent_run"] = map[string]any{
				"id": run.ID.String(), "agent_id": run.AgentID.String(), "status": run.Status,
			}
		}
	}
	return encodeJSON(pub)
}
