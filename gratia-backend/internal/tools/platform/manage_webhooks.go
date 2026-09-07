package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/jobqueue"
	"gratia/internal/ssrf"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
)

func init() {
	register("webhooks.summary", actionWebhooksSummary)
	register("webhooks.triggers.list", actionListWebhookTriggers)
	register("webhooks.triggers.get", actionGetWebhookTrigger)
	register("webhooks.triggers.create", actionCreateWebhookTrigger)
	register("webhooks.triggers.update", actionUpdateWebhookTrigger)
	register("webhooks.triggers.delete", actionDeleteWebhookTrigger)
	register("webhooks.triggers.rotate_secret", actionRotateWebhookTriggerSecret)
	register("webhooks.deliveries.list", actionListWebhookDeliveries)
	register("webhooks.deliveries.get", actionGetWebhookDelivery)
	register("webhooks.subscriptions.list", actionListWebhookSubscriptions)
	register("webhooks.subscriptions.get", actionGetWebhookSubscription)
	register("webhooks.subscriptions.create", actionCreateWebhookSubscription)
	register("webhooks.subscriptions.update", actionUpdateWebhookSubscription)
	register("webhooks.subscriptions.delete", actionDeleteWebhookSubscription)
	register("webhooks.subscriptions.rotate_secret", actionRotateWebhookSubscriptionSecret)
	register("webhooks.subscriptions.test", actionTestWebhookSubscription)
	register("webhooks.outbound.list", actionListWebhookOutboundDeliveries)
	register("webhooks.outbound.get", actionGetWebhookOutboundDelivery)
	register("webhooks.outbound.retry", actionRetryWebhookOutboundDelivery)
	register("webhooks.emit", actionEmitWebhookEvent)
	register("webhooks.events.list", actionListWebhookEvents)
}

func actionWebhooksSummary(ctx context.Context, queries *db.Queries, _ json.RawMessage) (string, error) {
	counts, err := queries.CountWebhookTriggers(ctx)
	if err != nil {
		return "", err
	}
	del, err := queries.WebhookDeliveriesSummary24h(ctx)
	if err != nil {
		return "", err
	}
	outDel, err := queries.WebhookOutboundDeliveriesSummary24h(ctx)
	if err != nil {
		return "", err
	}
	subCounts, err := queries.CountWebhookSubscriptions(ctx)
	if err != nil {
		return "", err
	}
	return encodeJSON(map[string]any{
		"triggers_total":          counts.Total,
		"triggers_enabled":        counts.Enabled,
		"deliveries_24h":          del.Total,
		"failed_24h":              del.Failed,
		"accepted_24h":            del.Accepted,
		"succeeded_24h":           del.Succeeded,
		"rejected_24h":            del.Rejected,
		"subscriptions_total":     subCounts.Total,
		"subscriptions_enabled":   subCounts.Enabled,
		"outbound_deliveries_24h": outDel.Total,
		"outbound_failed_24h":     outDel.Failed,
		"outbound_succeeded_24h":  outDel.Succeeded,
		"outbound_pending_24h":    outDel.Pending,
	})
}

