package handlers

import (
	"encoding/json"
	"strings"
)

func mcpConfigMap(raw []byte) map[string]interface{} {
	out := map[string]interface{}{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func mcpAuthTypeFromMap(cfg map[string]interface{}) string {
	if cfg == nil {
		return ""
	}
	v, _ := cfg["auth_type"].(string)
	return strings.ToLower(strings.TrimSpace(v))
}

func mcpHasAuthSecret(cfg map[string]interface{}) bool {
	if cfg == nil {
		return false
	}
	s, _ := cfg["auth_secret"].(string)
	return strings.TrimSpace(s) != ""
}

// publicMCPServerConfig strips write-only secrets before JSON responses.
func publicMCPServerConfig(raw []byte) (json.RawMessage, string, bool) {
	cfg := mcpConfigMap(raw)
	authType := mcpAuthTypeFromMap(cfg)
	hasSecret := mcpHasAuthSecret(cfg)
	delete(cfg, "auth_secret")
	out, err := json.Marshal(cfg)
	if err != nil || len(out) == 0 {
		return json.RawMessage(`{}`), authType, hasSecret
	}
	return out, authType, hasSecret
}

// mergeMCPServerConfigWithSecret preserves auth_secret when the client omits it (write-only UI).
func mergeMCPServerConfigWithSecret(existing, patch json.RawMessage, allowed *[]string) json.RawMessage {
	base := mcpConfigMap(existing)
	if len(patch) > 0 {
		incoming := mcpConfigMap(patch)
		for k, v := range incoming {
			if k == "auth_secret" {
				s, _ := v.(string)
				if strings.TrimSpace(s) == "" {
					continue
				}
			}
			base[k] = v
		}
	}
	if allowed != nil {
		if len(*allowed) == 0 {
			delete(base, "allowed_tools")
		} else {
			base["allowed_tools"] = *allowed
		}
	}
	out, err := json.Marshal(base)
	if err != nil || len(out) == 0 {
		return []byte("{}")
	}
	return out
}
