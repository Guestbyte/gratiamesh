package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/appsettings"
	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/extraction"
)

func init() {
	register("settings.get", actionGetAppSettings)
	register("settings.update", actionUpdateAppSettings)
}

func actionGetAppSettings(ctx context.Context, queries *db.Queries, _ json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	row, err := queries.GetAppSettings(ctx)
	if err != nil {
		return "", fmt.Errorf("settings unavailable: %w", err)
	}
	return encodeJSON(appSettingsView(row))
}

func actionUpdateAppSettings(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		Confirm bool `json:"confirm"`
		appsettings.Patch
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "settings.update"); err != nil {
		return "", err
	}
	if !settingsPatchHasFields(params.Patch) {
		return "", fmt.Errorf("provide at least one settings field to update")
	}

	row, err := queries.GetAppSettings(ctx)
	if err != nil {
		return "", fmt.Errorf("settings unavailable: %w", err)
	}

	tz := row.TokenQuotaTimezone
	if params.TokenQuotaTimezone != nil {
		tz = appsettings.NormalizeTimezone(*params.TokenQuotaTimezone)
	}
	if params.DefaultUserTokenQuota != nil {
		if _, err := appsettings.EncodeDefaultQuota(*params.DefaultUserTokenQuota, tz); err != nil {
			return "", fmt.Errorf("default_user_token_quota: %w", err)
		}
	}
	if params.DefaultAgentTokenQuota != nil {
		if _, err := appsettings.EncodeDefaultQuota(*params.DefaultAgentTokenQuota, tz); err != nil {
			return "", fmt.Errorf("default_agent_token_quota: %w", err)
		}
	}
	if params.DefaultLLMTokenQuota != nil {
		if _, err := appsettings.EncodeDefaultQuota(*params.DefaultLLMTokenQuota, tz); err != nil {
			return "", fmt.Errorf("default_llm_token_quota: %w", err)
		}
	}

	updated, err := queries.UpdateAppSettings(ctx, appsettings.Apply(row, params.Patch))
	if err != nil {
		return "", fmt.Errorf("update settings: %w", err)
	}

	summary := settingsPatchSummary(params.Patch)
	audit.Record(ctx, queries, audit.Event{
		Action:       "update",
		ResourceType: "app_settings",
		ResourceID:   "singleton",
		ResourceName: "app_settings",
		Summary:      summary,
	})
	return encodeJSON(appSettingsView(updated))
}

func appSettingsView(row db.GratiaAppSetting) map[string]any {
	name := appsettings.DefaultAppName
	if row.BrandingName.Valid && strings.TrimSpace(row.BrandingName.String) != "" {
		name = strings.TrimSpace(row.BrandingName.String)
	}
	maxJobs := row.MaxConcurrentJobs
	if maxJobs <= 0 {
		maxJobs = appsettings.MaxConcurrentJobsDefault
	}
	tz := row.TokenQuotaTimezone
	if tz == "" {
		tz = "UTC"
	}
	out := map[string]any{
		"app_display_name":             name,
		"application_log_level":        row.LogLevel,
		"max_concurrent_upstream":      row.MaxConcurrentUpstream,
		"max_concurrent_jobs":          maxJobs,
		"job_retention_days":           appsettings.NormalizeJobRetentionDays(row.JobRetentionDays),
		"default_chunk_size":           row.DefaultChunkSize,
		"default_chunk_overlap":        row.DefaultChunkOverlap,
		"rate_limit_enabled":           row.RateLimitEnabled,
		"rate_limit_per_minute":        row.RateLimitPerMinute,
		"dashboard_stats_hours":        row.DashboardStatsHours,
		"knowledge_s3_max_objects":     row.KnowledgeS3MaxObjects,
		"knowledge_s3_max_enqueue":     row.KnowledgeS3MaxEnqueue,
		"knowledge_s3_enqueue_batch":   row.KnowledgeS3EnqueueBatch,
		"knowledge_ingest_max_pending": row.KnowledgeIngestMaxPending,
		"token_quota_timezone":         tz,
		"extraction_mode":              appsettings.NormalizeExtractionMode(row.ExtractionMode),
		"extraction_ocr_enabled":       row.ExtractionOcrEnabled,
		"extraction_ocr_config":        settingsJSONB(row.ExtractionOcrConfig),
		"extraction_max_bytes":         extraction.ResolveMaxBytes(row),
		"autoscaling_config":           settingsAutoscaling(row),
		"brand_theme":                  settingsJSONB(row.BrandTheme),
		"show_powered_by":              row.ShowPoweredBy,
		"eval_hard_gate_enabled":       row.EvalHardGateEnabled,
	}
	out["data_product_bind_requires_passed"] = row.DataProductBindRequiresPassed
	if q := settingsQuotaAny(row.DefaultUserTokenQuota); q != nil {
		out["default_user_token_quota"] = q
	}
	if q := settingsQuotaAny(row.DefaultAgentTokenQuota); q != nil {
		out["default_agent_token_quota"] = q
	}
	if q := settingsQuotaAny(row.DefaultLLMTokenQuota); q != nil {
		out["default_llm_token_quota"] = q
	}
	if row.ExtractionOcrLLMID.Valid {
		out["extraction_ocr_llm_id"] = row.ExtractionOcrLLMID.UUID.String()
	}
	if row.EntityExtractionLLMID.Valid {
		out["entity_extraction_llm_id"] = row.EntityExtractionLLMID.UUID.String()
	}
	if row.DefaultEvalJudgeLLMID.Valid {
		out["default_eval_judge_llm_id"] = row.DefaultEvalJudgeLLMID.UUID.String()
	}
	return out
}