func actionListWebhookEvents(_ context.Context, _ *db.Queries, _ json.RawMessage) (string, error) {
	return encodeJSON(map[string]any{
		"events":    webhooks.AllOutboundEvents,
		"test_only": []string{webhooks.EventWebhookTest},
	})
}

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
	cfg, err := mergeWebhookActionConfig(params.ActionConfig, params.SystemPrefix)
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
	allow, err := normalizeWebhookIPAllowlist(params.IPAllowlist)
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
		merged, err := mergeWebhookActionConfig(base, prefix)
		if err != nil {
			return "", fmt.Errorf("invalid action_config: %w", err)
		}
		if params.SystemPrefix != nil && strings.TrimSpace(*params.SystemPrefix) == "" {
			merged, err = clearWebhookSystemPrefix(base)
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
		normalized, err := normalizeWebhookIPAllowlist(*params.IPAllowlist)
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

func actionListWebhookSubscriptions(ctx context.Context, queries *db.Queries, _ json.RawMessage) (string, error) {
	items, err := queries.ListWebhookSubscriptions(ctx)
	if err != nil {
		return "", err
	}
	out := make([]map[string]any, 0, len(items))
	for _, s := range items {
		out = append(out, webhookSubscriptionSummary(s))
	}
	return encodeJSON(map[string]any{"items": out, "count": len(out)})
}

func actionGetWebhookSubscription(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	s, err := resolveWebhookSubscription(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	return encodeJSON(webhookSubscriptionSummary(s))
}

func actionCreateWebhookSubscription(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		TargetURL   string   `json:"target_url"`
		Events      []string `json:"events"`
		FilterAgent string   `json:"filter_agent_id"`
		FilterKnow  string   `json:"filter_knowledge_id"`
		Enabled     *bool    `json:"enabled"`
		MaxAttempts *int32   `json:"max_attempts"`
		Confirm     bool     `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "webhooks.subscriptions.create"); err != nil {
		return "", err
	}
	name := strings.TrimSpace(params.Name)
	if name == "" {
		return "", fmt.Errorf("name is required")
	}
	targetURL, err := validateWebhookTargetURL(params.TargetURL)
	if err != nil {
		return "", err
	}
	events := normalizeWebhookEvents(params.Events)
	if err := webhooks.ValidateSubscriptionEvents(events); err != nil {
		return "", err
	}
	filters, err := encodeWebhookFilters(params.FilterAgent, params.FilterKnow)
	if err != nil {
		return "", err
	}
	enabled := true
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	maxAttempts := int32(8)
	if params.MaxAttempts != nil && *params.MaxAttempts > 0 {
		maxAttempts = *params.MaxAttempts
	}
	sec, err := webhooks.GenerateSecret()
	if err != nil {
		return "", err
	}
	adminID, _ := currentUserUUID(ctx)
	row, err := queries.CreateWebhookSubscription(ctx, db.CreateWebhookSubscriptionParams{
		Name: name, Description: strings.TrimSpace(params.Description),
		TargetURL: targetURL, SecretHash: sec.Hash, SecretEnc: sec.Enc, SecretPrefix: sec.Prefix,
		Events: events, Filters: filters, Enabled: enabled, MaxAttempts: maxAttempts,
		CreatedBy: uuid.NullUUID{UUID: adminID, Valid: adminID != uuid.Nil},
	})
	if err != nil {
		return "", fmt.Errorf("create webhook subscription: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "create", ResourceType: "webhook_subscription",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "created outbound webhook subscription via platform assistant",
	})
	pub := webhookSubscriptionSummary(row)
	pub["secret"] = sec.Plain
	return encodeJSON(map[string]any{"created": true, "subscription": pub})
}

func actionUpdateWebhookSubscription(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID          string    `json:"id"`
		Name        string    `json:"name"`
		NewName     *string   `json:"new_name"`
		Description *string   `json:"description"`
		TargetURL   *string   `json:"target_url"`
		Events      *[]string `json:"events"`
		FilterAgent *string   `json:"filter_agent_id"`
		FilterKnow  *string   `json:"filter_knowledge_id"`
		Enabled     *bool     `json:"enabled"`
		MaxAttempts *int32    `json:"max_attempts"`
		Confirm     bool      `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "webhooks.subscriptions.update"); err != nil {
		return "", err
	}
	existing, err := resolveWebhookSubscription(ctx, queries, params.ID, params.Name)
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
	targetURL := existing.TargetURL
	if params.TargetURL != nil {
		targetURL, err = validateWebhookTargetURL(*params.TargetURL)
		if err != nil {
			return "", err
		}
	}
	events := existing.Events
	if params.Events != nil {
		events = normalizeWebhookEvents(*params.Events)
		if err := webhooks.ValidateSubscriptionEvents(events); err != nil {
			return "", err
		}
	}
	filters := existing.Filters
	if params.FilterAgent != nil || params.FilterKnow != nil {
		cur := map[string]string{}
		_ = json.Unmarshal(existing.Filters, &cur)
		agent := cur["agent_id"]
		know := cur["knowledge_id"]
		if params.FilterAgent != nil {
			agent = *params.FilterAgent
		}
		if params.FilterKnow != nil {
			know = *params.FilterKnow
		}
		filters, err = encodeWebhookFilters(agent, know)
		if err != nil {
			return "", err
		}
	}
	enabled := existing.Enabled
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	maxAttempts := existing.MaxAttempts
	if params.MaxAttempts != nil && *params.MaxAttempts > 0 {
		maxAttempts = *params.MaxAttempts
	}
	row, err := queries.UpdateWebhookSubscription(ctx, db.UpdateWebhookSubscriptionParams{
		ID: existing.ID, Name: name, Description: desc, TargetURL: targetURL,
		Events: events, Filters: filters, Enabled: enabled, MaxAttempts: maxAttempts,
	})
	if err != nil {
		return "", fmt.Errorf("update webhook subscription: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "webhook_subscription",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "updated outbound webhook subscription via platform assistant",
	})
	return encodeJSON(map[string]any{"updated": true, "subscription": webhookSubscriptionSummary(row)})
}

func actionDeleteWebhookSubscription(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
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
	if err := requireConfirm(params.Confirm, "webhooks.subscriptions.delete"); err != nil {
		return "", err
	}
	existing, err := resolveWebhookSubscription(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	if err := queries.DeleteWebhookSubscription(ctx, existing.ID); err != nil {
		return "", fmt.Errorf("delete webhook subscription: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "delete", ResourceType: "webhook_subscription",
		ResourceID: existing.ID.String(), ResourceName: existing.Name,
		Summary: "deleted outbound webhook subscription via platform assistant",
	})
	return encodeJSON(map[string]any{"deleted": true, "id": existing.ID.String(), "name": existing.Name})
}

func actionRotateWebhookSubscriptionSecret(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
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
	if err := requireConfirm(params.Confirm, "webhooks.subscriptions.rotate_secret"); err != nil {
		return "", err
	}
	existing, err := resolveWebhookSubscription(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	sec, err := webhooks.GenerateSecret()
	if err != nil {
		return "", err
	}
	row, err := queries.RotateWebhookSubscriptionSecret(ctx, db.RotateWebhookSubscriptionSecretParams{
		ID: existing.ID, SecretHash: sec.Hash, SecretEnc: sec.Enc, SecretPrefix: sec.Prefix,
	})
	if err != nil {
		return "", fmt.Errorf("rotate subscription secret: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "rotate_secret", ResourceType: "webhook_subscription",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "rotated outbound webhook secret via platform assistant",
	})
	pub := webhookSubscriptionSummary(row)
	pub["secret"] = sec.Plain
	return encodeJSON(map[string]any{"rotated": true, "subscription": pub})
}

func actionTestWebhookSubscription(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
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
	if err := requireConfirm(params.Confirm, "webhooks.subscriptions.test"); err != nil {
		return "", err
	}
	sub, err := resolveWebhookSubscription(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	if !sub.Enabled {
		return "", fmt.Errorf("subscription is disabled")
	}
	if err := webhooks.EmitSubscriptionTest(ctx, queries, sub.ID); err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "test", ResourceType: "webhook_subscription",
		ResourceID: sub.ID.String(), ResourceName: sub.Name,
		Summary: "queued webhook.test delivery via platform assistant",
	})
	return encodeJSON(map[string]any{"accepted": true, "subscription_id": sub.ID.String(), "event": webhooks.EventWebhookTest})
}

func actionListWebhookOutboundDeliveries(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		SubscriptionID string `json:"subscription_id"`
		Name           string `json:"name"`
		Limit          int32  `json:"limit"`
		Offset         int32  `json:"offset"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	sub, err := resolveWebhookSubscription(ctx, queries, params.SubscriptionID, params.Name)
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
	rows, err := queries.ListWebhookOutboundDeliveriesBySubscription(ctx, db.ListWebhookOutboundDeliveriesBySubscriptionParams{
		SubscriptionID: sub.ID, Limit: limit, Offset: offset,
	})
	if err != nil {
		return "", err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, d := range rows {
		out = append(out, webhookOutboundDeliverySummary(d, false))
	}
	return encodeJSON(map[string]any{"items": out, "count": len(out), "subscription_id": sub.ID.String()})
}

func actionGetWebhookOutboundDelivery(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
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
	row, err := queries.GetWebhookOutboundDeliveryByID(ctx, id)
	if err != nil {
		return "", fmt.Errorf("outbound delivery not found")
	}
	return encodeJSON(webhookOutboundDeliverySummary(row, true))
}

func actionRetryWebhookOutboundDelivery(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "webhooks.outbound.retry"); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.ID))
	if err != nil {
		return "", fmt.Errorf("invalid id")
	}
	delivery, err := queries.ResetWebhookOutboundDeliveryForRetry(ctx, id)
	if err != nil {
		return "", fmt.Errorf("delivery cannot be retried")
	}
	sub, err := queries.GetWebhookSubscriptionByID(ctx, delivery.SubscriptionID)
	if err != nil {
		return "", err
	}
	if err := jobqueue.EnqueueWithOpts(ctx, queries, jobqueue.KindWebhookDelivery, map[string]uuid.UUID{
		"delivery_id": delivery.ID,
	}, sub.MaxAttempts, jobqueue.EnqueueOpts{DedupeKey: "webhook:" + delivery.ID.String()}); err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "retry", ResourceType: "webhook_outbound_delivery",
		ResourceID: delivery.ID.String(), ResourceName: delivery.EventType,
		Summary: "retried outbound webhook delivery via platform assistant",
	})
	return encodeJSON(map[string]any{"accepted": true, "delivery": webhookOutboundDeliverySummary(delivery, false)})
}

func actionEmitWebhookEvent(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		EventType      string         `json:"event_type"`
		EventID        string         `json:"event_id"`
		Data           map[string]any `json:"data"`
		SubscriptionID string         `json:"subscription_id"`
		Name           string         `json:"name"`
		Confirm        bool           `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "webhooks.emit"); err != nil {
		return "", err
	}
	eventType := strings.TrimSpace(params.EventType)
	if eventType == "" {
		return "", fmt.Errorf("event_type is required")
	}
	if err := validateEmitEventType(eventType); err != nil {
		return "", err
	}
	// Targeted ping: subscription_id|name + webhook.test → EmitSubscriptionTest.
	if (strings.TrimSpace(params.SubscriptionID) != "" || strings.TrimSpace(params.Name) != "") &&
		eventType == webhooks.EventWebhookTest {
		sub, err := resolveWebhookSubscription(ctx, queries, params.SubscriptionID, params.Name)
		if err != nil {
			return "", err
		}
		if !sub.Enabled {
			return "", fmt.Errorf("subscription is disabled")
		}
		if err := webhooks.EmitSubscriptionTest(ctx, queries, sub.ID); err != nil {
			return "", err
		}
		audit.Record(ctx, queries, audit.Event{
			Action: "emit", ResourceType: "webhook_subscription",
			ResourceID: sub.ID.String(), ResourceName: sub.Name,
			Summary: "emitted webhook.test via platform assistant",
		})
		return encodeJSON(map[string]any{
			"emitted": true, "event_type": eventType, "subscription_id": sub.ID.String(), "mode": "subscription_test",
		})
	}
	eventID := strings.TrimSpace(params.EventID)
	if eventID == "" {
		eventID = uuid.New().String()
	}
	data := params.Data
	if data == nil {
		data = map[string]any{}
	}
	data["source"] = "platform_assistant"
	if err := webhooks.Emit(ctx, queries, webhooks.PlatformEvent{
		Type: eventType, ID: eventID, Data: data,
	}); err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "emit", ResourceType: "webhook_event",
		ResourceID: eventID, ResourceName: eventType,
		Summary: "emitted outbound platform event via platform assistant",
	})
	return encodeJSON(map[string]any{
		"emitted": true, "event_type": eventType, "event_id": eventID, "mode": "fanout",
	})
}

