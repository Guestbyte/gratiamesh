// Package configbundle builds portable configuration snapshots (definitions only).
// See docs/CONFIG_IMPORT_EXPORT_PLAN.md — Epic A: export builder + scope + mode A.
package configbundle

import "time"

const (
	SchemaVersion = 1
	BundleRoot    = "gratia-bundle-v1"
)

// SecretsMode controls how secrets are written into the bundle (Epic A = omit).
type SecretsMode string

const (
	SecretsOmit      SecretsMode = "omit"
	SecretsEncrypted SecretsMode = "encrypted_payload" // Epic B
)

// ResourceType is a top-level scope key.
type ResourceType string

const (
	TypeAppSettings    ResourceType = "app_settings"
	TypeLLMs           ResourceType = "llms"
	TypeAgents         ResourceType = "agents"
	TypeTools          ResourceType = "tools"
	TypeToolGroups     ResourceType = "tool_groups"
	TypeMCPServers     ResourceType = "mcp_servers"
	TypeSandboxes      ResourceType = "sandboxes"
	TypeKnowledge      ResourceType = "knowledge"
	TypeDatasources    ResourceType = "datasources"
	TypeDataRetrievers ResourceType = "data_retrievers"
	TypeDataProducts   ResourceType = "data_products"
	TypeGlossary       ResourceType = "glossary"
	TypeOAuthClients   ResourceType = "oauth_clients"
)

// AllResourceTypes is the portable exportable configuration catalog.
var AllResourceTypes = []ResourceType{
	TypeAppSettings,
	TypeLLMs,
	TypeAgents,
	TypeTools,
	TypeToolGroups,
	TypeMCPServers,
	TypeSandboxes,
	TypeKnowledge,
	TypeDatasources,
	TypeDataRetrievers,
	TypeDataProducts,
	TypeGlossary,
	TypeOAuthClients,
}

// Scope selects which definitions to include in an export.
type Scope struct {
	Include             []ResourceType      `json:"include,omitempty" yaml:"include,omitempty"`
	Exclude             []ResourceType      `json:"exclude,omitempty" yaml:"exclude,omitempty"`
	Filters             map[string][]string `json:"filters,omitempty" yaml:"filters,omitempty"`
	IncludeDependencies bool                `json:"include_dependencies" yaml:"include_dependencies"`
	// IncludeSystemPlatform exports gm_* tools and is_system tool groups (default false).
	IncludeSystemPlatform bool `json:"include_system_platform,omitempty" yaml:"include_system_platform,omitempty"`
}

// Manifest is the root of a packed bundle.
type Manifest struct {
	Version        int                    `yaml:"version" json:"version"`
	GratiaVersion  string                 `yaml:"gratia_version,omitempty" json:"gratia_version,omitempty"`
	Name           string                 `yaml:"name,omitempty" json:"name,omitempty"`
	Description    string                 `yaml:"description,omitempty" json:"description,omitempty"`
	SecretsMode    SecretsMode            `yaml:"secrets_mode" json:"secrets_mode"`
	Scope          Scope                  `yaml:"scope" json:"scope"`
	Components     ManifestComponents     `yaml:"components" json:"components"`
	ImportDefaults map[string]interface{} `yaml:"import_defaults,omitempty" json:"import_defaults,omitempty"`
}

// ManifestComponents lists relative paths inside the tar.
type ManifestComponents struct {
	AppSettings    string   `yaml:"app_settings,omitempty" json:"app_settings,omitempty"`
	LLMs           []string `yaml:"llms,omitempty" json:"llms,omitempty"`
	Agents         []string `yaml:"agents,omitempty" json:"agents,omitempty"`
	Tools          []string `yaml:"tools,omitempty" json:"tools,omitempty"`
	ToolGroups     []string `yaml:"tool_groups,omitempty" json:"tool_groups,omitempty"`
	MCPServers     []string `yaml:"mcp_servers,omitempty" json:"mcp_servers,omitempty"`
	Sandboxes      []string `yaml:"sandboxes,omitempty" json:"sandboxes,omitempty"`
	Knowledge      []string `yaml:"knowledge,omitempty" json:"knowledge,omitempty"`
	Datasources    []string `yaml:"datasources,omitempty" json:"datasources,omitempty"`
	DataRetrievers []string `yaml:"data_retrievers,omitempty" json:"data_retrievers,omitempty"`
	DataProducts   []string `yaml:"data_products,omitempty" json:"data_products,omitempty"`
	Glossary       []string `yaml:"glossary,omitempty" json:"glossary,omitempty"`
	OAuthClients   []string `yaml:"oauth_clients,omitempty" json:"oauth_clients,omitempty"`
}

