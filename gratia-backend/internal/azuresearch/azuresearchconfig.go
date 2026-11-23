package azuresearch

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	AzureSearchModeIndex           = "index"
	AzureSearchModeKnowledgeBase   = "knowledge_base"
	AzureSearchAuthAPIKey          = "api_key"
	AzureSearchAuthEntraClient     = "entra_client"
	AzureSearchAuthManagedIdentity = "managed_identity"
)

// AzureSearchInlineConfig is stored on knowledge rows and azure_ai_search datasources.
type AzureSearchInlineConfig struct {
	Mode              string   `json:"mode"`
	Endpoint          string   `json:"endpoint"`
	IndexName         string   `json:"index_name,omitempty"`
	KnowledgeBaseName string   `json:"knowledge_base_name,omitempty"`
	APIVersion        string   `json:"api_version,omitempty"`
	AuthType          string   `json:"auth_type"`
	TenantID          string   `json:"tenant_id,omitempty"`
	ClientID          string   `json:"client_id,omitempty"`
	ClientSecret      string   `json:"client_secret,omitempty"`
	APIKey            string   `json:"api_key,omitempty"`
	IDField           string   `json:"id_field"`
	TitleField        string   `json:"title_field"`
	ContentFields     []string `json:"content_fields"`
}

// ParseAzureSearchInlineConfig unmarshals and validates inline config bytes.
func ParseAzureSearchInlineConfig(raw []byte) (*AzureSearchInlineConfig, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("azure_search_inline_config required")
	}
	var cfg AzureSearchInlineConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("invalid azure_search_inline_config: %w", err)
	}
	return &cfg, ValidateAzureSearchInlineConfig(&cfg)
}

// ValidateAzureSearchInlineConfig checks required fields.
func ValidateAzureSearchInlineConfig(cfg *AzureSearchInlineConfig) error {
	if cfg == nil {
		return fmt.Errorf("azure search config is nil")
	}
	cfg.Mode = strings.TrimSpace(cfg.Mode)
	cfg.Endpoint = normalizeAzureSearchEndpoint(cfg.Endpoint)
	cfg.IndexName = strings.TrimSpace(cfg.IndexName)
	cfg.KnowledgeBaseName = strings.TrimSpace(cfg.KnowledgeBaseName)
	cfg.AuthType = strings.TrimSpace(cfg.AuthType)
	cfg.TenantID = strings.TrimSpace(cfg.TenantID)
	cfg.ClientID = strings.TrimSpace(cfg.ClientID)
	cfg.ClientSecret = strings.TrimSpace(cfg.ClientSecret)
	cfg.APIKey = strings.TrimSpace(cfg.APIKey)
	cfg.IDField = strings.TrimSpace(cfg.IDField)
	cfg.TitleField = strings.TrimSpace(cfg.TitleField)
	if cfg.IDField == "" {
		cfg.IDField = "id"
	}
	if cfg.TitleField == "" {
		cfg.TitleField = "title"
	}
	if len(cfg.ContentFields) == 0 {
		cfg.ContentFields = []string{"content"}
	}
	out := make([]string, 0, len(cfg.ContentFields))
	for _, f := range cfg.ContentFields {
		f = strings.TrimSpace(f)
		if f != "" {
			out = append(out, f)
		}
	}
	cfg.ContentFields = out
	if len(cfg.ContentFields) == 0 {
		return fmt.Errorf("content_fields required")
	}

	switch cfg.Mode {
	case AzureSearchModeIndex, AzureSearchModeKnowledgeBase:
	default:
		return fmt.Errorf("mode must be index or knowledge_base")
	}
	if cfg.Endpoint == "" {
		return fmt.Errorf("endpoint required")
	}
	if cfg.Mode == AzureSearchModeIndex && cfg.IndexName == "" {
		return fmt.Errorf("index_name required for index mode")
	}
	if cfg.Mode == AzureSearchModeKnowledgeBase && cfg.KnowledgeBaseName == "" {
		return fmt.Errorf("knowledge_base_name required for knowledge_base mode")
	}

	switch cfg.AuthType {
	case AzureSearchAuthAPIKey:
		if cfg.APIKey == "" {
			return fmt.Errorf("api_key required for api_key auth")
		}
	case AzureSearchAuthEntraClient:
		if cfg.TenantID == "" || cfg.ClientID == "" || cfg.ClientSecret == "" {
			return fmt.Errorf("tenant_id, client_id, and client_secret required for entra_client auth")
		}
	case AzureSearchAuthManagedIdentity:
		// client_id optional (user-assigned MI)
	default:
		return fmt.Errorf("auth_type must be api_key, entra_client, or managed_identity")
	}
	return nil
}

func normalizeAzureSearchEndpoint(endpoint string) string {
	endpoint = strings.TrimSpace(endpoint)
	endpoint = strings.TrimSuffix(endpoint, "/")
	return endpoint
}

// MarshalAzureSearchInlineConfig returns JSON for persistence.
func MarshalAzureSearchInlineConfig(cfg *AzureSearchInlineConfig) ([]byte, error) {
	if err := ValidateAzureSearchInlineConfig(cfg); err != nil {
		return nil, err
	}
	return json.Marshal(cfg)
}
