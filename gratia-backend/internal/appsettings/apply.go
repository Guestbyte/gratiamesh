package appsettings

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"gratia/internal/db"
	"gratia/internal/guardrails"
)

// Patch carries the fields a user can change via PATCH /api/v1/app-settings.
// Pointer fields distinguish "client did not send this key" (nil) from
// "client explicitly sent a value" — including the zero value for the type.
type Patch struct {
	AppDisplayName            *string          `json:"app_display_name"`
	ApplicationLogLevel       *string          `json:"application_log_level"`
	MaxConcurrentUpstream     *int32           `json:"max_concurrent_upstream"`
	MaxConcurrentJobs         *int32           `json:"max_concurrent_jobs"`
	JobRetentionDays          *int32           `json:"job_retention_days"`
	HnswM                     *int32           `json:"hnsw_m"`
	HnswEfConstruction        *int32           `json:"hnsw_ef_construction"`
	HnswEfSearch              *int32           `json:"hnsw_ef_search"`
	HnswPartialMinChunks      *int32           `json:"hnsw_partial_min_chunks"`
	ChatRetentionDays         *int32           `json:"chat_retention_days"`
	UsageRetentionDays        *int32           `json:"usage_retention_days"`
	AuditRetentionDays        *int32           `json:"audit_retention_days"`
	ExportRetentionDays       *int32           `json:"export_retention_days"`
	DefaultChunkSize          *int32           `json:"default_chunk_size"`
	DefaultChunkOverlap       *int32           `json:"default_chunk_overlap"`
	RateLimitEnabled          *bool            `json:"rate_limit_enabled"`
	RateLimitPerMinute        *int32           `json:"rate_limit_per_minute"`
	DashboardStatsHours       *int32           `json:"dashboard_stats_hours"`
	KnowledgeS3MaxObjects     *int32           `json:"knowledge_s3_max_objects"`
	KnowledgeS3MaxEnqueue     *int32           `json:"knowledge_s3_max_enqueue"`
	KnowledgeS3EnqueueBatch   *int32           `json:"knowledge_s3_enqueue_batch"`
	KnowledgeIngestMaxPending *int32           `json:"knowledge_ingest_max_pending"`
	KnowledgeDownloadMaxBytes *int64           `json:"knowledge_download_max_bytes"`
	DefaultUserTokenQuota     *json.RawMessage `json:"default_user_token_quota"`
	DefaultAgentTokenQuota    *json.RawMessage `json:"default_agent_token_quota"`
	DefaultLLMTokenQuota      *json.RawMessage `json:"default_llm_token_quota"`
	TokenQuotaTimezone        *string          `json:"token_quota_timezone"`
	AllowedLLMRegions         *[]string        `json:"allowed_llm_regions"`
	// Extraction (Fase 1 of PLAN_EXTRACTION_INTERNAL.md).
	ExtractionMode       *string          `json:"extraction_mode"`
	ExtractionOCREnabled *bool            `json:"extraction_ocr_enabled"`
	ExtractionOCRLLMID   *json.RawMessage `json:"extraction_ocr_llm_id"`
	ExtractionOCRConfig  *json.RawMessage `json:"extraction_ocr_config"`
	ExtractionMaxBytes   *int64           `json:"extraction_max_bytes"`
	// EntityExtractionLLMID is the global default chat LLM for graph
	// entity extraction (textgraphsvc). Per-collection override:
	// knowledge.graph_config.extraction_llm_id.
	EntityExtractionLLMID *json.RawMessage `json:"entity_extraction_llm_id"`
	// DefaultEvalJudgeLLMID is the global fallback for eval llm_adherence.
	DefaultEvalJudgeLLMID *json.RawMessage `json:"default_eval_judge_llm_id"`
	// EvalHardGateEnabled blocks agent Update (409) when linked suite soft-gate fails.
	EvalHardGateEnabled *bool `json:"eval_hard_gate_enabled"`
	// DataProductBindRequiresPassed rejects agent binds of data products whose contract is failed.
	DataProductBindRequiresPassed *bool `json:"data_product_bind_requires_passed"`
	// EvalOperationalConfig global eval caps (max_cost_usd_per_run, max_concurrency).
	EvalOperationalConfig *json.RawMessage `json:"eval_operational_config"`
	AutoscalingConfig     *json.RawMessage `json:"autoscaling_config"`
	BrandTheme            *json.RawMessage `json:"brand_theme"`
	ShowPoweredBy         *bool            `json:"show_powered_by"`
	// Alerts / SMTP (PLAN_ALERTS MVP).
	SMTPHost               *string          `json:"smtp_host"`
	SMTPPort               *int32           `json:"smtp_port"`
	SMTPTLS                *bool            `json:"smtp_tls"`
	SMTPFrom               *string          `json:"smtp_from"`
	SMTPUsername           *string          `json:"smtp_username"`
	SMTPPassword           *string          `json:"smtp_password"` // write-only; empty clears? omit = keep
	ClearSMTPPassword      *bool            `json:"clear_smtp_password"`
	TokenQuotaWarnPercent  *int32           `json:"token_quota_warn_percent"`
	AlertDefaultRecipients *json.RawMessage `json:"alert_default_recipients"`
	// Alert rules (PLAN_ALERTS D2/D5): fixed pack toggles + params.
	AlertRules *json.RawMessage `json:"alert_rules"`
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

	maxJobs := row.MaxConcurrentJobs
	if maxJobs <= 0 {
		maxJobs = MaxConcurrentJobsDefault
	}
	if p.MaxConcurrentJobs != nil {
		maxJobs = ClampInt32(*p.MaxConcurrentJobs, MaxConcurrentJobsMin, MaxConcurrentJobsMax)
	}

	jobRetention := NormalizeJobRetentionDays(row.JobRetentionDays)
	if p.JobRetentionDays != nil {
		jobRetention = ClampInt32(*p.JobRetentionDays, JobRetentionDaysMin, JobRetentionDaysMax)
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

	downloadMax := row.KnowledgeDownloadMaxBytes
	if downloadMax <= 0 {
		downloadMax = KnowledgeDownloadMaxBytesDefault
	}
	if p.KnowledgeDownloadMaxBytes != nil {
		downloadMax = ClampInt64(*p.KnowledgeDownloadMaxBytes, KnowledgeDownloadMaxBytesMin, KnowledgeDownloadMaxBytesMax)
	}

	userQuota := row.DefaultUserTokenQuota
	agentQuota := row.DefaultAgentTokenQuota
	llmQuota := row.DefaultLLMTokenQuota
	tz := row.TokenQuotaTimezone
	if tz == "" {
		tz = "UTC"
	}
	if p.TokenQuotaTimezone != nil {
		tz = NormalizeTimezone(*p.TokenQuotaTimezone)
	}
	var err error
	if p.DefaultUserTokenQuota != nil {
		userQuota, err = encodeQuota(*p.DefaultUserTokenQuota, tz)
		if err != nil {
			// Apply is pure; invalid quotas are rejected in the handler before Apply.
			userQuota = row.DefaultUserTokenQuota
		}
	}
	if p.DefaultAgentTokenQuota != nil {
		agentQuota, err = encodeQuota(*p.DefaultAgentTokenQuota, tz)
		if err != nil {
			agentQuota = row.DefaultAgentTokenQuota
		}
	}
	if p.DefaultLLMTokenQuota != nil {
		llmQuota, err = encodeQuota(*p.DefaultLLMTokenQuota, tz)
		if err != nil {
			llmQuota = row.DefaultLLMTokenQuota
		}
	}

	extractionMode := row.ExtractionMode
	if p.ExtractionMode != nil {
		extractionMode = NormalizeExtractionMode(*p.ExtractionMode)
	}
	extractionOCREnabled := row.ExtractionOcrEnabled
	if p.ExtractionOCREnabled != nil {
		extractionOCREnabled = *p.ExtractionOCREnabled
	}
	extractionOCRLLM := row.ExtractionOcrLLMID
	if p.ExtractionOCRLLMID != nil {
		extractionOCRLLM = parseNullableUUID(*p.ExtractionOCRLLMID)
	}
	extractionOCRConfig := row.ExtractionOcrConfig
	if p.ExtractionOCRConfig != nil {
		extractionOCRConfig = normalizeJSONB(*p.ExtractionOCRConfig)
	}
	extractionMaxBytes := row.ExtractionMaxBytes
	if p.ExtractionMaxBytes != nil {
		extractionMaxBytes = ClampInt64(*p.ExtractionMaxBytes, ExtractionMaxBytesMin, ExtractionMaxBytesMax)
	}
	entityExtractionLLM := row.EntityExtractionLLMID
	if p.EntityExtractionLLMID != nil {
		entityExtractionLLM = parseNullableUUID(*p.EntityExtractionLLMID)
	}
	defaultEvalJudgeLLM := row.DefaultEvalJudgeLLMID
	if p.DefaultEvalJudgeLLMID != nil {
		defaultEvalJudgeLLM = parseNullableUUID(*p.DefaultEvalJudgeLLMID)
	}

	evalHardGate := row.EvalHardGateEnabled
	if p.EvalHardGateEnabled != nil {
		evalHardGate = *p.EvalHardGateEnabled
	}

	dpBindGate := row.DataProductBindRequiresPassed
	if p.DataProductBindRequiresPassed != nil {
		dpBindGate = *p.DataProductBindRequiresPassed
	}

	autoscalingCfg := row.AutoscalingConfig
	if p.AutoscalingConfig != nil {
		autoscalingCfg = normalizeAutoscalingConfig(*p.AutoscalingConfig)
	}

	brandTheme := row.BrandTheme
	if p.BrandTheme != nil {
		brandTheme = normalizeBrandTheme(*p.BrandTheme)
	}

	showPoweredBy := row.ShowPoweredBy
	if p.ShowPoweredBy != nil {
		showPoweredBy = *p.ShowPoweredBy
	}

	smtpHost := row.SmtpHost
	if p.SMTPHost != nil {
		smtpHost = strings.TrimSpace(*p.SMTPHost)
	}
	smtpPort := row.SmtpPort
	if smtpPort <= 0 {
		smtpPort = 587
	}
	if p.SMTPPort != nil {
		port := *p.SMTPPort
		if port <= 0 {
			port = 587
		}
		if port > 65535 {
			port = 65535
		}
		smtpPort = port
	}
	smtpTLS := row.SmtpTLS
	if p.SMTPTLS != nil {
		smtpTLS = *p.SMTPTLS
	}
	smtpFrom := row.SmtpFrom
	if p.SMTPFrom != nil {
		smtpFrom = strings.TrimSpace(*p.SMTPFrom)
	}
	smtpUser := row.SmtpUsername
	if p.SMTPUsername != nil {
		smtpUser = strings.TrimSpace(*p.SMTPUsername)
	}
	warnPct := row.TokenQuotaWarnPercent
	if warnPct <= 0 {
		warnPct = 80
	}
	if p.TokenQuotaWarnPercent != nil {
		warnPct = *p.TokenQuotaWarnPercent
		if warnPct <= 0 {
			warnPct = 80
		}
		if warnPct >= 100 {
			warnPct = 99
		}
	}
	alertRecipients := row.AlertDefaultRecipients
	if p.AlertDefaultRecipients != nil {
		alertRecipients = normalizeJSONB(*p.AlertDefaultRecipients)
		if len(alertRecipients) == 0 {
			alertRecipients = []byte(`{"roles":["admin"],"emails":[]}`)
		}
	}

	alertRules := row.AlertRules
	if p.AlertRules != nil {
		// Handler normalizes + validates before Apply; here we just carry it.
		alertRules = normalizeJSONB(*p.AlertRules)
		if len(alertRules) == 0 {
			alertRules = []byte(`{}`)
		}
	}

	return db.UpdateAppSettingsParams{
		CurrentEmbeddingModel:     row.CurrentEmbeddingModel,
		PendingEmbeddingModel:     row.PendingEmbeddingModel,
		LogLevel:                  logLevel,
		MaxConcurrentUpstream:     maxUpstream,
		MaxConcurrentJobs:         maxJobs,
		JobRetentionDays:          jobRetention,
		DefaultChunkSize:          chunkSize,
		DefaultChunkOverlap:       chunkOverlap,
		HnswM:                     normalizeHnsw(row.HnswM, p.HnswM, 16, 2, 100),
		HnswEfConstruction:        normalizeHnsw(row.HnswEfConstruction, p.HnswEfConstruction, 64, 4, 400),
		HnswEfSearch:              normalizeHnsw(row.HnswEfSearch, p.HnswEfSearch, 40, 1, 1000),
		HnswPartialMinChunks:      normalizeHnsw(row.HnswPartialMinChunks, p.HnswPartialMinChunks, 5000, 1, 10000000),
		RateLimitEnabled:          rateEnabled,
		RateLimitPerMinute:        ratePerMin,
		BrandingName:              brandingName,
		BrandingLogoURL:           row.BrandingLogoURL,
		LLMProviderDefaults:       row.LLMProviderDefaults,
		DashboardStatsHours:       dashboardHours,
		KnowledgeS3MaxObjects:     s3MaxObj,
		KnowledgeS3MaxEnqueue:     s3MaxEnq,
		KnowledgeS3EnqueueBatch:   s3Batch,
		KnowledgeIngestMaxPending: s3Pending,
		KnowledgeDownloadMaxBytes: downloadMax,
		DefaultUserTokenQuota:     userQuota,
		DefaultAgentTokenQuota:    agentQuota,
		DefaultLLMTokenQuota:      llmQuota,
		TokenQuotaTimezone:        tz,
		ExtractionMode:            extractionMode,
		ExtractionOcrEnabled:      extractionOCREnabled,
		ExtractionOcrLLMID:        extractionOCRLLM,
		ExtractionOcrConfig:       extractionOCRConfig,
		ExtractionMaxBytes:        extractionMaxBytes,
		EntityExtractionLLMID:     entityExtractionLLM,
		DefaultEvalJudgeLLMID:     defaultEvalJudgeLLM,
		EvalHardGateEnabled:       evalHardGate,
		AutoscalingConfig:         autoscalingCfg,
		BrandTheme:                brandTheme,
		ShowPoweredBy:             showPoweredBy,
		SmtpHost:                  smtpHost,
		SmtpPort:                  smtpPort,
		SmtpTLS:                   smtpTLS,
		SmtpFrom:                  smtpFrom,
		SmtpUsername:              smtpUser,
		TokenQuotaWarnPercent:     warnPct,
		SmtpPasswordEnc:           nil, // handler sets when password provided
		AlertDefaultRecipients:    alertRecipients,
		AlertRules:                alertRules,

		DataProductBindRequiresPassed: dpBindGate,
	}
}

// BrandTheme holds the white-label colour/radius tokens for the end-user chat
// (PLAN_END_USER_CHAT P2). Only validated hex colours and a fixed radius enum
// are accepted; free-form CSS is intentionally rejected (OSS MVP).
type BrandTheme struct {
	Primary   string `json:"primary,omitempty"`
	Secondary string `json:"secondary,omitempty"`
	Accent    string `json:"accent,omitempty"`
	Surface   string `json:"surface,omitempty"`
	OnPrimary string `json:"on_primary,omitempty"`
	Radius    string `json:"radius,omitempty"`
}

const (
	brandRadiusSmall = "sm"
	brandRadiusMed   = "md"
	brandRadiusLarge = "lg"
)

var brandThemeDefaults = []byte(`{}`)

// normalizeBrandTheme validates and clamps a submitted brand_theme payload.
// Unknown keys are dropped; unsupported colours/radius fall back to empty so
// the UI uses its built-in default palette.
func normalizeBrandTheme(raw json.RawMessage) []byte {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return brandThemeDefaults
	}
	var in map[string]interface{}
	if err := json.Unmarshal([]byte(s), &in); err != nil {
		return brandThemeDefaults
	}
	out := map[string]interface{}{}
	for _, key := range []string{"primary", "secondary", "accent", "surface", "on_primary"} {
		if c, ok := in[key].(string); ok && validHexColor(c) {
			out[key] = strings.ToLower(c)
		}
	}
	if r, ok := in["radius"].(string); ok {
		switch r {
		case brandRadiusSmall, brandRadiusMed, brandRadiusLarge:
			out["radius"] = r
		}
	}
	b, _ := json.Marshal(out)
	return b
}

func validHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, c := range s[1:] {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func encodeQuota(raw json.RawMessage, defaultTZ string) ([]byte, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	spec, err := guardrails.ParseSpec(raw)
	if err != nil {
		return nil, err
	}
	norm, err := guardrails.NormalizeSpec(spec, defaultTZ)
	if err != nil {
		return nil, err
	}
	return guardrails.SpecToJSON(norm)
}

// NormalizeTimezone returns a valid IANA zone or UTC.
func NormalizeTimezone(tz string) string {
	tz = strings.TrimSpace(tz)
	if tz == "" {
		return "UTC"
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return "UTC"
	}
	return tz
}

// EncodeDefaultQuota validates a settings default quota payload.
func EncodeDefaultQuota(raw json.RawMessage, defaultTZ string) ([]byte, error) {
	return encodeQuota(raw, defaultTZ)
}

// parseNullableUUID accepts either a JSON string with a UUID, the literal
// null (clears the LLM), or empty. Invalid UUIDs return an invalid
// NullUUID so callers see the bad value and reject it upstream. The
// handler is expected to validate before calling Apply.
func parseNullableUUID(raw json.RawMessage) uuid.NullUUID {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return uuid.NullUUID{}
	}
	if u, err := uuid.Parse(strings.Trim(s, `"`)); err == nil {
		return uuid.NullUUID{UUID: u, Valid: true}
	}
	return uuid.NullUUID{}
}

// normalizeJSONB returns the JSONB payload unchanged when non-empty, or
// "{}" when the caller explicitly sent an empty object. nil maps to NULL
// so the column can be cleared.
func normalizeJSONB(raw json.RawMessage) []byte {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return nil
	}
	return []byte(s)
}

func normalizeAutoscalingConfig(raw json.RawMessage) []byte {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		cfg, _ := MarshalAutoscalingDefault()
		return cfg
	}
	// Round-trip through autoscaling.ParseConfig for clamp/defaults.
	return NormalizeAutoscalingRaw([]byte(s))
}