// Meta is generated at export time (not round-tripped as source of truth).
type Meta struct {
	ExportedAt    time.Time   `yaml:"exported_at" json:"exported_at"`
	SchemaVersion int         `yaml:"schema_version" json:"schema_version"`
	SecretsMode   SecretsMode `yaml:"secrets_mode" json:"secrets_mode"`
	SHA256        string      `yaml:"sha256,omitempty" json:"sha256,omitempty"`
	Source        string      `yaml:"source,omitempty" json:"source,omitempty"`
}

// Bundle is the in-memory representation of an export.
type Bundle struct {
	Manifest       Manifest
	Meta           Meta
	AppSettings    *AppSettingsDef
	LLMs           []LLMDef
	Agents         []AgentDef
	Tools          []ToolDef
	ToolGroups     []ToolGroupDef
	MCPServers     []MCPServerDef
	Sandboxes      []SandboxDef
	Knowledge      []KnowledgeDef
	Datasources    []DatasourceDef
	DataRetrievers []DataRetrieverDef
	DataProducts   []DataProductDef
	Glossary       []GlossaryDef
	OAuthClients   []OAuthClientDef
}

// AppSettingsDef is the singleton settings snapshot (no avatar BYTEA).
type AppSettingsDef struct {
	LogLevel                  string                 `yaml:"log_level" json:"log_level"`
	MaxConcurrentUpstream     int32                  `yaml:"max_concurrent_upstream" json:"max_concurrent_upstream"`
	DefaultChunkSize          int32                  `yaml:"default_chunk_size" json:"default_chunk_size"`
	DefaultChunkOverlap       int32                  `yaml:"default_chunk_overlap" json:"default_chunk_overlap"`
	HnswM                     int32                  `yaml:"hnsw_m" json:"hnsw_m"`
	HnswEfConstruction        int32                  `yaml:"hnsw_ef_construction" json:"hnsw_ef_construction"`
	HnswEfSearch              int32                  `yaml:"hnsw_ef_search" json:"hnsw_ef_search"`
	RateLimitEnabled          bool                   `yaml:"rate_limit_enabled" json:"rate_limit_enabled"`
	RateLimitPerMinute        int32                  `yaml:"rate_limit_per_minute" json:"rate_limit_per_minute"`
	BrandingName              string                 `yaml:"branding_name,omitempty" json:"branding_name,omitempty"`
	BrandingLogoURL           string                 `yaml:"branding_logo_url,omitempty" json:"branding_logo_url,omitempty"`
	CurrentEmbeddingModel     string                 `yaml:"current_embedding_model,omitempty" json:"current_embedding_model,omitempty"`
	DashboardStatsHours       int32                  `yaml:"dashboard_stats_hours,omitempty" json:"dashboard_stats_hours,omitempty"`
	KnowledgeS3MaxObjects     int32                  `yaml:"knowledge_s3_max_objects,omitempty" json:"knowledge_s3_max_objects,omitempty"`
	KnowledgeS3MaxEnqueue     int32                  `yaml:"knowledge_s3_max_enqueue,omitempty" json:"knowledge_s3_max_enqueue,omitempty"`
	KnowledgeS3EnqueueBatch   int32                  `yaml:"knowledge_s3_enqueue_batch,omitempty" json:"knowledge_s3_enqueue_batch,omitempty"`
	KnowledgeIngestMaxPending int32                  `yaml:"knowledge_ingest_max_pending,omitempty" json:"knowledge_ingest_max_pending,omitempty"`
	TokenQuotaTimezone        string                 `yaml:"token_quota_timezone,omitempty" json:"token_quota_timezone,omitempty"`
	ExtractionMode            string                 `yaml:"extraction_mode,omitempty" json:"extraction_mode,omitempty"`
	ExtractionOcrEnabled      bool                   `yaml:"extraction_ocr_enabled,omitempty" json:"extraction_ocr_enabled,omitempty"`
	ExtractionMaxBytes        int64                  `yaml:"extraction_max_bytes,omitempty" json:"extraction_max_bytes,omitempty"`
	MaxConcurrentJobs         int32                  `yaml:"max_concurrent_jobs,omitempty" json:"max_concurrent_jobs,omitempty"`
	JobRetentionDays          int32                  `yaml:"job_retention_days,omitempty" json:"job_retention_days,omitempty"`
	ShowPoweredBy             bool                   `yaml:"show_powered_by,omitempty" json:"show_powered_by,omitempty"`
	DefaultUserTokenQuota     map[string]interface{} `yaml:"default_user_token_quota,omitempty" json:"default_user_token_quota,omitempty"`
	DefaultAgentTokenQuota    map[string]interface{} `yaml:"default_agent_token_quota,omitempty" json:"default_agent_token_quota,omitempty"`
	DefaultLLMTokenQuota      map[string]interface{} `yaml:"default_llm_token_quota,omitempty" json:"default_llm_token_quota,omitempty"`
	BrandTheme                map[string]interface{} `yaml:"brand_theme,omitempty" json:"brand_theme,omitempty"`
	AutoscalingConfig         map[string]interface{} `yaml:"autoscaling_config,omitempty" json:"autoscaling_config,omitempty"`
	LLMProviderDefaults       map[string]interface{} `yaml:"llm_provider_defaults,omitempty" json:"llm_provider_defaults,omitempty"`
	SetupCompletedAt          string                 `yaml:"setup_completed_at,omitempty" json:"setup_completed_at,omitempty"`
	SetupIntent                   map[string]interface{} `yaml:"setup_intent,omitempty" json:"setup_intent,omitempty"`
	EvalHardGateEnabled           *bool                  `yaml:"eval_hard_gate_enabled,omitempty" json:"eval_hard_gate_enabled,omitempty"`
	TokenQuotaWarnPercent         int32                  `yaml:"token_quota_warn_percent,omitempty" json:"token_quota_warn_percent,omitempty"`
	AlertDefaultRecipients        []string               `yaml:"alert_default_recipients,omitempty" json:"alert_default_recipients,omitempty"`
	AlertRules                    map[string]interface{} `yaml:"alert_rules,omitempty" json:"alert_rules,omitempty"`
	ModelPrices                   map[string]interface{} `yaml:"model_prices,omitempty" json:"model_prices,omitempty"`
	MemoryConfig                  map[string]interface{} `yaml:"memory_config,omitempty" json:"memory_config,omitempty"`
	RuntimeConfig                 map[string]interface{} `yaml:"runtime_config,omitempty" json:"runtime_config,omitempty"`
	EvalOperationalConfig         map[string]interface{} `yaml:"eval_operational_config,omitempty" json:"eval_operational_config,omitempty"`
	BifrostBreakerConfig          map[string]interface{} `yaml:"bifrost_breaker_config,omitempty" json:"bifrost_breaker_config,omitempty"`
	HnswPartialMinChunks          int32                  `yaml:"hnsw_partial_min_chunks,omitempty" json:"hnsw_partial_min_chunks,omitempty"`
	KnowledgeDownloadMaxBytes     int64                  `yaml:"knowledge_download_max_bytes,omitempty" json:"knowledge_download_max_bytes,omitempty"`
	DataProductBindRequiresPassed *bool                  `yaml:"data_product_bind_requires_passed,omitempty" json:"data_product_bind_requires_passed,omitempty"`
}

