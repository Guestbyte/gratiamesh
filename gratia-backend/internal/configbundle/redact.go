package configbundle

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"gratia/internal/datasources"
)

var (
	leakAPIKey  = regexp.MustCompile(`(?i)\b(sk-[a-zA-Z0-9]{20,}|sk-or-v1-[a-zA-Z0-9]{20,})\b`)
	leakBearer  = regexp.MustCompile(`(?i)Bearer\s+[A-Za-z0-9\-._~+/]+=*`)
	leakPEMPriv = regexp.MustCompile(`-----BEGIN (RSA |EC |OPENSSH )?PRIVATE KEY-----`)
	leakAWSKey  = regexp.MustCompile(`(?i)AKIA[0-9A-Z]{16}`)
)

// RedactJSONMap removes secret keys recursively (mode A). Returns whether any secret was present.
func RedactJSONMap(m map[string]interface{}) (hasSecret bool) {
	if m == nil {
		return false
	}
	for k, v := range m {
		if isSecretKey(k) {
			hasSecret = true
			delete(m, k)
			continue
		}
		switch child := v.(type) {
		case map[string]interface{}:
			if RedactJSONMap(child) {
				hasSecret = true
			}
		case []interface{}:
			for _, item := range child {
				if nested, ok := item.(map[string]interface{}); ok {
					if RedactJSONMap(nested) {
						hasSecret = true
					}
				}
			}
		}
	}
	return hasSecret
}

func isSecretKey(key string) bool {
	low := strings.ToLower(strings.TrimSpace(key))
	if strings.HasSuffix(low, "_enc") {
		return true
	}
	switch low {
	case "password", "aws_secret_access_key", "awssecretaccesskey",
		"user_pat", "private_key", "secret", "client_secret",
		"api_key", "apikey", "access_token", "refresh_token",
		"root_token", "token", "authorization":
		return true
	default:
		return false
	}
}

// BytesToMap parses JSON object bytes into a map (nil if empty/invalid object).
func BytesToMap(b []byte) map[string]interface{} {
	if len(b) == 0 {
		return nil
	}
	var m map[string]interface{}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil
	}
	return m
}

// RedactDatasourceConfig applies datasources.RedactConfigJSON and reports has_secret.
func RedactDatasourceConfig(config []byte) (map[string]interface{}, bool) {
	if len(config) == 0 {
		return nil, false
	}
	rawHas := jsonHasAnySecret(config)
	redacted := datasources.RedactConfigJSON(config)
	return BytesToMap(redacted), rawHas
}

func jsonHasAnySecret(config []byte) bool {
	var m map[string]interface{}
	if err := json.Unmarshal(config, &m); err != nil {
		return false
	}
	return mapHasSecretValue(m)
}

func mapHasSecretValue(m map[string]interface{}) bool {
	for k, v := range m {
		if isSecretKey(k) {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return true
			}
			if v != nil && v != "" {
				return true
			}
		}
		switch child := v.(type) {
		case map[string]interface{}:
			if mapHasSecretValue(child) {
				return true
			}
		case []interface{}:
			for _, item := range child {
				if nested, ok := item.(map[string]interface{}); ok && mapHasSecretValue(nested) {
					return true
				}
			}
		}
	}
	return false
}

// ApplyModeARedaction clears secrets on an inventory in place.
func ApplyModeARedaction(inv *Inventory) {
	if inv == nil {
		return
	}
	for i := range inv.LLMs {
		if inv.LLMs[i].APIKey != "" {
			inv.LLMs[i].HasAPIKey = true
			inv.LLMs[i].APIKey = ""
		}
	}
	for i := range inv.Tools {
		if RedactJSONMap(inv.Tools[i].Config) {
			inv.Tools[i].HasSecret = true
		}
	}
	for i := range inv.MCPServers {
		if RedactJSONMap(inv.MCPServers[i].Config) {
			inv.MCPServers[i].HasSecret = true
		}
	}
	for i := range inv.Datasources {
		if RedactJSONMap(inv.Datasources[i].Config) {
			inv.Datasources[i].HasSecret = true
		}
	}
	for i := range inv.Knowledge {
		k := &inv.Knowledge[i]
		secret := false
		if RedactJSONMap(k.S3InlineConfig) {
			secret = true
		}
		if RedactJSONMap(k.DriveInlineConfig) {
			secret = true
		}
		if RedactJSONMap(k.GitInlineConfig) {
			secret = true
		}
		if RedactJSONMap(k.WebInlineConfig) {
			secret = true
		}
		if RedactJSONMap(k.Microsoft365InlineConfig) {
			secret = true
		}
		k.HasSecret = secret
	}
	for i := range inv.DataProducts {
		if RedactJSONMap(inv.DataProducts[i].SourceConfig) {
			inv.DataProducts[i].HasSecret = true
		}
	}
	if inv.AppSettings != nil {
		for _, m := range []map[string]interface{}{
			inv.AppSettings.MemoryConfig,
			inv.AppSettings.RuntimeConfig,
			inv.AppSettings.AlertRules,
			inv.AppSettings.EvalOperationalConfig,
			inv.AppSettings.BifrostBreakerConfig,
			inv.AppSettings.LLMProviderDefaults,
			inv.AppSettings.AutoscalingConfig,
		} {
			RedactJSONMap(m)
		}
	}
}

// LintSecretLeaks scans packed file contents for obvious plaintext secrets (mode A guard).
func LintSecretLeaks(files map[string][]byte) error {
	var hits []string
	for path, body := range files {
		s := string(body)
		if leakAPIKey.MatchString(s) || leakBearer.MatchString(s) ||
			leakPEMPriv.MatchString(s) || leakAWSKey.MatchString(s) {
			hits = append(hits, path)
		}
	}
	if len(hits) == 0 {
		return nil
	}
	return fmt.Errorf("configbundle: mode A leak detected in: %s", strings.Join(hits, ", "))
}
