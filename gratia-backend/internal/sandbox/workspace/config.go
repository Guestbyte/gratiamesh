package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"gratia/internal/sandbox/egressproxy"
)

const (
	TemplateDefault    = "default"
	TemplateGeneral    = "general"     // legacy Phase 1 alias -> TemplateDefault
	TemplatePythonData = "python-data" // legacy Phase 1 alias -> TemplateDefault

	NetworkModeNone     = "none"
	NetworkModeInternet = "internet"

	LifecycleConversation = "conversation"
	LifecyclePersistent   = "persistent"

	DefaultMaxSnapshotBytes      int64 = 256 * 1024 * 1024 // 256 MB
	DefaultSnapshotRetentionDays int   = 30

	ApprovalBalanced = "balanced"
	ApprovalStrict   = "strict"

	DefaultImage = "docker.io/guestbyte/gratiamesh-agent-sandbox:0.42.0"
)

// NormalizeTemplate maps empty and legacy Phase 1 template names (general, python-data) to default.
func NormalizeTemplate(tpl string) string {
	switch strings.ToLower(strings.TrimSpace(tpl)) {
	case "", TemplateDefault, TemplateGeneral, TemplatePythonData:
		return TemplateDefault
	default:
		return strings.TrimSpace(tpl)
	}
}

// Config is stored in gratia.agents.sandbox_config (and versioned in agent_versions).
type Config struct {
	Enabled      bool          `json:"enabled"`
	Template     string        `json:"template,omitempty"`
	Lifecycle    string        `json:"lifecycle,omitempty"`
	Network      NetworkConfig `json:"network,omitempty"`
	ApprovalMode string        `json:"approval_mode,omitempty"`
	Sources      SourcesConfig `json:"sources,omitempty"`
	Limits       LimitsConfig  `json:"limits,omitempty"`
}

type NetworkConfig struct {
	Mode string `json:"mode,omitempty"` // "none" (default) or "internet" (requires admin internet_enabled)
}

type SourcesConfig struct {
	Attachments    bool     `json:"attachments"`
	MyDocuments    bool     `json:"my_documents"`
	KnowledgeIDs   []string `json:"knowledge_ids,omitempty"`
	DataProductIDs []string `json:"data_product_ids,omitempty"`
}

type LimitsConfig struct {
	CommandTimeoutSeconds int `json:"command_timeout_seconds,omitempty"`
	IdleMinutes           int `json:"idle_minutes,omitempty"`
}

// RoleQuota defines per-user daily active minutes and persistent storage limits (0 = unlimited).
type RoleQuota struct {
	DailyActiveMinutes int   `json:"daily_active_minutes,omitempty"`
	MaxPersistentBytes int64 `json:"max_persistent_bytes,omitempty"`
}

// PricingConfig defines optional admin rates to estimate sandbox compute and storage costs.
type PricingConfig struct {
	Currency   string  `json:"currency,omitempty"`
	PerHour    float64 `json:"per_hour,omitempty"`
	PerGBMonth float64 `json:"per_gb_month,omitempty"`
}