// LLMDef is a portable LLM definition (api_key omitted in mode A).
type LLMDef struct {
	Name            string                 `yaml:"name" json:"name"`
	Provider        string                 `yaml:"provider" json:"provider"`
	ModelName       string                 `yaml:"model_name" json:"model_name"`
	BaseURL         string                 `yaml:"base_url,omitempty" json:"base_url,omitempty"`
	Enabled         bool                   `yaml:"enabled" json:"enabled"`
	MaxInputTokens  *int32                 `yaml:"max_input_tokens,omitempty" json:"max_input_tokens,omitempty"`
	MaxOutputTokens *int32                 `yaml:"max_output_tokens,omitempty" json:"max_output_tokens,omitempty"`
	Temperature     *float64               `yaml:"temperature,omitempty" json:"temperature,omitempty"`
	ReasoningEffort string                 `yaml:"reasoning_effort,omitempty" json:"reasoning_effort,omitempty"`
	Extra           map[string]interface{} `yaml:"extra,omitempty" json:"extra,omitempty"`
	TokenQuota      map[string]interface{} `yaml:"token_quota,omitempty" json:"token_quota,omitempty"`
	HasAPIKey       bool                   `yaml:"has_api_key,omitempty" json:"has_api_key,omitempty"`
	APIKey          string                 `yaml:"api_key,omitempty" json:"api_key,omitempty"` // only mode C
}

