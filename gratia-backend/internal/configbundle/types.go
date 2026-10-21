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
	TypeDataAgents     ResourceType = "data_agents"
)

// AllResourceTypes is the MVP exportable catalog (gold catalog excluded — D12).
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
	TypeDataAgents,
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
	DataAgents     []string `yaml:"data_agents,omitempty" json:"data_agents,omitempty"`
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
	DataAgents     []DataAgentDef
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
	SetupIntent               map[string]interface{} `yaml:"setup_intent,omitempty" json:"setup_intent,omitempty"`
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
	ContextPolicy       map[string]interface{} `yaml:"context_policy,omitempty" json:"context_policy,omitempty"`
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

// DataAgentDef is a portable data agent.
type DataAgentDef struct {
	Indicator          string                 `yaml:"indicator" json:"indicator"`
	Name               string                 `yaml:"name" json:"name"`
	Description        string                 `yaml:"description,omitempty" json:"description,omitempty"`
	SourceType         string                 `yaml:"source_type" json:"source_type"`
	SourceConfig       map[string]interface{} `yaml:"source_config,omitempty" json:"source_config,omitempty"`
	LLMName            string                 `yaml:"llm,omitempty" json:"llm,omitempty"`
	SQLValidatorConfig map[string]interface{} `yaml:"sql_validator_config,omitempty" json:"sql_validator_config,omitempty"`
	Enabled            bool                   `yaml:"enabled" json:"enabled"`
	HasSecret          bool                   `yaml:"has_secret,omitempty" json:"has_secret,omitempty"`
}
