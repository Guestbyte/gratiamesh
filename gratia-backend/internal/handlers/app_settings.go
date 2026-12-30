package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"gratia/internal/alerts"
	"gratia/internal/appsettings"
	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/cryptoenvelope"
	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/extraction"
	"gratia/internal/httpx"
	"gratia/internal/jobs"
	"gratia/internal/llmgateway"
	"gratia/internal/llmutil"
	"gratia/internal/rbac"
	"gratia/internal/retention"
	"gratia/internal/secretskek"

	"github.com/google/uuid"
)

// AppSettingsResponse mirrors v1 field names used by the settings UI.
type AppSettingsResponse struct {
	AppDisplayName            string `json:"app_display_name"`
	ApplicationLogLevel       string `json:"application_log_level"`
	MaxConcurrentUpstream     int32  `json:"max_concurrent_upstream"`
	MaxConcurrentJobs         int32  `json:"max_concurrent_jobs"`
	JobRetentionDays          int32  `json:"job_retention_days"`
	HnswM                     int32  `json:"hnsw_m"`
	HnswEfConstruction        int32  `json:"hnsw_ef_construction"`
	HnswEfSearch              int32  `json:"hnsw_ef_search"`
	HnswPartialMinChunks      int32  `json:"hnsw_partial_min_chunks"`
	ChatRetentionDays         int32  `json:"chat_retention_days"`
	UsageRetentionDays        int32  `json:"usage_retention_days"`
	AuditRetentionDays        int32  `json:"audit_retention_days"`
	ExportRetentionDays       int32  `json:"export_retention_days"`
	DataSealActive            bool   `json:"data_seal_active"`
	DataSealMode              string `json:"data_seal_mode"`
	VaultKEKActive            bool   `json:"vault_kek_active"`
	VaultKEKMode              string `json:"vault_kek_mode"`
	VaultKEKCurrentID         string `json:"vault_kek_current_id,omitempty"`
	DefaultChunkSize          int32  `json:"default_chunk_size"`
	DefaultChunkOverlap       int32  `json:"default_chunk_overlap"`
	RateLimitEnabled          bool   `json:"rate_limit_enabled"`
	RateLimitPerMinute        int32  `json:"rate_limit_per_minute"`
	DashboardStatsHours       int32  `json:"dashboard_stats_hours"`
	KnowledgeS3MaxObjects     int32  `json:"knowledge_s3_max_objects"`
	KnowledgeS3MaxEnqueue     int32  `json:"knowledge_s3_max_enqueue"`
	KnowledgeS3EnqueueBatch   int32  `json:"knowledge_s3_enqueue_batch"`
	KnowledgeIngestMaxPending int32  `json:"knowledge_ingest_max_pending"`
	KnowledgeDownloadMaxBytes int64  `json:"knowledge_download_max_bytes"`
	DefaultUserTokenQuota     any    `json:"default_user_token_quota,omitempty"`
	DefaultAgentTokenQuota    any    `json:"default_agent_token_quota,omitempty"`
	DefaultLLMTokenQuota      any    `json:"default_llm_token_quota,omitempty"`
	TokenQuotaTimezone        string `json:"token_quota_timezone"`
	AvatarURL                 string `json:"avatar_url,omitempty"`
	AvatarStorage             string `json:"avatar_storage,omitempty"`
	// Extraction (Fase 1 of PLAN_EXTRACTION_INTERNAL.md).
	ExtractionMode        string          `json:"extraction_mode"`
	ExtractionOCREnabled  bool            `json:"extraction_ocr_enabled"`
	ExtractionOCRLLMID    string          `json:"extraction_ocr_llm_id,omitempty"`
	ExtractionOCRConfig   json.RawMessage `json:"extraction_ocr_config"`
	ExtractionMaxBytes    int64           `json:"extraction_max_bytes"`
	EntityExtractionLLMID string          `json:"entity_extraction_llm_id,omitempty"`
	DefaultEvalJudgeLLMID string          `json:"default_eval_judge_llm_id,omitempty"`
	EvalHardGateEnabled   bool            `json:"eval_hard_gate_enabled"`
	EvalOperationalConfig json.RawMessage `json:"eval_operational_config"`
	AutoscalingConfig     json.RawMessage `json:"autoscaling_config"`
	BrandTheme            json.RawMessage `json:"brand_theme,omitempty"`
	ShowPoweredBy         bool            `json:"show_powered_by"`
	AllowedLLMRegions     []string        `json:"allowed_llm_regions"`
	// Alerts / SMTP (password never returned).
	SMTPHost               string          `json:"smtp_host"`
	SMTPPort               int32           `json:"smtp_port"`
	SMTPTLS                bool            `json:"smtp_tls"`
	SMTPFrom               string          `json:"smtp_from"`
	SMTPUsername           string          `json:"smtp_username"`
	SMTPConfigured         bool            `json:"smtp_configured"`
	HasSMTPPassword        bool            `json:"has_smtp_password"`
	TokenQuotaWarnPercent  int32           `json:"token_quota_warn_percent"`
	AlertDefaultRecipients json.RawMessage `json:"alert_default_recipients"`
	// Alert rules (PLAN_ALERTS D2/D5): fixed pack toggles + params.
	AlertRules json.RawMessage `json:"alert_rules"`
	// DataProductBindRequiresPassed: reject agent binds of data products with a failed contract.
	DataProductBindRequiresPassed bool `json:"data_product_bind_requires_passed"`
	// BifrostMirrorRequired is true when at least one enabled provider uses upstream=bifrost.
	BifrostMirrorRequired bool `json:"bifrost_mirror_required"`
}

