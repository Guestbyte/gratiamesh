package handlers

import (
	"encoding/json"
	"net"
	"strings"

	"gratia/internal/db"
	"gratia/internal/webhooks"
)

func webhookTriggerPublic(t db.GratiaWebhookTrigger) map[string]any {
	sysPrefix := webhooks.SystemPrefixFromConfig(t.ActionConfig)
	m := map[string]any{
		"id":                    t.ID.String(),
		"name":                  t.Name,
		"description":           t.Description,
		"secret_prefix":         t.SecretPrefix,
		"agent_id":              t.AgentID.String(),
		"action_type":           t.ActionType,
		"message_template":      t.MessageTemplate,
		"action_config":         json.RawMessage(t.ActionConfig),
		"system_prefix":         sysPrefix,
		"enabled":               t.Enabled,
		"max_body_bytes":        t.MaxBodyBytes,
		"rate_limit_per_minute": t.RateLimitPerMinute,
		"ip_allowlist":          t.IPAllowlist,
		"endpoint_path":         "/api/v1/hooks/" + t.ID.String(),
		"created_at":            t.CreatedAt.Time,
		"updated_at":            t.UpdatedAt.Time,
	}
	if t.CreatedBy.Valid {
		m["created_by"] = t.CreatedBy.UUID.String()
	}
	return m
}

func webhookDeliveryPublic(d db.GratiaWebhookDelivery, includeBody bool) map[string]any {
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
	if d.CompletedAt.Valid {
		m["completed_at"] = d.CompletedAt.Time
	}
	if includeBody {
		m["request_headers"] = json.RawMessage(d.RequestHeaders)
		if len(d.RequestBody) > 0 {
			const max = 64 * 1024
			body := d.RequestBody
			if len(body) > max {
				body = body[:max]
			}
			m["request_body"] = string(body)
			m["request_body_truncated"] = len(d.RequestBody) > max
		}
	}
	return m
}

func webhookAgentRunPublic(run db.GratiaAgentRun) map[string]any {
	m := map[string]any{
		"id":       run.ID.String(),
		"agent_id": run.AgentID.String(),
		"status":   run.Status,
	}
	if run.TokensIn.Valid {
		m["tokens_in"] = run.TokensIn.Int32
	}
	if run.TokensOut.Valid {
		m["tokens_out"] = run.TokensOut.Int32
	}
	if run.Error.Valid {
		m["error"] = run.Error.String
	}
	if run.StartedAt.Valid {
		m["started_at"] = run.StartedAt.Time
	}
	if run.CompletedAt.Valid {
		m["completed_at"] = run.CompletedAt.Time
	}
	if len(run.Input) > 0 {
		m["input"] = json.RawMessage(run.Input)
	}
	if len(run.Output) > 0 {
		m["output"] = json.RawMessage(run.Output)
	}
	return m
}

func mergeActionConfig(raw json.RawMessage, systemPrefix string) ([]byte, error) {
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

func mergeActionConfigClearPrefix(raw json.RawMessage) ([]byte, error) {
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

func normalizeIPAllowlist(in []string) ([]string, error) {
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
		return nil, &webhookSimpleError{msg: "invalid ip_allowlist entry: " + s}
	}
	return out, nil
}

type webhookSimpleError struct{ msg string }

func (e *webhookSimpleError) Error() string { return e.msg }