// AgentDef is a portable agent (refs by logical name).
type AgentDef struct {
	Indicator           string                 `yaml:"indicator" json:"indicator"`
	Name                string                 `yaml:"name" json:"name"`
	AgentType           string                 `yaml:"agent_type" json:"agent_type"`
	SystemPrompt        string                 `yaml:"system_prompt,omitempty" json:"system_prompt,omitempty"`
	Description         string                 `yaml:"description,omitempty" json:"description,omitempty"`
	Enabled             bool                   `yaml:"enabled" json:"enabled"`
	LLMName             string                 `yaml:"llm,omitempty" json:"llm,omitempty"`
	Knowledge           []string               `yaml:"knowledge,omitempty" json:"knowledge,omitempty"`
	Tools               []string               `yaml:"tools,omitempty" json:"tools,omitempty"`
	ToolGroups          []string               `yaml:"tool_groups,omitempty" json:"tool_groups,omitempty"`
	ChatMemoryLimit     int32                  `yaml:"chat_memory_limit,omitempty" json:"chat_memory_limit,omitempty"`
	Temperature         *float64               `yaml:"temperature,omitempty" json:"temperature,omitempty"`
	RagMode             string                 `yaml:"rag_mode,omitempty" json:"rag_mode,omitempty"`
	RequireRagCitation  bool                   `yaml:"require_rag_citation,omitempty" json:"require_rag_citation,omitempty"`
	ReasoningEffort     string                 `yaml:"reasoning_effort,omitempty" json:"reasoning_effort,omitempty"`
	OrchestrationConfig map[string]interface{} `yaml:"orchestration_config,omitempty" json:"orchestration_config,omitempty"`
	TokenQuota          map[string]interface{} `yaml:"token_quota,omitempty" json:"token_quota,omitempty"`
	RunBudget           map[string]interface{} `yaml:"run_budget,omitempty" json:"run_budget,omitempty"`
	ContextPolicy        map[string]interface{} `yaml:"context_policy,omitempty" json:"context_policy,omitempty"`
	CostCenter           string                 `yaml:"cost_center,omitempty" json:"cost_center,omitempty"`
	StreamResponses      *bool                  `yaml:"stream_responses,omitempty" json:"stream_responses,omitempty"`
	ShowExecutionSteps   *bool                  `yaml:"show_execution_steps,omitempty" json:"show_execution_steps,omitempty"`
	RequireLiteralQuotes bool                   `yaml:"require_literal_quotes,omitempty" json:"require_literal_quotes,omitempty"`
	PiiPolicy            string                 `yaml:"pii_policy,omitempty" json:"pii_policy,omitempty"`
	ToolHitl             map[string]interface{} `yaml:"tool_hitl,omitempty" json:"tool_hitl,omitempty"`
	ToolPolicy           map[string]interface{} `yaml:"tool_policy,omitempty" json:"tool_policy,omitempty"`
	OutputSchema         map[string]interface{} `yaml:"output_schema,omitempty" json:"output_schema,omitempty"`
	SandboxConfig        map[string]interface{} `yaml:"sandbox_config,omitempty" json:"sandbox_config,omitempty"`
	DataProducts         []string               `yaml:"data_products,omitempty" json:"data_products,omitempty"`
	Glossary             []string               `yaml:"glossary,omitempty" json:"glossary,omitempty"`
}

// ToolDef is a portable tool.
type ToolDef struct {
	Name        string                 `yaml:"name" json:"name"`
	ToolType    string                 `yaml:"tool_type" json:"tool_type"`
	Description string                 `yaml:"description,omitempty" json:"description,omitempty"`
	Enabled     bool                   `yaml:"enabled" json:"enabled"`
	Group       string                 `yaml:"group,omitempty" json:"group,omitempty"` // group slug
	Tags        []string               `yaml:"tags,omitempty" json:"tags,omitempty"`
	Config      map[string]interface{} `yaml:"config,omitempty" json:"config,omitempty"`
	HasSecret   bool                   `yaml:"has_secret,omitempty" json:"has_secret,omitempty"`
}