func appSettingsFromRow(row db.GratiaAppSetting) AppSettingsResponse {
	name := appsettings.DefaultAppName
	if row.BrandingName.Valid && strings.TrimSpace(row.BrandingName.String) != "" {
		name = strings.TrimSpace(row.BrandingName.String)
	}
	resp := AppSettingsResponse{
		AppDisplayName:        name,
		ApplicationLogLevel:   row.LogLevel,
		MaxConcurrentUpstream: row.MaxConcurrentUpstream,
		MaxConcurrentJobs: func() int32 {
			if row.MaxConcurrentJobs > 0 {
				return row.MaxConcurrentJobs
			}
			return appsettings.MaxConcurrentJobsDefault
		}(),
		JobRetentionDays:          appsettings.NormalizeJobRetentionDays(row.JobRetentionDays),
		HnswM:                     row.HnswM,
		HnswEfConstruction:        row.HnswEfConstruction,
		HnswEfSearch:              row.HnswEfSearch,
		HnswPartialMinChunks:      row.HnswPartialMinChunks,
		DefaultChunkSize:          row.DefaultChunkSize,
		DefaultChunkOverlap:       row.DefaultChunkOverlap,
		RateLimitEnabled:          row.RateLimitEnabled,
		RateLimitPerMinute:        row.RateLimitPerMinute,
		DashboardStatsHours:       row.DashboardStatsHours,
		KnowledgeS3MaxObjects:     row.KnowledgeS3MaxObjects,
		KnowledgeS3MaxEnqueue:     row.KnowledgeS3MaxEnqueue,
		KnowledgeS3EnqueueBatch:   row.KnowledgeS3EnqueueBatch,
		KnowledgeIngestMaxPending: row.KnowledgeIngestMaxPending,
		KnowledgeDownloadMaxBytes: appsettings.ResolveKnowledgeDownloadMaxBytes(row),
		DefaultUserTokenQuota:     tokenQuotaAPI(row.DefaultUserTokenQuota),
		DefaultAgentTokenQuota:    tokenQuotaAPI(row.DefaultAgentTokenQuota),
		DefaultLLMTokenQuota:      tokenQuotaAPI(row.DefaultLLMTokenQuota),
		TokenQuotaTimezone:        row.TokenQuotaTimezone,
		ExtractionMode:            appsettings.NormalizeExtractionMode(row.ExtractionMode),
		ExtractionOCREnabled:      row.ExtractionOcrEnabled,
		ExtractionOCRConfig:       emptyJSONB(row.ExtractionOcrConfig),
		ExtractionMaxBytes:        extraction.ResolveMaxBytes(row),
		AutoscalingConfig:         autoscalingConfigFromRow(row),
		BrandTheme:                emptyJSONB(row.BrandTheme),
		ShowPoweredBy:             row.ShowPoweredBy,
		EvalHardGateEnabled:       row.EvalHardGateEnabled,
		EvalOperationalConfig:     emptyJSONB(row.EvalOperationalConfig),
		SMTPHost:                  row.SmtpHost,
		SMTPPort: func() int32 {
			if row.SmtpPort > 0 {
				return row.SmtpPort
			}
			return 587
		}(),
		SMTPTLS:         row.SmtpTLS,
		SMTPFrom:        row.SmtpFrom,
		SMTPUsername:    row.SmtpUsername,
		SMTPConfigured:  strings.TrimSpace(row.SmtpHost) != "" && strings.TrimSpace(row.SmtpFrom) != "",
		HasSMTPPassword: len(row.SmtpPasswordEnc) > 0,
		TokenQuotaWarnPercent: func() int32 {
			if row.TokenQuotaWarnPercent > 0 {
				return row.TokenQuotaWarnPercent
			}
			return 80
		}(),
		AlertDefaultRecipients: emptyJSONB(row.AlertDefaultRecipients),
		AlertRules:             emptyJSONB(row.AlertRules),
	}
	resp.DataProductBindRequiresPassed = row.DataProductBindRequiresPassed
	if row.ExtractionOcrLLMID.Valid {
		resp.ExtractionOCRLLMID = row.ExtractionOcrLLMID.UUID.String()
	}
	if row.EntityExtractionLLMID.Valid {
		resp.EntityExtractionLLMID = row.EntityExtractionLLMID.UUID.String()
	}
	if row.DefaultEvalJudgeLLMID.Valid {
		resp.DefaultEvalJudgeLLMID = row.DefaultEvalJudgeLLMID.UUID.String()
	}
	if resp.TokenQuotaTimezone == "" {
		resp.TokenQuotaTimezone = "UTC"
	}
	if hasBrandingAvatar(row) {
		resp.AvatarURL = publicBrandingAvatarPath
		if row.BrandingAvatarStorageKey.Valid && row.BrandingAvatarStorageKey.String != "" {
			resp.AvatarStorage = "s3"
		} else {
			resp.AvatarStorage = "database"
		}
	} else {
		// Embedded Grati default (docs/brand/images/grati-favicon-source.png).
		resp.AvatarURL = publicBrandingAvatarPath
		resp.AvatarStorage = "default"
	}
	return resp
}