// GlobalSettings is stored in gratia.app_settings.agent_sandbox_settings.
type GlobalSettings struct {
	Enabled                  bool              `json:"enabled"`
	EmergencyStop            bool              `json:"emergency_stop"`
	InternetEnabled          bool              `json:"internet_enabled"`
	EgressAllowlist          []string          `json:"egress_allowlist,omitempty"`
	MaxConcurrent            int               `json:"max_concurrent"`
	MaxPerUser               int               `json:"max_per_user"`
	DefaultIdleMinutes       int               `json:"default_idle_minutes"`
	MaxTTLMinutes            int               `json:"max_ttl_minutes"`
	MaxCommandTimeoutSeconds int               `json:"max_command_timeout_seconds"`
	CPULimit                 string            `json:"cpu_limit,omitempty"`
	MemoryLimit              string            `json:"memory_limit,omitempty"`
	MaxArtifactTotalBytes    int64             `json:"max_artifact_total_bytes,omitempty"`
	MaxSnapshotBytes         int64             `json:"max_snapshot_bytes,omitempty"`
	SnapshotRetentionDays     int                  `json:"snapshot_retention_days,omitempty"`
	DailyActiveMinutes        int                  `json:"daily_active_minutes,omitempty"`
	MaxPersistentBytesPerUser int64                `json:"max_persistent_bytes_per_user,omitempty"`
	RoleQuotas                map[string]RoleQuota `json:"role_quotas,omitempty"`
	Pricing                   PricingConfig        `json:"pricing,omitempty"`
	AllowedTemplates         []string          `json:"allowed_templates,omitempty"`
	BlockedAgentIDs          []string          `json:"blocked_agent_ids,omitempty"`
	Images                   map[string]string `json:"images,omitempty"`
}

// DefaultGlobalSettings returns VPS-safe defaults (2 slots, 1/user, 0.5 CPU, 512 MB, 15m idle, 60m TTL, no internet).
func DefaultGlobalSettings() GlobalSettings {
	return GlobalSettings{
		Enabled:                  false,
		EmergencyStop:            false,
		InternetEnabled:          false,
		EgressAllowlist:          egressproxy.DefaultAllowlist(),
		MaxConcurrent:            2,
		MaxPerUser:               1,
		DefaultIdleMinutes:       15,
		MaxTTLMinutes:            60,
		MaxCommandTimeoutSeconds: 600,
		CPULimit:                 "500m",
		MemoryLimit:              "512Mi",
		MaxArtifactTotalBytes:    1024 * 1024 * 1024, // 1 GiB
		AllowedTemplates:         []string{TemplateDefault},
		BlockedAgentIDs:          []string{},
		Images:                   map[string]string{},
	}
}

// ParseGlobalSettings decodes app_settings.agent_sandbox_settings with safe defaults.
func ParseGlobalSettings(raw []byte) GlobalSettings {
	gs := DefaultGlobalSettings()
	if len(raw) > 0 && string(raw) != "null" && string(raw) != "{}" {
		_ = json.Unmarshal(raw, &gs)
	}
	if gs.MaxConcurrent <= 0 {
		gs.MaxConcurrent = 2
	}
	if gs.MaxPerUser <= 0 {
		gs.MaxPerUser = 1
	}
	if gs.DefaultIdleMinutes <= 0 {
		gs.DefaultIdleMinutes = 15
	}
	if gs.MaxTTLMinutes <= 0 {
		gs.MaxTTLMinutes = 60
	}
	if gs.MaxCommandTimeoutSeconds <= 0 || gs.MaxCommandTimeoutSeconds > 600 {
		gs.MaxCommandTimeoutSeconds = 600
	}
	if gs.CPULimit == "" {
		gs.CPULimit = "500m"
	}
	if gs.MemoryLimit == "" {
		gs.MemoryLimit = "512Mi"
	}
	if gs.MaxArtifactTotalBytes <= 0 {
		gs.MaxArtifactTotalBytes = 1024 * 1024 * 1024
	}
	// Normalize legacy AllowedTemplates (general, python-data) -> default.
	seen := map[string]bool{}
	var normTpls []string
	for _, t := range gs.AllowedTemplates {
		nt := NormalizeTemplate(t)
		if !seen[nt] {
			seen[nt] = true
			normTpls = append(normTpls, nt)
		}
	}
	if len(normTpls) == 0 {
		normTpls = []string{TemplateDefault}
	}
	gs.AllowedTemplates = normTpls
	if gs.Images == nil {
		gs.Images = map[string]string{}
	}
	return gs
}

