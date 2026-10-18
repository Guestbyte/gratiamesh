package knowledgesvc

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

var graphBaseURL = "https://graph.microsoft.com/v1.0"

// Microsoft365InlineConfig holds Azure AD app credentials and SharePoint site location.
type Microsoft365InlineConfig struct {
	TenantID     string `json:"tenant_id"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	SiteHostname string `json:"site_hostname"`
	SitePath     string `json:"site_path"`
}

// ParseMicrosoft365InlineConfig unmarshals and validates inline config bytes.
func ParseMicrosoft365InlineConfig(raw []byte) (*Microsoft365InlineConfig, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("microsoft365_inline_config required")
	}
	var cfg Microsoft365InlineConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("invalid microsoft365_inline_config: %w", err)
	}
	if err := ValidateMicrosoft365InlineConfig(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// ValidateMicrosoft365InlineConfig checks required fields and normalizes site path.
func ValidateMicrosoft365InlineConfig(cfg *Microsoft365InlineConfig) error {
	if cfg == nil {
		return fmt.Errorf("microsoft365 config is nil")
	}
	cfg.TenantID = strings.TrimSpace(cfg.TenantID)
	cfg.ClientID = strings.TrimSpace(cfg.ClientID)
	cfg.ClientSecret = strings.TrimSpace(cfg.ClientSecret)
	cfg.SiteHostname = normalizeMicrosoft365Hostname(cfg.SiteHostname)
	cfg.SitePath = normalizeMicrosoft365SitePath(cfg.SitePath)

	if cfg.TenantID == "" {
		return fmt.Errorf("tenant_id required")
	}
	if cfg.ClientID == "" {
		return fmt.Errorf("client_id required")
	}
	if cfg.ClientSecret == "" {
		return fmt.Errorf("client_secret required")
	}
	if cfg.SiteHostname == "" {
		return fmt.Errorf("site_hostname required")
	}
	if strings.Contains(cfg.SiteHostname, "/") {
		return fmt.Errorf("site_hostname must not contain path segments")
	}
	return nil
}

func normalizeMicrosoft365Hostname(host string) string {
	host = strings.TrimSpace(host)
	host = strings.TrimPrefix(host, "https://")
	host = strings.TrimPrefix(host, "http://")
	return strings.TrimSuffix(host, "/")
}

func normalizeMicrosoft365SitePath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" || path == "." {
		return "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return strings.TrimSuffix(path, "/")
}

// MarshalMicrosoft365InlineConfig serializes config for DB storage.
func MarshalMicrosoft365InlineConfig(cfg *Microsoft365InlineConfig) ([]byte, error) {
	if err := ValidateMicrosoft365InlineConfig(cfg); err != nil {
		return nil, err
	}
	return json.Marshal(cfg)
}

// MatchMicrosoft365FilePattern reports whether name matches a glob pattern (* default).
func MatchMicrosoft365FilePattern(name, pattern string) bool {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || pattern == "*" {
		return true
	}
	ok, err := filepath.Match(pattern, name)
	return err == nil && ok
}

// IsSyncableMicrosoft365Item checks extension or MIME type for indexable files.
func IsSyncableMicrosoft365Item(name, mimeType string) bool {
	if isSyncableKey(name) {
		return true
	}
	mt := strings.ToLower(strings.TrimSpace(mimeType))
	switch mt {
	case "application/pdf", "text/plain", "text/markdown", "text/x-markdown",
		"application/json", "text/html", "application/vnd.openxmlformats-officedocument.wordprocessingml.document":
		return true
	default:
		return false
	}
}