func autoscalingConfigFromRow(row db.GratiaAppSetting) json.RawMessage {
	if len(row.AutoscalingConfig) == 0 {
		raw, err := appsettings.MarshalAutoscalingDefault()
		if err != nil {
			return json.RawMessage(`{"enabled":false,"dry_run":true}`)
		}
		return json.RawMessage(raw)
	}
	return json.RawMessage(row.AutoscalingConfig)
}

// emptyJSONB returns the row payload as RawMessage, defaulting to "{}"
// so the UI always sees a valid JSON object (Postgres stores "{}" by
// default per migration 00033).
func emptyJSONB(raw []byte) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("{}")
	}
	return json.RawMessage(raw)
}

// hasBrandingAvatar reports whether the row carries a usable avatar — either
// stored in S3-compatible object storage (storage_key set) or inlined in the
// database (mime + data both present). Used by both app_settings.go and
// branding.go.
func hasBrandingAvatar(row db.GratiaAppSetting) bool {
	if row.BrandingAvatarStorageKey.Valid && strings.TrimSpace(row.BrandingAvatarStorageKey.String) != "" {
		return true
	}
	if !row.BrandingAvatarMime.Valid || strings.TrimSpace(row.BrandingAvatarMime.String) == "" {
		return false
	}
	return len(row.BrandingAvatarData) > 0
}