func validateEmitEventType(eventType string) error {
	if eventType == webhooks.EventWebhookTest {
		return nil
	}
	for _, e := range webhooks.AllOutboundEvents {
		if e == eventType {
			return nil
		}
	}
	return fmt.Errorf("unsupported event_type %q (use gm_list_webhook_events)", eventType)
}

func resolveWebhookTrigger(ctx context.Context, queries *db.Queries, id, name string) (db.GratiaWebhookTrigger, error) {
	if s := strings.TrimSpace(id); s != "" {
		uid, err := uuid.Parse(s)
		if err != nil {
			return db.GratiaWebhookTrigger{}, fmt.Errorf("invalid id")
		}
		row, err := queries.GetWebhookTriggerByID(ctx, uid)
		if err != nil {
			return db.GratiaWebhookTrigger{}, fmt.Errorf("webhook trigger not found")
		}
		return row, nil
	}
	n := strings.TrimSpace(name)
	if n == "" {
		return db.GratiaWebhookTrigger{}, fmt.Errorf("id or name is required")
	}
	items, err := queries.ListWebhookTriggers(ctx)
	if err != nil {
		return db.GratiaWebhookTrigger{}, err
	}
	for _, t := range items {
		if strings.EqualFold(t.Name, n) {
			return t, nil
		}
	}
	return db.GratiaWebhookTrigger{}, fmt.Errorf("webhook trigger %q not found", n)
}