func settingsQuotaAny(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return v
}

func settingsJSONB(raw []byte) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("{}")
	}
	return json.RawMessage(raw)
}

func settingsAutoscaling(row db.GratiaAppSetting) json.RawMessage {
	if len(row.AutoscalingConfig) == 0 {
		raw, err := appsettings.MarshalAutoscalingDefault()
		if err != nil {
			return json.RawMessage(`{"enabled":false,"dry_run":true}`)
		}
		return json.RawMessage(raw)
	}
	return json.RawMessage(row.AutoscalingConfig)
}

func settingsPatchHasFields(p appsettings.Patch) bool {
	return p.AppDisplayName != nil ||
		p.ApplicationLogLevel != nil ||
		p.MaxConcurrentUpstream != nil ||
		p.MaxConcurrentJobs != nil ||
		p.JobRetentionDays != nil ||
		p.DefaultChunkSize != nil ||
		p.DefaultChunkOverlap != nil ||
		p.RateLimitEnabled != nil ||
		p.RateLimitPerMinute != nil ||
		p.DashboardStatsHours != nil ||
		p.KnowledgeS3MaxObjects != nil ||
		p.KnowledgeS3MaxEnqueue != nil ||
		p.KnowledgeS3EnqueueBatch != nil ||
		p.KnowledgeIngestMaxPending != nil ||
		p.DefaultUserTokenQuota != nil ||
		p.DefaultAgentTokenQuota != nil ||
		p.DefaultLLMTokenQuota != nil ||
		p.TokenQuotaTimezone != nil ||
		p.ExtractionMode != nil ||
		p.ExtractionOCREnabled != nil ||
		p.ExtractionOCRLLMID != nil ||
		p.ExtractionOCRConfig != nil ||
		p.ExtractionMaxBytes != nil ||
		p.EntityExtractionLLMID != nil ||
		p.DefaultEvalJudgeLLMID != nil ||
		p.EvalHardGateEnabled != nil ||
		p.DataProductBindRequiresPassed != nil ||
		p.AutoscalingConfig != nil ||
		p.BrandTheme != nil ||
		p.ShowPoweredBy != nil
}

func settingsPatchSummary(p appsettings.Patch) string {
	keys := make([]string, 0, 8)
	add := func(k string, set bool) {
		if set {
			keys = append(keys, k)
		}
	}
	add("app_display_name", p.AppDisplayName != nil)
	add("application_log_level", p.ApplicationLogLevel != nil)
	add("max_concurrent_upstream", p.MaxConcurrentUpstream != nil)
	add("max_concurrent_jobs", p.MaxConcurrentJobs != nil)
	add("job_retention_days", p.JobRetentionDays != nil)
	add("default_chunk_size", p.DefaultChunkSize != nil)
	add("default_chunk_overlap", p.DefaultChunkOverlap != nil)
	add("rate_limit_enabled", p.RateLimitEnabled != nil)
	add("rate_limit_per_minute", p.RateLimitPerMinute != nil)
	add("dashboard_stats_hours", p.DashboardStatsHours != nil)
	add("knowledge_s3_limits", p.KnowledgeS3MaxObjects != nil || p.KnowledgeS3MaxEnqueue != nil || p.KnowledgeS3EnqueueBatch != nil || p.KnowledgeIngestMaxPending != nil)
	add("default_user_token_quota", p.DefaultUserTokenQuota != nil)
	add("default_agent_token_quota", p.DefaultAgentTokenQuota != nil)
	add("default_llm_token_quota", p.DefaultLLMTokenQuota != nil)
	add("token_quota_timezone", p.TokenQuotaTimezone != nil)
	add("extraction", p.ExtractionMode != nil || p.ExtractionOCREnabled != nil || p.ExtractionOCRLLMID != nil || p.ExtractionOCRConfig != nil || p.ExtractionMaxBytes != nil || p.EntityExtractionLLMID != nil)
	add("default_eval_judge_llm_id", p.DefaultEvalJudgeLLMID != nil)
	add("eval_hard_gate_enabled", p.EvalHardGateEnabled != nil)
	add("data_product_bind_requires_passed", p.DataProductBindRequiresPassed != nil)
	add("autoscaling_config", p.AutoscalingConfig != nil)
	add("brand_theme", p.BrandTheme != nil)
	add("show_powered_by", p.ShowPoweredBy != nil)
	if len(keys) == 0 {
		return "updated app settings"
	}
	return "updated " + strings.Join(keys, ", ")
}
