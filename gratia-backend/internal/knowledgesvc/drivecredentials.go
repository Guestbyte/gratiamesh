package knowledgesvc

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Service account JSON fields (Google Cloud key file).
var driveServiceAccountKeys = []string{
	"auth_provider_x509_cert_url",
	"auth_uri",
	"client_email",
	"client_id",
	"client_x509_cert_url",
	"private_key",
	"private_key_id",
	"project_id",
	"token_uri",
	"type",
	"universe_domain",
}

// DriveInlineConfig stores credentials on the knowledge row.
type DriveInlineConfig struct {
	ServiceAccountJSON map[string]string `json:"service_account_json"`
}

// DriveDatasourceConfig is stored on datasource rows of kind drive.
type DriveDatasourceConfig struct {
	ServiceAccountJSON map[string]string `json:"service_account_json"`
}

// ValidateServiceAccountJSON ensures required Google service-account fields.
func ValidateServiceAccountJSON(sa map[string]string) error {
	if sa == nil {
		return fmt.Errorf("service_account_json required")
	}
	var missing []string
	for _, k := range driveServiceAccountKeys {
		if strings.TrimSpace(sa[k]) == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing Drive service-account field(s): %s", strings.Join(missing, ", "))
	}
	if strings.TrimSpace(sa["type"]) != "service_account" {
		return fmt.Errorf("type must be service_account")
	}
	return nil
}

// ParseServiceAccountJSON unmarshals service_account_json from raw config bytes.
func ParseServiceAccountJSON(raw []byte) (map[string]string, error) {
	var wrap struct {
		ServiceAccountJSON map[string]string `json:"service_account_json"`
	}
	if err := json.Unmarshal(raw, &wrap); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}
	if err := ValidateServiceAccountJSON(wrap.ServiceAccountJSON); err != nil {
		return nil, err
	}
	return wrap.ServiceAccountJSON, nil
}

// MarshalDriveInlineConfig serializes inline Drive credentials for storage.
func MarshalDriveInlineConfig(sa map[string]string) ([]byte, error) {
	if err := ValidateServiceAccountJSON(sa); err != nil {
		return nil, err
	}
	return json.Marshal(DriveInlineConfig{ServiceAccountJSON: sa})
}

// MergeDriveInlineConfig overlays patch onto existing credentials (empty private_key keeps prior).
func MergeDriveInlineConfig(existing []byte, patch json.RawMessage) ([]byte, error) {
	var base, delta DriveInlineConfig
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
	if base.ServiceAccountJSON == nil {
		base.ServiceAccountJSON = map[string]string{}
	}
	for k, v := range delta.ServiceAccountJSON {
		if strings.TrimSpace(v) != "" {
			base.ServiceAccountJSON[k] = v
		}
	}
	return MarshalDriveInlineConfig(base.ServiceAccountJSON)
}