// EffectiveNetworkMode returns "internet" only when both the global admin switch and the agent opt-in are enabled.
func (g GlobalSettings) EffectiveNetworkMode(cfg Config) string {
	if g.InternetEnabled && strings.EqualFold(strings.TrimSpace(cfg.Network.Mode), NetworkModeInternet) {
		return NetworkModeInternet
	}
	return NetworkModeNone
}

// IsAgentBlocked returns true if the agent is on the admin emergency-stop list.
func (g GlobalSettings) IsAgentBlocked(agentID string) bool {
	for _, id := range g.BlockedAgentIDs {
		if strings.EqualFold(strings.TrimSpace(id), strings.TrimSpace(agentID)) {
			return true
		}
	}
	return false
}

// TemplateAllowed reports whether template is enabled in global settings.
func (g GlobalSettings) TemplateAllowed(tpl string) bool {
	nt := NormalizeTemplate(tpl)
	for _, t := range g.AllowedTemplates {
		if NormalizeTemplate(t) == nt {
			return true
		}
	}
	return false
}

// ResolveImage returns the container image for the sandbox (env override > global settings > default).
func (g GlobalSettings) ResolveImage(tpl string) string {
	for _, envKey := range []string{
		"GRATIA_AGENT_SANDBOX_IMAGE",
		"GRATIA_AGENT_SANDBOX_IMAGE_DEFAULT",
		"GRATIA_AGENT_SANDBOX_IMAGE_PYTHON_DATA",
		"GRATIA_AGENT_SANDBOX_IMAGE_GENERAL",
	} {
		if v := strings.TrimSpace(os.Getenv(envKey)); v != "" {
			return v
		}
	}
	nt := NormalizeTemplate(tpl)
	for _, k := range []string{nt, tpl, TemplateDefault} {
		if v := strings.TrimSpace(g.Images[k]); v != "" {
			return v
		}
	}
	return DefaultImage
}

// ParseConfig decodes agents.sandbox_config with defaults and legacy template aliases normalized.
func ParseConfig(raw []byte) Config {
	var cfg Config
	if len(raw) > 0 && string(raw) != "null" {
		_ = json.Unmarshal(raw, &cfg)
	}
	cfg.Template = NormalizeTemplate(cfg.Template)
	if cfg.Lifecycle == "" {
		cfg.Lifecycle = "conversation"
	}
	cfg.Network.Mode = strings.ToLower(strings.TrimSpace(cfg.Network.Mode))
	if cfg.Network.Mode == "" {
		cfg.Network.Mode = NetworkModeNone
	}
	if cfg.ApprovalMode == "" {
		cfg.ApprovalMode = ApprovalBalanced
	}
	if cfg.Limits.CommandTimeoutSeconds <= 0 {
		cfg.Limits.CommandTimeoutSeconds = 120
	}
	if cfg.Limits.IdleMinutes <= 0 {
		cfg.Limits.IdleMinutes = 15
	}
	return cfg
}

// IsEnabled reports whether raw sandbox_config JSON has enabled=true.
func IsEnabled(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	var c struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return false
	}
	return c.Enabled
}