// ToolGroupDef is a portable tool group.
type ToolGroupDef struct {
	Name        string `yaml:"name" json:"name"`
	Slug        string `yaml:"slug" json:"slug"`
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	IsSystem    bool   `yaml:"is_system,omitempty" json:"is_system,omitempty"`
}

// MCPServerDef is a portable MCP server.
type MCPServerDef struct {
	Name      string                 `yaml:"name" json:"name"`
	URL       string                 `yaml:"url" json:"url"`
	Enabled   bool                   `yaml:"enabled" json:"enabled"`
	Config    map[string]interface{} `yaml:"config,omitempty" json:"config,omitempty"`
	HasSecret bool                   `yaml:"has_secret,omitempty" json:"has_secret,omitempty"`
}

// SandboxCommandDef is nested under SandboxDef.
type SandboxCommandDef struct {
	Name                string                 `yaml:"name" json:"name"`
	Description         string                 `yaml:"description,omitempty" json:"description,omitempty"`
	InputSchema         map[string]interface{} `yaml:"input_schema,omitempty" json:"input_schema,omitempty"`
	OutputSchema        map[string]interface{} `yaml:"output_schema,omitempty" json:"output_schema,omitempty"`
	SourceCode          string                 `yaml:"source_code" json:"source_code"`
	SourceLanguage      string                 `yaml:"source_language,omitempty" json:"source_language,omitempty"`
	Enabled             bool                   `yaml:"enabled" json:"enabled"`
	ExecutionTimeoutSec int32                  `yaml:"execution_timeout_sec,omitempty" json:"execution_timeout_sec,omitempty"`
}

// SandboxDef is a portable sandbox + commands (no published_snapshot / runtime URLs by default).
type SandboxDef struct {
	Name            string                 `yaml:"name" json:"name"`
	RuntimeLanguage string                 `yaml:"runtime_language" json:"runtime_language"`
	MCPServerName   string                 `yaml:"mcp_server,omitempty" json:"mcp_server,omitempty"`
	Config          map[string]interface{} `yaml:"config,omitempty" json:"config,omitempty"`
	Commands        []SandboxCommandDef    `yaml:"commands,omitempty" json:"commands,omitempty"`
}