func resolveWebhookSubscription(ctx context.Context, queries *db.Queries, id, name string) (db.GratiaWebhookSubscription, error) {
	if s := strings.TrimSpace(id); s != "" {
		uid, err := uuid.Parse(s)
		if err != nil {
			return db.GratiaWebhookSubscription{}, fmt.Errorf("invalid id")
		}
		row, err := queries.GetWebhookSubscriptionByID(ctx, uid)
		if err != nil {
			return db.GratiaWebhookSubscription{}, fmt.Errorf("webhook subscription not found")
		}
		return row, nil
	}
	n := strings.TrimSpace(name)
	if n == "" {
		return db.GratiaWebhookSubscription{}, fmt.Errorf("id or name is required")
	}
	items, err := queries.ListWebhookSubscriptions(ctx)
	if err != nil {
		return db.GratiaWebhookSubscription{}, err
	}
	for _, s := range items {
		if strings.EqualFold(s.Name, n) {
			return s, nil
		}
	}
	return db.GratiaWebhookSubscription{}, fmt.Errorf("webhook subscription %q not found", n)
}

func webhookTriggerSummary(t db.GratiaWebhookTrigger) map[string]any {
	m := map[string]any{
		"id":                    t.ID.String(),
		"name":                  t.Name,
		"description":           t.Description,
		"secret_prefix":         t.SecretPrefix,
		"agent_id":              t.AgentID.String(),
		"action_type":           t.ActionType,
		"message_template":      t.MessageTemplate,
		"system_prefix":         webhooks.SystemPrefixFromConfig(t.ActionConfig),
		"enabled":               t.Enabled,
		"max_body_bytes":        t.MaxBodyBytes,
		"rate_limit_per_minute": t.RateLimitPerMinute,
		"ip_allowlist":          t.IPAllowlist,
		"endpoint_path":         "/api/v1/hooks/" + t.ID.String(),
	}
	return m
}

