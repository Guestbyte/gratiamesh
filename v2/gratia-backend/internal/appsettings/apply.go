package appsettings

import (
	"github.com/jackc/pgx/v5/pgtype"

	"gratia/internal/db"
)

// Patch carries the fields a user can change via PATCH /api/v1/app-settings.
// Pointer fields distinguish "client did not send this key" (nil) from
// "client explicitly sent a value" — including the zero value for the type.
type Patch struct {
	AppDisplayName        *string `json:"app_display_name"`
	ApplicationLogLevel   *string `json:"application_log_level"`
	MaxConcurrentUpstream *int32  `json:"max_concurrent_upstream"`
	DefaultChunkSize      *int32  `json:"default_chunk_size"`
	DefaultChunkOverlap   *int32  `json:"default_chunk_overlap"`
	RateLimitEnabled      *bool   `json:"rate_limit_enabled"`
	RateLimitPerMinute    *int32  `json:"rate_limit_per_minute"`
	DashboardStatsHours   *int32  `json:"dashboard_stats_hours"`
	KnowledgeS3MaxObjects *int32 `json:"knowledge_s3_max_objects"`
	KnowledgeS3MaxEnqueue *int32 `json:"knowledge_s3_max_enqueue"`
	KnowledgeS3EnqueueBatch *int32 `json:"knowledge_s3_enqueue_batch"`
	KnowledgeIngestMaxPending *int32 `json:"knowledge_ingest_max_pending"`
}

// Apply merges a Patch onto the current row and returns the sqlc params for
// UpdateAppSettings. Fields not present in the patch fall through unchanged
// from the row; values present are normalised and clamped to the documented
// bounds. The function is pure and never touches the database.
func Apply(row db.GratiaAppSetting, p Patch) db.UpdateAppSettingsParams {
	brandingName := row.BrandingName
	if p.AppDisplayName != nil {
		brandingName = pgtype.Text{String: NormalizeAppName(*p.AppDisplayName), Valid: true}
	}

	logLevel := row.LogLevel
	if p.ApplicationLogLevel != nil {
		logLevel = NormalizeLogLevel(*p.ApplicationLogLevel)
	}

	maxUpstream := row.MaxConcurrentUpstream
	if p.MaxConcurrentUpstream != nil {
		maxUpstream = ClampInt32(*p.MaxConcurrentUpstream, MaxConcurrentUpstreamMin, MaxConcurrentUpstreamMax)
	}

	chunkSize := row.DefaultChunkSize
	if p.DefaultChunkSize != nil {
		chunkSize = ClampInt32(*p.DefaultChunkSize, ChunkSizeMin, ChunkSizeMax)
	}

	chunkOverlap := row.DefaultChunkOverlap
	if p.DefaultChunkOverlap != nil {
		chunkOverlap = ClampInt32(*p.DefaultChunkOverlap, ChunkOverlapMin, ChunkOverlapMax)
	}

	rateEnabled := row.RateLimitEnabled
	if p.RateLimitEnabled != nil {
		rateEnabled = *p.RateLimitEnabled
	}

	ratePerMin := row.RateLimitPerMinute
	if p.RateLimitPerMinute != nil {
		ratePerMin = ClampInt32(*p.RateLimitPerMinute, RatePerMinuteMin, RatePerMinuteMax)
	}

	dashboardHours := row.DashboardStatsHours
	if p.DashboardStatsHours != nil {
		dashboardHours = ClampInt32(*p.DashboardStatsHours, DashboardStatsHoursMin, DashboardStatsHoursMax)
	}

	s3MaxObj, s3MaxEnq, s3Batch, s3Pending := ClampS3SyncLimitsFields(
		p.KnowledgeS3MaxObjects,
		p.KnowledgeS3MaxEnqueue,
		p.KnowledgeS3EnqueueBatch,
		p.KnowledgeIngestMaxPending,
		row,
	)

	return db.UpdateAppSettingsParams{
		CurrentEmbeddingModel: row.CurrentEmbeddingModel,
		PendingEmbeddingModel: row.PendingEmbeddingModel,
		LogLevel:              logLevel,
		MaxConcurrentUpstream: maxUpstream,
		DefaultChunkSize:      chunkSize,
		DefaultChunkOverlap:   chunkOverlap,
		HnswM:                 row.HnswM,
		HnswEfConstruction:    row.HnswEfConstruction,
		HnswEfSearch:          row.HnswEfSearch,
		RateLimitEnabled:      rateEnabled,
		RateLimitPerMinute:    ratePerMin,
		BrandingName:          brandingName,
		BrandingLogoURL:       row.BrandingLogoURL,
		LLMProviderDefaults:   row.LLMProviderDefaults,
		DashboardStatsHours:   dashboardHours,
		KnowledgeS3MaxObjects: s3MaxObj,
		KnowledgeS3MaxEnqueue: s3MaxEnq,
		KnowledgeS3EnqueueBatch: s3Batch,
		KnowledgeIngestMaxPending: s3Pending,
	}
}
