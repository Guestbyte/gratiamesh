package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

const (
	TemplateGeneral    = "general"
	TemplatePythonData = "python-data"

	ApprovalBalanced = "balanced"
	ApprovalStrict   = "strict"

	DefaultImageGeneral    = "docker.io/guestbyte/gratiamesh-agent-general:0.40.0"
	DefaultImagePythonData = "docker.io/guestbyte/gratiamesh-agent-python-data:0.40.0"
)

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
	Mode string `json:"mode,omitempty"` // MVP: "none" only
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

// GlobalSettings is stored in gratia.app_settings.agent_sandbox_settings.
type GlobalSettings struct {
	Enabled                  bool              `json:"enabled"`
	EmergencyStop            bool              `json:"emergency_stop"`
	MaxConcurrent            int               `json:"max_concurrent"`
	MaxPerUser               int               `json:"max_per_user"`
	DefaultIdleMinutes       int               `json:"default_idle_minutes"`
	MaxTTLMinutes            int               `json:"max_ttl_minutes"`
	MaxCommandTimeoutSeconds int               `json:"max_command_timeout_seconds"`
	CPULimit                 string            `json:"cpu_limit,omitempty"`
	MemoryLimit              string            `json:"memory_limit,omitempty"`
	MaxArtifactTotalBytes    int64             `json:"max_artifact_total_bytes,omitempty"`
	AllowedTemplates         []string          `json:"allowed_templates,omitempty"`
	BlockedAgentIDs          []string          `json:"blocked_agent_ids,omitempty"`
	Images                   map[string]string `json:"images,omitempty"`
}

// DefaultGlobalSettings returns VPS-safe defaults (2 slots, 1/user, 0.5 CPU, 512 MB, 15m idle, 60m TTL).
func DefaultGlobalSettings() GlobalSettings {
	return GlobalSettings{
		Enabled:                  false,
		EmergencyStop:            false,
		MaxConcurrent:            2,
		MaxPerUser:               1,
		DefaultIdleMinutes:       15,
		MaxTTLMinutes:            60,
		MaxCommandTimeoutSeconds: 600,
		CPULimit:                 "500m",
		MemoryLimit:              "512Mi",
		MaxArtifactTotalBytes:    1024 * 1024 * 1024, // 1 GiB
		AllowedTemplates:         []string{TemplateGeneral, TemplatePythonData},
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
	if len(gs.AllowedTemplates) == 0 {
		gs.AllowedTemplates = []string{TemplateGeneral, TemplatePythonData}
	}
	if gs.Images == nil {
		gs.Images = map[string]string{}
	}
	return gs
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
	for _, t := range g.AllowedTemplates {
		if t == tpl {
			return true
		}
	}
	return false
}

// ResolveImage returns the container image for a template (env override > global settings > default).
func (g GlobalSettings) ResolveImage(tpl string) string {
	switch tpl {
	case TemplateGeneral:
		if v := strings.TrimSpace(os.Getenv("GRATIA_AGENT_SANDBOX_IMAGE_GENERAL")); v != "" {
			return v
		}
		if v := strings.TrimSpace(g.Images[TemplateGeneral]); v != "" {
			return v
		}
		return DefaultImageGeneral
	case TemplatePythonData:
		if v := strings.TrimSpace(os.Getenv("GRATIA_AGENT_SANDBOX_IMAGE_PYTHON_DATA")); v != "" {
			return v
		}
		if v := strings.TrimSpace(g.Images[TemplatePythonData]); v != "" {
			return v
		}
		return DefaultImagePythonData
	default:
		return DefaultImageGeneral
	}
}

// ParseConfig decodes agents.sandbox_config with defaults normalized.
func ParseConfig(raw []byte) Config {
	var cfg Config
	if len(raw) > 0 && string(raw) != "null" {
		_ = json.Unmarshal(raw, &cfg)
	}
	if cfg.Template == "" {
		cfg.Template = TemplatePythonData
	}
	if cfg.Lifecycle == "" {
		cfg.Lifecycle = "conversation"
	}
	if cfg.Network.Mode == "" {
		cfg.Network.Mode = "none"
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

// ValidateConfig checks MVP invariants and clamps agent limits to global maxima.
func ValidateConfig(cfg *Config, gs GlobalSettings) error {
	if cfg == nil {
		return nil
	}
	if cfg.Template == "" {
		cfg.Template = TemplatePythonData
	}
	switch cfg.Template {
	case TemplateGeneral, TemplatePythonData:
	default:
		return fmt.Errorf("unsupported sandbox template %q (MVP supports general, python-data)", cfg.Template)
	}
	if cfg.Enabled && !gs.TemplateAllowed(cfg.Template) {
		return fmt.Errorf("sandbox template %q is disabled by platform policy", cfg.Template)
	}
	if cfg.Lifecycle == "" {
		cfg.Lifecycle = "conversation"
	}
	if cfg.Lifecycle != "conversation" {
		return fmt.Errorf("unsupported lifecycle %q (MVP supports conversation only)", cfg.Lifecycle)
	}
	if cfg.Network.Mode == "" {
		cfg.Network.Mode = "none"
	}
	if cfg.Network.Mode != "none" {
		return fmt.Errorf("network mode %q is not available in Phase 1 MVP (must be none)", cfg.Network.Mode)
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
	if prev.Template != next.Template {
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