func webhookInboundDeliverySummary(d db.GratiaWebhookDelivery, includeBody bool) map[string]any {
	m := map[string]any{
		"id":              d.ID.String(),
		"trigger_id":      d.TriggerID.String(),
		"idempotency_key": d.IdempotencyKey,
		"status":          d.Status,
		"received_at":     d.ReceivedAt.Time,
	}
	if d.HTTPStatus.Valid {
		m["http_status"] = d.HTTPStatus.Int32
	}
	if d.ErrorMessage.Valid {
		m["error_message"] = d.ErrorMessage.String
	}
	if d.AgentRunID.Valid {
		m["agent_run_id"] = d.AgentRunID.UUID.String()
	}
	if includeBody && len(d.RequestBody) > 0 {
		const max = 16 * 1024
		body := d.RequestBody
		if len(body) > max {
			body = body[:max]
			m["request_body_truncated"] = true
		}
		m["request_body"] = string(body)
	}
	return m
}

func webhookSubscriptionSummary(s db.GratiaWebhookSubscription) map[string]any {
	filters := map[string]string{}
	_ = json.Unmarshal(s.Filters, &filters)
	return map[string]any{
		"id":            s.ID.String(),
		"name":          s.Name,
		"description":   s.Description,
		"target_url":    s.TargetURL,
		"secret_prefix": s.SecretPrefix,
		"events":        s.Events,
		"filters":       filters,
		"enabled":       s.Enabled,
		"max_attempts":  s.MaxAttempts,
	}
}