// requireAdmin loads the caller and requires ui.admin_access (route middleware
// enforces fine-grained codes; this helper remains for handler-level checks).
func requireAdmin(w http.ResponseWriter, r *http.Request, queries *db.Queries) (db.GratiaUser, bool) {
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return db.GratiaUser{}, false
	}
	id, err := uuid.Parse(userID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user")
		return db.GratiaUser{}, false
	}
	user, err := queries.GetUserByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "user not found")
		return db.GratiaUser{}, false
	}
	ok, err := rbac.Shared(queries).HasPermission(r.Context(), id, rbac.PermUIAdminAccess)
	if err != nil || !ok {
		httpx.WriteError(w, http.StatusForbidden, "admin required")
		return db.GratiaUser{}, false
	}
	return user, true
}

func GetAppSettings(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	row, err := queries.GetAppSettings(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "settings unavailable")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(decorateAppSettings(r.Context(), queries, appSettingsFromRow(row)))
}

func PatchAppSettings(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}

	var patch appsettings.Patch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	row, err := queries.GetAppSettings(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "settings unavailable")
		return
	}

	tz := row.TokenQuotaTimezone
	if patch.TokenQuotaTimezone != nil {
		tz = appsettings.NormalizeTimezone(*patch.TokenQuotaTimezone)
	}
	if patch.DefaultUserTokenQuota != nil {
		if _, err := appsettings.EncodeDefaultQuota(*patch.DefaultUserTokenQuota, tz); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if patch.DefaultAgentTokenQuota != nil {
		if _, err := appsettings.EncodeDefaultQuota(*patch.DefaultAgentTokenQuota, tz); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if patch.DefaultLLMTokenQuota != nil {
		if _, err := appsettings.EncodeDefaultQuota(*patch.DefaultLLMTokenQuota, tz); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	if patch.AlertRules != nil {
		norm, err := alerts.NormalizeAlertRules(*patch.AlertRules)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		raw := json.RawMessage(norm)
		patch.AlertRules = &raw
	}

	params := appsettings.Apply(row, patch)
	if patch.SMTPPassword != nil && strings.TrimSpace(*patch.SMTPPassword) != "" {
		enc, encErr := alerts.EncryptSMTPPassword(strings.TrimSpace(*patch.SMTPPassword))
		if encErr != nil {
			httpx.WriteError(w, http.StatusBadRequest, "cannot seal smtp password: "+encErr.Error())
			return
		}
		params.SmtpPasswordEnc = enc
	}

	updated, err := queries.UpdateAppSettings(r.Context(), params)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/app_settings", err)
		return
	}

	if row.DataProductBindRequiresPassed != updated.DataProductBindRequiresPassed {
		audit.Record(r.Context(), queries, audit.Event{
			Action: "settings.data_product_bind_gate", ResourceType: "app_settings",
			Summary: "changed data_product_bind_requires_passed",
			Detail:  map[string]any{"to": updated.DataProductBindRequiresPassed},
		})
	}

	if patch.EvalOperationalConfig != nil {
		norm, nerr := eval.NormalizeOperationalConfigJSON(*patch.EvalOperationalConfig)
		if nerr != nil {
			httpx.WriteError(w, http.StatusBadRequest, nerr.Error())
			return
		}
		if _, serr := queries.SetEvalOperationalConfig(r.Context(), norm); serr != nil {
			httpx.WriteInternalError(w, "handlers/app_settings", serr)
			return
		}
		updated, err = queries.GetAppSettings(r.Context())
		if err != nil {
			httpx.WriteInternalError(w, "handlers/app_settings", err)
			return
		}
	}

	if err := applyRetentionPatch(r.Context(), queries, patch); err != nil {
		httpx.WriteInternalError(w, "handlers/app_settings", err)
		return
	}
	if patch.AllowedLLMRegions != nil {
		norm := llmutil.NormalizeRegions(*patch.AllowedLLMRegions)
		if norm == nil {
			norm = []string{}
		}
		if _, rerr := queries.UpdateAllowedLLMRegions(r.Context(), norm); rerr != nil {
			httpx.WriteInternalError(w, "handlers/app_settings", rerr)
			return
		}
		audit.Record(r.Context(), queries, audit.Event{
			Action: "settings.allowed_llm_regions", ResourceType: "app_settings",
			Summary: "updated allowed LLM regions",
			Detail:  map[string]any{"allowed_llm_regions": norm},
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(decorateAppSettings(r.Context(), queries, appSettingsFromRow(updated)))
}

func decorateAppSettings(ctx context.Context, queries *db.Queries, resp AppSettingsResponse) AppSettingsResponse {
	st := cryptoenvelope.CurrentStatus()
	resp.DataSealActive = st.Active
	resp.DataSealMode = st.Mode
	vk := secretskek.CurrentStatus()
	resp.VaultKEKActive = vk.Active
	resp.VaultKEKMode = vk.Mode
	resp.VaultKEKCurrentID = vk.CurrentID
	if row, err := queries.GetDataRetention(ctx); err == nil {
		resp.ChatRetentionDays = row.ChatDays
		resp.UsageRetentionDays = row.UsageDays
		resp.AuditRetentionDays = row.AuditDays
		resp.ExportRetentionDays = row.ExportDays
	}
	if ok, err := llmgateway.AnyProviderRequiresBifrost(ctx, queries); err == nil {
		resp.BifrostMirrorRequired = ok
	}
	if regions, err := queries.GetAllowedLLMRegions(ctx); err == nil {
		if regions == nil {
			regions = []string{}
		}
		resp.AllowedLLMRegions = regions
	}
	return resp
}

func applyRetentionPatch(ctx context.Context, queries *db.Queries, patch appsettings.Patch) error {
	if patch.ChatRetentionDays == nil && patch.UsageRetentionDays == nil && patch.AuditRetentionDays == nil && patch.ExportRetentionDays == nil {
		return nil
	}
	current, err := queries.GetDataRetention(ctx)
	if err != nil {
		return err
	}
	chat, usage, auditDays, exportDays := current.ChatDays, current.UsageDays, current.AuditDays, current.ExportDays
	if patch.ChatRetentionDays != nil {
		chat = retention.ClampDays(*patch.ChatRetentionDays)
	}
	if patch.UsageRetentionDays != nil {
		usage = retention.ClampDays(*patch.UsageRetentionDays)
	}
	if patch.AuditRetentionDays != nil {
		auditDays = retention.ClampDays(*patch.AuditRetentionDays)
	}
	if patch.ExportRetentionDays != nil {
		exportDays = retention.ClampDays(*patch.ExportRetentionDays)
	}
	_, err = queries.UpdateDataRetention(ctx, db.UpdateDataRetentionParams{
		ChatDays: chat, UsageDays: usage, AuditDays: auditDays, ExportDays: exportDays,
	})
	return err
}

// PostRebuildHNSW enqueues a background rebuild of the partial HNSW indexes.
func PostRebuildHNSW(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	if err := jobs.Enqueue(r.Context(), queries, jobs.KindRebuildHNSW, map[string]string{}, 1); err != nil {
		httpx.WriteInternalError(w, "handlers/app_settings", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]bool{"enqueued": true})
}
