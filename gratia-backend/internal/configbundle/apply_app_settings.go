package configbundle

import (
	"context"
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
	params := db.UpdateAppSettingsParams{
		CurrentEmbeddingModel:     textOrNull(def.CurrentEmbeddingModel),
		PendingEmbeddingModel:     row.PendingEmbeddingModel,
		LogLevel:                  def.LogLevel,
		MaxConcurrentUpstream:     def.MaxConcurrentUpstream,
		DefaultChunkSize:          def.DefaultChunkSize,
		DefaultChunkOverlap:       def.DefaultChunkOverlap,
		HnswM:                     def.HnswM,
		HnswEfConstruction:        def.HnswEfConstruction,
		HnswEfSearch:              def.HnswEfSearch,
		HnswPartialMinChunks:      row.HnswPartialMinChunks,
		RateLimitEnabled:          def.RateLimitEnabled,
		RateLimitPerMinute:        def.RateLimitPerMinute,
		BrandingName:              textOrNull(def.BrandingName),
		BrandingLogoURL:           textOrNull(def.BrandingLogoURL),
		LLMProviderDefaults:       mapJSON(def.LLMProviderDefaults),
		DashboardStatsHours:       def.DashboardStatsHours,
		KnowledgeS3MaxObjects:     def.KnowledgeS3MaxObjects,
		KnowledgeS3MaxEnqueue:     def.KnowledgeS3MaxEnqueue,
		KnowledgeS3EnqueueBatch:   def.KnowledgeS3EnqueueBatch,
		KnowledgeIngestMaxPending: def.KnowledgeIngestMaxPending,
		KnowledgeDownloadMaxBytes: row.KnowledgeDownloadMaxBytes,
		DefaultUserTokenQuota:     mapJSON(def.DefaultUserTokenQuota),
		DefaultAgentTokenQuota:    mapJSON(def.DefaultAgentTokenQuota),
		DefaultLLMTokenQuota:      mapJSON(def.DefaultLLMTokenQuota),
		TokenQuotaTimezone:        def.TokenQuotaTimezone,
		ExtractionMode:            def.ExtractionMode,
		ExtractionOcrEnabled:      def.ExtractionOcrEnabled,
		ExtractionOcrLLMID:        row.ExtractionOcrLLMID,
		ExtractionOcrConfig:       row.ExtractionOcrConfig,
		ExtractionMaxBytes:        def.ExtractionMaxBytes,
		MaxConcurrentJobs:         def.MaxConcurrentJobs,
		JobRetentionDays:          def.JobRetentionDays,
		AutoscalingConfig:         mapJSON(def.AutoscalingConfig),
		BrandTheme:                mapJSON(def.BrandTheme),
		ShowPoweredBy:             def.ShowPoweredBy,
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
	_, err = q.UpdateAppSettings(ctx, params)
	if err != nil {
		return err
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