func webhookOutboundDeliverySummary(d db.GratiaWebhookOutboundDelivery, includePayload bool) map[string]any {
	m := map[string]any{
		"id":              d.ID.String(),
		"subscription_id": d.SubscriptionID.String(),
		"event_type":      d.EventType,
		"event_id":        d.EventID,
		"status":          d.Status,
		"attempt_count":   d.AttemptCount,
		"created_at":      d.CreatedAt.Time,
	}
	if d.LastHTTPStatus.Valid {
		m["last_http_status"] = d.LastHTTPStatus.Int32
	}
	if d.LastError.Valid {
		m["last_error"] = d.LastError.String
	}
	if includePayload && len(d.Payload) > 0 {
		m["payload"] = json.RawMessage(d.Payload)
	}
	return m
}

func mergeWebhookActionConfig(raw json.RawMessage, systemPrefix string) ([]byte, error) {
	cfg := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, err
		}
	}
	if p := strings.TrimSpace(systemPrefix); p != "" {
		cfg["system_prefix"] = p
	}
	out, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 || string(out) == "null" {
		return []byte("{}"), nil
	}
	return out, nil
}

func clearWebhookSystemPrefix(raw json.RawMessage) ([]byte, error) {
	cfg := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, err
		}
	}
	delete(cfg, "system_prefix")
	out, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 || string(out) == "null" {
		return []byte("{}"), nil
	}
	return out, nil
}

func normalizeWebhookIPAllowlist(in []string) ([]string, error) {
	if len(in) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, _, err := net.ParseCIDR(s); err == nil {
			out = append(out, s)
			continue
		}
		if ip := net.ParseIP(s); ip != nil {
			out = append(out, s)
			continue
		}
		return nil, fmt.Errorf("invalid ip_allowlist entry: %s", s)
	}
	return out, nil
}

func validateWebhookTargetURL(raw string) (string, error) {
	u := strings.TrimSpace(raw)
	if u == "" {
		return "", fmt.Errorf("target_url is required")
	}
	if err := ssrf.AssertSafeHTTPURL(u); err != nil {
		return "", fmt.Errorf("target_url blocked: %w", err)
	}
	return u, nil
}

func normalizeWebhookEvents(events []string) []string {
	out := make([]string, 0, len(events))
	seen := map[string]struct{}{}
	for _, e := range events {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		if _, ok := seen[e]; ok {
			continue
		}
		seen[e] = struct{}{}
		out = append(out, e)
	}
	return out
}

func encodeWebhookFilters(agentID, knowledgeID string) ([]byte, error) {
	filters := map[string]string{}
	if id := strings.TrimSpace(agentID); id != "" {
		if _, err := uuid.Parse(id); err != nil {
			return nil, fmt.Errorf("invalid filter_agent_id")
		}
		filters["agent_id"] = id
	}
	if id := strings.TrimSpace(knowledgeID); id != "" {
		if _, err := uuid.Parse(id); err != nil {
			return nil, fmt.Errorf("invalid filter_knowledge_id")
		}
		filters["knowledge_id"] = id
	}
	return json.Marshal(filters)
}

func currentUserUUID(ctx context.Context) (uuid.UUID, error) {
	uid, err := auth.CurrentUserID(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	id, err := uuid.Parse(uid)
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}
