package datasources

import (
	"encoding/json"
	"strings"
)

func probeAzureDatasourceConfig(kind string, configJSON []byte) ProbeResult {
	var raw map[string]interface{}
	if err := json.Unmarshal(configJSON, &raw); err != nil {
		return ProbeResult{OK: false, Message: "invalid config: " + err.Error()}
	}
	switch kind {
	case "azure_blob":
		if strings.TrimSpace(asString(raw["account_url"])) == "" {
			return ProbeResult{OK: false, Message: "account_url required"}
		}
		if strings.TrimSpace(asString(raw["container"])) == "" {
			return ProbeResult{OK: false, Message: "container required"}
		}
		if strings.TrimSpace(asString(raw["auth_type"])) == "" {
			return ProbeResult{OK: false, Message: "auth_type required"}
		}
		return ProbeResult{OK: true, Message: "config shape ok (use knowledge azure-blob-probe for live check)"}
	case "azure_ai_search":
		if strings.TrimSpace(asString(raw["endpoint"])) == "" {
			return ProbeResult{OK: false, Message: "endpoint required"}
		}
		if strings.TrimSpace(asString(raw["auth_type"])) == "" {
			return ProbeResult{OK: false, Message: "auth_type required"}
		}
		mode := strings.TrimSpace(asString(raw["mode"]))
		if mode == "" {
			mode = "index"
		}
		if mode == "index" && strings.TrimSpace(asString(raw["index_name"])) == "" {
			return ProbeResult{OK: false, Message: "index_name required for index mode"}
		}
		if mode == "knowledge_base" && strings.TrimSpace(asString(raw["knowledge_base_name"])) == "" {
			return ProbeResult{OK: false, Message: "knowledge_base_name required for knowledge_base mode"}
		}
		return ProbeResult{OK: true, Message: "config shape ok (use knowledge azure-search-probe for live check)"}
	default:
		return ProbeResult{OK: false, Message: "unsupported azure kind"}
	}
}

func asString(v interface{}) string {
	s, _ := v.(string)
	return s
}
