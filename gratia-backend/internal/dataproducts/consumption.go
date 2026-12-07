package dataproducts

import (
	"encoding/json"
	"strings"
	"time"
)

// Consumption policy (docs/PLAN_DATA_PRODUCT_GAP.md W1): what the agent
// runtime does when a bound data product's contract is failing.
const (
	PolicyWarn         = "warn"
	PolicyRefuse       = "refuse"
	CodeContractFailed = "data_contract_failed"
)

// NormalizeConsumptionPolicy lower-cases and validates a policy value.
func NormalizeConsumptionPolicy(p string) (string, bool) {
	p = strings.ToLower(strings.TrimSpace(p))
	return p, p == PolicyWarn || p == PolicyRefuse
}

// ConsumptionAllowed is the single guard for tools and bind validation:
// only policy=refuse with validation_status=failed blocks (degraded/unknown allow).
func ConsumptionAllowed(validationStatus, policy string) (bool, string) {
	if policy == PolicyRefuse && validationStatus == "failed" {
		return false, CodeContractFailed
	}
	return true, ""
}

// RefusalJSON is the structured tool result mirroring invalid_tool_arguments (ok/error/code).
func RefusalJSON(dpName, validationStatus string) string {
	out, _ := json.Marshal(map[string]any{
		"ok": false,
		"error": map[string]any{
			"code":              CodeContractFailed,
			"validation_status": validationStatus,
			"data_product":      dpName,
			"detail":            "data contract is failing and consumption_policy=refuse; declare the gap, do not improvise",
		},
	})
	return string(out)
}

// SLOSummary pairs the declared freshness claim with the measured contract state.
func SLOSummary(rules any, validationStatus string, lastChecked *time.Time) map[string]any {
	claim := map[string]any{"has_freshness_rule": false}
	list, _ := rules.([]any)
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok || m["type"] != "freshness" {
			continue
		}
		if en, ok := m["enabled"].(bool); ok && !en {
			continue
		}
		hours := 24.0
		if cfg, ok := m["config"].(map[string]any); ok {
			if v, ok := cfg["max_age_hours"].(float64); ok && v > 0 {
				hours = v
			}
		}
		onViolation := "warn"
		if ov, ok := m["on_violation"].(string); ok && ov != "" {
			onViolation = ov
		}
		claim = map[string]any{"has_freshness_rule": true, "max_age_hours": hours, "on_violation": onViolation}
		break
	}
	measured := map[string]any{"validation_status": validationStatus, "last_checked_at": nil}
	if lastChecked != nil {
		measured["last_checked_at"] = lastChecked.UTC().Format(time.RFC3339)
		measured["checked_ago_hours"] = time.Since(*lastChecked).Hours()
	}
	return map[string]any{"claim": claim, "measured": measured}
}

// BindRejection returns a non-empty reason when an agent must not bind a data product:
// policy=refuse with a failed contract, or the global data_product_bind_requires_passed gate.
func BindRejection(name, validationStatus, policy string, requirePassed bool) string {
	if allow, _ := ConsumptionAllowed(validationStatus, policy); !allow {
		return "data product '" + name + "' has a failing data contract and consumption_policy=refuse"
	}
	if requirePassed && validationStatus == "failed" {
		return "data product '" + name + "' has a failing data contract (data_product_bind_requires_passed)"
	}
	return ""
}
