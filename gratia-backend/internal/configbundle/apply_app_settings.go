package configbundle

import (
	"context"
	"encoding/json"
	"fmt"
	"gratia/internal/db"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func applyAppSettings(ctx context.Context, q *db.Queries, def *AppSettingsDef) error {
	row, err := q.GetAppSettings(ctx)
	if err != nil {
		return fmt.Errorf("app_settings: %w", err)
	}
	evalHardGate := row.EvalHardGateEnabled
	if def.EvalHardGateEnabled != nil {
		evalHardGate = *def.EvalHardGateEnabled
	}
	dpBindPassed := row.DataProductBindRequiresPassed
	if def.DataProductBindRequiresPassed != nil {
		dpBindPassed = *def.DataProductBindRequiresPassed
	}
	hnswPartial := row.HnswPartialMinChunks
	if def.HnswPartialMinChunks > 0 {
		hnswPartial = def.HnswPartialMinChunks
	}
	dlMaxBytes := row.KnowledgeDownloadMaxBytes
	if def.KnowledgeDownloadMaxBytes > 0 {
		dlMaxBytes = def.KnowledgeDownloadMaxBytes
	}
	warnPct := row.TokenQuotaWarnPercent
	if def.TokenQuotaWarnPercent > 0 {
		warnPct = def.TokenQuotaWarnPercent
	}
	var alertRecipients []byte
	if def.AlertDefaultRecipients != nil {
		if b, merr := json.Marshal(def.AlertDefaultRecipients); merr == nil {
			alertRecipients = b
		}
	}
	var alertRules []byte
	if def.AlertRules != nil {
		alertRules = mapJSON(def.AlertRules)
	}
	params := db.UpdateAppSettingsParams{
		CurrentEmbeddingModel:         textOrNull(def.CurrentEmbeddingModel),
		PendingEmbeddingModel:         row.PendingEmbeddingModel,
		LogLevel:                      def.LogLevel,
		MaxConcurrentUpstream:         def.MaxConcurrentUpstream,
		DefaultChunkSize:              def.DefaultChunkSize,
		DefaultChunkOverlap:           def.DefaultChunkOverlap,
		HnswM:                         def.HnswM,
		HnswEfConstruction:            def.HnswEfConstruction,
		HnswEfSearch:                  def.HnswEfSearch,
		HnswPartialMinChunks:          hnswPartial,
		RateLimitEnabled:              def.RateLimitEnabled,
		RateLimitPerMinute:            def.RateLimitPerMinute,
		BrandingName:                  textOrNull(def.BrandingName),
		BrandingLogoURL:               textOrNull(def.BrandingLogoURL),
		LLMProviderDefaults:           mapJSON(def.LLMProviderDefaults),
		DashboardStatsHours:           def.DashboardStatsHours,
		KnowledgeS3MaxObjects:         def.KnowledgeS3MaxObjects,
		KnowledgeS3MaxEnqueue:         def.KnowledgeS3MaxEnqueue,
		KnowledgeS3EnqueueBatch:       def.KnowledgeS3EnqueueBatch,
		KnowledgeIngestMaxPending:     def.KnowledgeIngestMaxPending,
		KnowledgeDownloadMaxBytes:     dlMaxBytes,
		DefaultUserTokenQuota:         mapJSON(def.DefaultUserTokenQuota),
		DefaultAgentTokenQuota:        mapJSON(def.DefaultAgentTokenQuota),
		DefaultLLMTokenQuota:          mapJSON(def.DefaultLLMTokenQuota),
		TokenQuotaTimezone:            def.TokenQuotaTimezone,
		ExtractionMode:                def.ExtractionMode,
		ExtractionOcrEnabled:          def.ExtractionOcrEnabled,
		ExtractionOcrLLMID:            row.ExtractionOcrLLMID,
		ExtractionOcrConfig:           row.ExtractionOcrConfig,
		ExtractionMaxBytes:            def.ExtractionMaxBytes,
		MaxConcurrentJobs:             def.MaxConcurrentJobs,
		JobRetentionDays:              def.JobRetentionDays,
		AutoscalingConfig:             mapJSON(def.AutoscalingConfig),
		BrandTheme:                    mapJSON(def.BrandTheme),
		ShowPoweredBy:                 def.ShowPoweredBy,
		EntityExtractionLLMID:         row.EntityExtractionLLMID,
		DefaultEvalJudgeLLMID:         row.DefaultEvalJudgeLLMID,
		EvalHardGateEnabled:           evalHardGate,
		SmtpHost:                      row.SmtpHost,
		SmtpPort:                      row.SmtpPort,
		SmtpTLS:                       row.SmtpTLS,
		SmtpFrom:                      row.SmtpFrom,
		SmtpUsername:                  row.SmtpUsername,
		TokenQuotaWarnPercent:         warnPct,
		AlertDefaultRecipients:        alertRecipients,
		AlertRules:                    alertRules,
		DataProductBindRequiresPassed: dpBindPassed,
	}
	if params.LogLevel == "" {
		params.LogLevel = row.LogLevel
	}
	if params.TokenQuotaTimezone == "" {
		params.TokenQuotaTimezone = row.TokenQuotaTimezone
	}
	if params.ExtractionMode == "" {
		params.ExtractionMode = row.ExtractionMode
	}
	if _, err = q.UpdateAppSettings(ctx, params); err != nil {
		return err
	}
	if def.MemoryConfig != nil {
		merged := mergePreservedSecrets(def.MemoryConfig, BytesToMap(row.MemoryConfig))
		if err := q.UpdateMemoryConfig(ctx, mapJSON(merged)); err != nil {
			return fmt.Errorf("app_settings memory_config: %w", err)
		}
	}
	if db.Pool != nil {
		if def.ModelPrices != nil {
			if _, err := db.Pool.Exec(ctx, "UPDATE gratia.app_settings SET model_prices = $1::jsonb, updated_at = now()", mapJSON(def.ModelPrices)); err != nil {
				return fmt.Errorf("app_settings model_prices: %w", err)
			}
		}
		if def.RuntimeConfig != nil {
			if _, err := db.Pool.Exec(ctx, "UPDATE gratia.app_settings SET runtime_config = $1::jsonb, updated_at = now()", mapJSON(def.RuntimeConfig)); err != nil {
				return fmt.Errorf("app_settings runtime_config: %w", err)
			}
		}
		if def.EvalOperationalConfig != nil {
			if _, err := db.Pool.Exec(ctx, "UPDATE gratia.app_settings SET eval_operational_config = $1::jsonb, updated_at = now()", mapJSON(def.EvalOperationalConfig)); err != nil {
				return fmt.Errorf("app_settings eval_operational_config: %w", err)
			}
		}
		if def.BifrostBreakerConfig != nil {
			if _, err := db.Pool.Exec(ctx, "UPDATE gratia.app_settings SET bifrost_breaker_config = $1::jsonb, updated_at = now()", mapJSON(def.BifrostBreakerConfig)); err != nil {
				return fmt.Errorf("app_settings bifrost_breaker_config: %w", err)
			}
		}
	}
	if def.SetupCompletedAt == "" && def.SetupIntent == nil {
		return nil
	}
	completed := row.SetupCompletedAt
	if def.SetupCompletedAt != "" {
		if t, terr := time.Parse(time.RFC3339, def.SetupCompletedAt); terr == nil {
			completed = pgtype.Timestamptz{Time: t, Valid: true}
		} else {
			completed = pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
		}
	}
	intent := row.SetupIntent
	if def.SetupIntent != nil {
		intent = mapJSON(def.SetupIntent)
	}
	return q.SaveSetupState(ctx, db.SaveSetupStateParams{
		SetupCompletedAt: completed,
		SetupIntent:      intent,
	})
}

// mergePreservedSecrets copies incoming and restores any secret/*_enc key from
// existing when omitted or blank in incoming so imports never wipe target secrets.
func mergePreservedSecrets(incoming, existing map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(incoming))
	for k, v := range incoming {
		out[k] = v
	}
	for k, v := range existing {
		if !isSecretKey(k) {
			continue
		}
		cur, exists := out[k]
		if !exists || cur == nil {
			out[k] = v
			continue
		}
		if str, ok := cur.(string); ok && str == "" {
			out[k] = v
		}
	}
	return out
}