// KnowledgeDef is collection config only (no chunks/docs/embeddings).
type KnowledgeDef struct {
	Slug                       string                 `yaml:"slug,omitempty" json:"slug,omitempty"`
	Name                       string                 `yaml:"name" json:"name"`
	Description                string                 `yaml:"description,omitempty" json:"description,omitempty"`
	SourceType                 string                 `yaml:"source_type" json:"source_type"`
	S3Prefix                   string                 `yaml:"s3_prefix,omitempty" json:"s3_prefix,omitempty"`
	S3Bucket                   string                 `yaml:"s3_bucket,omitempty" json:"s3_bucket,omitempty"`
	S3ConnectionMode           string                 `yaml:"s3_connection_mode,omitempty" json:"s3_connection_mode,omitempty"`
	DatasourceName             string                 `yaml:"datasource,omitempty" json:"datasource,omitempty"`
	EmbeddingLLM               string                 `yaml:"embedding_llm,omitempty" json:"embedding_llm,omitempty"`
	SyncSchedule               string                 `yaml:"sync_schedule,omitempty" json:"sync_schedule,omitempty"`
	DriveConnectionMode        string                 `yaml:"drive_connection_mode,omitempty" json:"drive_connection_mode,omitempty"`
	DriveFolderID              string                 `yaml:"drive_folder_id,omitempty" json:"drive_folder_id,omitempty"`
	GitConnectionMode          string                 `yaml:"git_connection_mode,omitempty" json:"git_connection_mode,omitempty"`
	GitPathPrefix              string                 `yaml:"git_path_prefix,omitempty" json:"git_path_prefix,omitempty"`
	GitBranch                  string                 `yaml:"git_branch,omitempty" json:"git_branch,omitempty"`
	Microsoft365ConnectionMode string                 `yaml:"microsoft365_connection_mode,omitempty" json:"microsoft365_connection_mode,omitempty"`
	Microsoft365FolderPath     string                 `yaml:"microsoft365_folder_path,omitempty" json:"microsoft365_folder_path,omitempty"`
	Microsoft365FilePattern    string                 `yaml:"microsoft365_file_pattern,omitempty" json:"microsoft365_file_pattern,omitempty"`
	Microsoft365Recursive      bool                   `yaml:"microsoft365_recursive,omitempty" json:"microsoft365_recursive,omitempty"`
	Microsoft365SiteID         string                 `yaml:"microsoft365_site_id,omitempty" json:"microsoft365_site_id,omitempty"`
	Microsoft365DriveID        string                 `yaml:"microsoft365_drive_id,omitempty" json:"microsoft365_drive_id,omitempty"`
	ExtractionMode             string                 `yaml:"extraction_mode,omitempty" json:"extraction_mode,omitempty"`
	ExtractionOcrMode          string                 `yaml:"extraction_ocr_mode,omitempty" json:"extraction_ocr_mode,omitempty"`
	DiscoveryProfile           string                 `yaml:"discovery_profile,omitempty" json:"discovery_profile,omitempty"`
	GraphWriteEnabled          bool                   `yaml:"graph_write_enabled,omitempty" json:"graph_write_enabled,omitempty"`
	GraphConfig                map[string]interface{} `yaml:"graph_config,omitempty" json:"graph_config,omitempty"`
	S3InlineConfig             map[string]interface{} `yaml:"s3_inline_config,omitempty" json:"s3_inline_config,omitempty"`
	DriveInlineConfig          map[string]interface{} `yaml:"drive_inline_config,omitempty" json:"drive_inline_config,omitempty"`
	GitInlineConfig            map[string]interface{} `yaml:"git_inline_config,omitempty" json:"git_inline_config,omitempty"`
	WebInlineConfig            map[string]interface{} `yaml:"web_inline_config,omitempty" json:"web_inline_config,omitempty"`
	Microsoft365InlineConfig   map[string]interface{} `yaml:"microsoft365_inline_config,omitempty" json:"microsoft365_inline_config,omitempty"`
	HasSecret                  bool                   `yaml:"has_secret,omitempty" json:"has_secret,omitempty"`
}

// DatasourceDef is a portable datasource (secrets redacted in mode A).
type DatasourceDef struct {
	Slug      string                 `yaml:"slug,omitempty" json:"slug,omitempty"`
	Name      string                 `yaml:"name" json:"name"`
	Kind      string                 `yaml:"kind" json:"kind"`
	Config    map[string]interface{} `yaml:"config,omitempty" json:"config,omitempty"`
	HasSecret bool                   `yaml:"has_secret,omitempty" json:"has_secret,omitempty"`
}

// DataRetrieverDef links datasource → knowledge by name.
type DataRetrieverDef struct {
	Name                string   `yaml:"name" json:"name"`
	Type                string   `yaml:"type" json:"type"`
	Datasource          string   `yaml:"datasource" json:"datasource"`
	Knowledge           string   `yaml:"knowledge" json:"knowledge"`
	ContentColumns      []string `yaml:"content_columns,omitempty" json:"content_columns,omitempty"`
	Incremental         bool     `yaml:"incremental,omitempty" json:"incremental,omitempty"`
	Enabled             bool     `yaml:"enabled" json:"enabled"`
	SQLQuery            string   `yaml:"sql_query,omitempty" json:"sql_query,omitempty"`
	IncrementalSQLQuery string   `yaml:"incremental_sql_query,omitempty" json:"incremental_sql_query,omitempty"`
	FolderPath          string   `yaml:"folder_path,omitempty" json:"folder_path,omitempty"`
	FilePattern         string   `yaml:"file_pattern,omitempty" json:"file_pattern,omitempty"`
	Recursive           bool     `yaml:"recursive,omitempty" json:"recursive,omitempty"`
	CronExpression      string   `yaml:"cron_expression,omitempty" json:"cron_expression,omitempty"`
}