// ValidateConfig checks invariants and clamps agent limits to global maxima.
func ValidateConfig(cfg *Config, gs GlobalSettings) error {
	if cfg == nil {
		return nil
	}
	cfg.Template = NormalizeTemplate(cfg.Template)
	if cfg.Template != TemplateDefault {
		return fmt.Errorf("unsupported sandbox template %q (supported: default)", cfg.Template)
	}
	if cfg.Enabled && !gs.TemplateAllowed(cfg.Template) {
		return fmt.Errorf("sandbox template %q is disabled by platform policy", cfg.Template)
	}
	if cfg.Lifecycle == "" {
		cfg.Lifecycle = "conversation"
	}
	if cfg.Lifecycle != LifecycleConversation && cfg.Lifecycle != LifecyclePersistent {
		return fmt.Errorf("unsupported lifecycle %q (supported: conversation, persistent)", cfg.Lifecycle)
	}
	cfg.Network.Mode = strings.ToLower(strings.TrimSpace(cfg.Network.Mode))
	if cfg.Network.Mode == "" {
		cfg.Network.Mode = NetworkModeNone
	}
	switch cfg.Network.Mode {
	case NetworkModeNone:
	case NetworkModeInternet:
		if cfg.Enabled && !gs.InternetEnabled {
			return fmt.Errorf("internet access is disabled by platform administrator")
		}
	default:
		return fmt.Errorf("unsupported network mode %q (must be none or internet)", cfg.Network.Mode)
	}
	if cfg.ApprovalMode == "" {
		cfg.ApprovalMode = ApprovalBalanced
	}
	if cfg.ApprovalMode != ApprovalBalanced && cfg.ApprovalMode != ApprovalStrict {
		return fmt.Errorf("invalid approval_mode %q (must be balanced or strict)", cfg.ApprovalMode)
	}
	if cfg.Limits.CommandTimeoutSeconds <= 0 {
		cfg.Limits.CommandTimeoutSeconds = 120
	}
	if cfg.Limits.CommandTimeoutSeconds > gs.MaxCommandTimeoutSeconds {
		cfg.Limits.CommandTimeoutSeconds = gs.MaxCommandTimeoutSeconds
	}
	if cfg.Limits.IdleMinutes <= 0 {
		cfg.Limits.IdleMinutes = gs.DefaultIdleMinutes
	}
	if cfg.Limits.IdleMinutes > gs.DefaultIdleMinutes {
		cfg.Limits.IdleMinutes = gs.DefaultIdleMinutes
	}
	return nil
}

// ErrInternetPrivateSources is returned to the model when it asks for private Gratia sources in an internet session.
var ErrInternetPrivateSources = errors.New("este entorno tiene internet; las fuentes privadas de Gratia (Knowledge, Data Products, My Documents) no se pueden cargar aquí. Usa un agente sin internet para trabajar con ellas")

// HasPrivateSources reports whether the sandbox is configured to load Knowledge, Data Products or My Documents.
func (c Config) HasPrivateSources() bool {
	return c.Sources.MyDocuments || len(c.Sources.KnowledgeIDs) > 0 || len(c.Sources.DataProductIDs) > 0
}

// ValidateInternetExclusion enforces "internet or private data, never both" (lethal trifecta) on save/publish.
func ValidateInternetExclusion(cfg Config) error {
	if strings.EqualFold(strings.TrimSpace(cfg.Network.Mode), NetworkModeInternet) && cfg.HasPrivateSources() {
		return fmt.Errorf("un agente con internet en el sandbox no puede cargar fuentes privadas (Knowledge, Data Products, My Documents); quita esas fuentes o pon la red en 'none'")
	}
	return nil
}

// ExpandsPermissions returns true when saving next over prev requires sandboxes.agent_enable.
func ExpandsPermissions(prev, next Config) bool {
	if !next.Enabled {
		return false
	}
	if !prev.Enabled && next.Enabled {
		return true
	}
	if prev.ApprovalMode == ApprovalStrict && next.ApprovalMode == ApprovalBalanced {
		return true
	}
	if NormalizeTemplate(prev.Template) != NormalizeTemplate(next.Template) {
		return true
	}
	if prev.Network.Mode != NetworkModeInternet && next.Network.Mode == NetworkModeInternet {
		return true
	}
	if prev.Lifecycle != LifecyclePersistent && next.Lifecycle == LifecyclePersistent {
		return true
	}
	if (!prev.Sources.Attachments && next.Sources.Attachments) ||
		(!prev.Sources.MyDocuments && next.Sources.MyDocuments) ||
		len(next.Sources.KnowledgeIDs) > len(prev.Sources.KnowledgeIDs) ||
		len(next.Sources.DataProductIDs) > len(prev.Sources.DataProductIDs) {
		return true
	}
	return false
}
