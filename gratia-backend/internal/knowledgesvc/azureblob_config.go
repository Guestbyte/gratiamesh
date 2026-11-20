package knowledgesvc

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

const (
	AzureBlobAuthAccountKey       = "account_key"
	AzureBlobAuthSAS              = "sas"
	AzureBlobAuthClientSecret     = "client_secret"
	AzureBlobAuthManagedIdentity  = "managed_identity"
)

// AzureBlobInlineConfig holds Azure Blob storage connection settings.
type AzureBlobInlineConfig struct {
	AccountURL   string `json:"account_url"`
	Container    string `json:"container"`
	AuthType     string `json:"auth_type"`
	AccountKey   string `json:"account_key,omitempty"`
	SASToken     string `json:"sas_token,omitempty"`
	TenantID     string `json:"tenant_id,omitempty"`
	ClientID     string `json:"client_id,omitempty"`
	ClientSecret string `json:"client_secret,omitempty"`
	PathPrefix   string `json:"path_prefix,omitempty"`
}

// ParseAzureBlobInlineConfig unmarshals and validates inline config bytes.
func ParseAzureBlobInlineConfig(raw []byte) (*AzureBlobInlineConfig, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("azure_blob_inline_config required")
	}
	var cfg AzureBlobInlineConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("invalid azure_blob_inline_config: %w", err)
	}
	if err := ValidateAzureBlobInlineConfig(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// ValidateAzureBlobInlineConfig checks required fields for the chosen auth mode.
func ValidateAzureBlobInlineConfig(cfg *AzureBlobInlineConfig) error {
	if cfg == nil {
		return fmt.Errorf("azure blob config is nil")
	}
	cfg.AccountURL = normalizeAzureAccountURL(cfg.AccountURL)
	cfg.Container = strings.TrimSpace(cfg.Container)
	cfg.AuthType = strings.ToLower(strings.TrimSpace(cfg.AuthType))
	cfg.AccountKey = strings.TrimSpace(cfg.AccountKey)
	cfg.SASToken = strings.TrimSpace(cfg.SASToken)
	cfg.TenantID = strings.TrimSpace(cfg.TenantID)
	cfg.ClientID = strings.TrimSpace(cfg.ClientID)
	cfg.ClientSecret = strings.TrimSpace(cfg.ClientSecret)
	cfg.PathPrefix = NormalizePrefix(cfg.PathPrefix)

	if cfg.AccountURL == "" {
		return fmt.Errorf("account_url required")
	}
	if _, err := url.Parse(cfg.AccountURL); err != nil {
		return fmt.Errorf("invalid account_url: %w", err)
	}
	if cfg.Container == "" {
		return fmt.Errorf("container required")
	}
	if cfg.AuthType == "" {
		return fmt.Errorf("auth_type required")
	}
	switch cfg.AuthType {
	case AzureBlobAuthAccountKey:
		if cfg.AccountKey == "" {
			return fmt.Errorf("account_key required for auth_type account_key")
		}
	case AzureBlobAuthSAS:
		if cfg.SASToken == "" {
			return fmt.Errorf("sas_token required for auth_type sas")
		}
	case AzureBlobAuthClientSecret:
		if cfg.TenantID == "" || cfg.ClientID == "" || cfg.ClientSecret == "" {
			return fmt.Errorf("tenant_id, client_id, and client_secret required for auth_type client_secret")
		}
	case AzureBlobAuthManagedIdentity:
		// ponytail: DefaultAzureCredential; no inline secrets
	default:
		return fmt.Errorf("auth_type must be account_key, sas, client_secret, or managed_identity")
	}
	return nil
}

func normalizeAzureAccountURL(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimSuffix(raw, "/")
	return raw
}

// MergeInlineAzureBlobConfig overlays patch onto existing inline credentials.
func MergeInlineAzureBlobConfig(existing []byte, patch json.RawMessage) ([]byte, error) {
	var base, delta AzureBlobInlineConfig
	if len(existing) > 0 {
		if err := json.Unmarshal(existing, &base); err != nil {
			return nil, err
		}
	}
	if len(patch) > 0 {
		if err := json.Unmarshal(patch, &delta); err != nil {
			return nil, err
		}
	}
	if v := normalizeAzureAccountURL(delta.AccountURL); v != "" {
		base.AccountURL = v
	}
	if v := strings.TrimSpace(delta.Container); v != "" {
		base.Container = v
	}
	if v := strings.TrimSpace(delta.AuthType); v != "" {
		base.AuthType = strings.ToLower(v)
	}
	if v := strings.TrimSpace(delta.AccountKey); v != "" {
		base.AccountKey = v
	}
	if v := strings.TrimSpace(delta.SASToken); v != "" {
		base.SASToken = v
	}
	if v := strings.TrimSpace(delta.TenantID); v != "" {
		base.TenantID = v
	}
	if v := strings.TrimSpace(delta.ClientID); v != "" {
		base.ClientID = v
	}
	if v := strings.TrimSpace(delta.ClientSecret); v != "" {
		base.ClientSecret = v
	}
	if v := strings.TrimSpace(delta.PathPrefix); v != "" {
		base.PathPrefix = v
	}
	return json.Marshal(base)
}

// MatchAzureBlobFilePattern reports whether name matches the collection glob.
func MatchAzureBlobFilePattern(name, pattern string) bool {
	return MatchMicrosoft365FilePattern(name, pattern)
}