// DataProductKnowledgeLinkDef links a Data Product to a Knowledge collection (hybrid RAG / extraction).
type DataProductKnowledgeLinkDef struct {
	Knowledge            string                 `yaml:"knowledge" json:"knowledge"`
	MaterializeOnReindex bool                   `yaml:"materialize_on_reindex,omitempty" json:"materialize_on_reindex,omitempty"`
	ExtractConfig        map[string]interface{} `yaml:"extract_config,omitempty" json:"extract_config,omitempty"`
}

// DataProductDef is a portable Gold Data Product contract (definitions only, no record rows).
type DataProductDef struct {
	Name              string                        `yaml:"name" json:"name"`
	DisplayName       string                        `yaml:"display_name,omitempty" json:"display_name,omitempty"`
	Description       string                        `yaml:"description,omitempty" json:"description,omitempty"`
	Version           string                        `yaml:"version,omitempty" json:"version,omitempty"`
	Status            string                        `yaml:"status,omitempty" json:"status,omitempty"`
	Kind              string                        `yaml:"kind,omitempty" json:"kind,omitempty"`
	OwnerFunction     string                        `yaml:"owner_function,omitempty" json:"owner_function,omitempty"`
	Formula           string                        `yaml:"formula,omitempty" json:"formula,omitempty"`
	Grain             string                        `yaml:"grain,omitempty" json:"grain,omitempty"`
	Anchors           interface{}                   `yaml:"anchors,omitempty" json:"anchors,omitempty"`
	SourceType        string                        `yaml:"source_type,omitempty" json:"source_type,omitempty"`
	Datasource        string                        `yaml:"datasource,omitempty" json:"datasource,omitempty"`
	SourceConfig      map[string]interface{}        `yaml:"source_config,omitempty" json:"source_config,omitempty"`
	Knowledge         string                        `yaml:"knowledge,omitempty" json:"knowledge,omitempty"`
	KnowledgeSources  []DataProductKnowledgeLinkDef `yaml:"knowledge_sources,omitempty" json:"knowledge_sources,omitempty"`
	PiiHandling       string                        `yaml:"pii_handling,omitempty" json:"pii_handling,omitempty"`
	QualityRules      interface{}                   `yaml:"quality_rules,omitempty" json:"quality_rules,omitempty"`
	AttributeSchema   interface{}                   `yaml:"attribute_schema,omitempty" json:"attribute_schema,omitempty"`
	RecordsEnabled    bool                          `yaml:"records_enabled,omitempty" json:"records_enabled,omitempty"`
	ProductKey        string                        `yaml:"product_key,omitempty" json:"product_key,omitempty"`
	ConsumptionPolicy string                        `yaml:"consumption_policy,omitempty" json:"consumption_policy,omitempty"`
	FailClosed        bool                          `yaml:"fail_closed,omitempty" json:"fail_closed,omitempty"`
	HasSecret         bool                          `yaml:"has_secret,omitempty" json:"has_secret,omitempty"`
}

// GlossaryDef is a portable Gold Glossary term definition.
type GlossaryDef struct {
	Term          string   `yaml:"term" json:"term"`
	Definition    string   `yaml:"definition" json:"definition"`
	Synonyms      []string `yaml:"synonyms,omitempty" json:"synonyms,omitempty"`
	Context       string   `yaml:"context,omitempty" json:"context,omitempty"`
	Knowledge     string   `yaml:"knowledge,omitempty" json:"knowledge,omitempty"`
	DataProduct   string   `yaml:"data_product,omitempty" json:"data_product,omitempty"`
	OwnerFunction string   `yaml:"owner_function,omitempty" json:"owner_function,omitempty"`
	Status        string   `yaml:"status,omitempty" json:"status,omitempty"`
}

// OAuthClientDef is a portable OAuth2/PKCE client definition (no secrets stored).
type OAuthClientDef struct {
	ClientID       string   `yaml:"client_id" json:"client_id"`
	Name           string   `yaml:"name" json:"name"`
	RedirectURIs   []string `yaml:"redirect_uris" json:"redirect_uris"`
	AllowedOrigins []string `yaml:"allowed_origins,omitempty" json:"allowed_origins,omitempty"`
	AllowedScopes  []string `yaml:"allowed_scopes,omitempty" json:"allowed_scopes,omitempty"`
	IsPublic       bool     `yaml:"is_public" json:"is_public"`
	Enabled        bool     `yaml:"enabled" json:"enabled"`
}
