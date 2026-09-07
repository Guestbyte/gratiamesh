package dataproducts

import (
	"encoding/json"
	"fmt"
	"strings"
)

// CertifyGate implements the data contract Gate defined in
// PLAN_DATA_CONTRACTS.md §3.2. It decides whether a data product can be
// promoted to production/published without an admin having to eyeball a
// checklist. Promotion is no longer a blind claim: the gate returns the
// list of unmet contract items so the UI can show exactly what to fix.
//
// The gate is deliberately pure (no DB access): callers load the data
// product and any linked PII registry rows themselves and pass them in.

// ContractItem is one row of the gate checklist.
type ContractItem struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Passed   bool   `json:"passed"`
	Severity string `json:"severity"` // ok | error
	Detail   string `json:"detail,omitempty"`
}

// GateOutcome is the result of running CertifyGate over one data product.
type GateOutcome struct {
	Passed       bool           `json:"passed"`
	Items        []ContractItem `json:"items"`
	HardFailures int            `json:"hard_failures"`
	Warnings     int            `json:"warnings"`
}

// CertifyInput is what the caller knows about the data product and its
// linked catalog state at certification time.
type CertifyInput struct {
	Kind                    string
	Formula                 string
	Grain                   string
	OwnerFunction           string
	QualityRules            any
	HasLinkedPii            bool
	RequireQualityRules     bool
	RequireReconciliationOk bool
	LastReconciliationOk    bool
	HasReconciliation       bool
}

// CertifyGate runs the checklist and returns the outcome. It never throws:
// malformed inputs degrade to unmet items so the admin always gets a
// list instead of a wall of errors.
func CertifyGate(in CertifyInput) GateOutcome {
	items := make([]ContractItem, 0, 8)
	hard := 0

	if in.Kind == "metric" {
		if strings.TrimSpace(in.Formula) == "" {
			hard++
			items = append(items, ContractItem{
				Key: "metric_formula", Label: "Metric formula",
				Passed: false, Severity: "error",
				Detail: "Metric data product requires a formula before production.",
			})
		} else {
			items = append(items, ContractItem{
				Key: "metric_formula", Label: "Metric formula",
				Passed: true, Severity: "ok",
			})
		}
		if strings.TrimSpace(in.Grain) == "" {
			hard++
			items = append(items, ContractItem{
				Key: "metric_grain", Label: "Metric grain",
				Passed: false, Severity: "error",
				Detail: "Metric data product requires a grain (daily, monthly, per-customer…).",
			})
		} else {
			items = append(items, ContractItem{
				Key: "metric_grain", Label: "Metric grain",
				Passed: true, Severity: "ok",
			})
		}
	}

	if strings.TrimSpace(in.OwnerFunction) == "" {
		hard++
		items = append(items, ContractItem{
			Key: "owner", Label: "Owner function",
			Passed: false, Severity: "error",
			Detail: "Assign an owner_function (team, role, or person) to certify this contract.",
		})
	} else {
		items = append(items, ContractItem{
			Key: "owner", Label: "Owner function",
			Passed: true, Severity: "ok",
		})
	}

	if in.RequireQualityRules {
		rc := countQualityRules(in.QualityRules)
		if rc.EnabledFreshnessOrCompleteness == 0 {
			hard++
			items = append(items, ContractItem{
				Key: "quality_rules", Label: "Quality rules",
				Passed: false, Severity: "error",
				Detail: "At least one enabled freshness or completeness rule is required for certification.",
			})
		} else {
			items = append(items, ContractItem{
				Key: "quality_rules", Label: "Quality rules",
				Passed: true, Severity: "ok",
				Detail: fmt.Sprintf("%d enabled rule(s) declared.", rc.EnabledFreshnessOrCompleteness),
			})
		}
	}

	if in.HasLinkedPii {
		items = append(items, ContractItem{
			Key: "pii_handling", Label: "PII handling",
			Passed: true, Severity: "ok",
			Detail: "Linked PII detected; confirm handling policy in the finding.",
		})
	}

	if in.RequireReconciliationOk {
		if !in.HasReconciliation {
			hard++
			items = append(items, ContractItem{
				Key: "reconciliation", Label: "Reconciliation evidence",
				Passed: false, Severity: "error",
				Detail: "No reconciliation run recorded. Run a reconciliation before certifying.",
			})
		} else if !in.LastReconciliationOk {
			hard++
			items = append(items, ContractItem{
				Key: "reconciliation", Label: "Reconciliation evidence",
				Passed: false, Severity: "error",
				Detail: "Last reconciliation failed.",
			})
		} else {
			items = append(items, ContractItem{
				Key: "reconciliation", Label: "Reconciliation evidence",
				Passed: true, Severity: "ok",
			})
		}
	}

	return GateOutcome{
		Passed:       hard == 0,
		Items:        items,
		HardFailures: hard,
		Warnings:     0,
	}
}

type qualityRuleCounts struct {
	Total                          int
	EnabledFreshnessOrCompleteness int
}

func countQualityRules(raw any) qualityRuleCounts {
	out := qualityRuleCounts{}
	if raw == nil {
		return out
	}
	list, ok := raw.([]any)
	if !ok {
		return out
	}
	for _, rule := range list {
		m, ok := rule.(map[string]any)
		if !ok {
			continue
		}
		out.Total++
		enabled := true
		if e, ok := m["enabled"]; ok && e != nil {
			if b, bok := e.(bool); bok {
				enabled = b
			}
		}
		if !enabled {
			continue
		}
		rt := ""
		if t, ok := m["type"]; ok && t != nil {
			if s, sok := t.(string); sok {
				rt = s
			}
		}
		if rt == "freshness" || rt == "completeness" {
			out.EnabledFreshnessOrCompleteness++
		}
	}
	return out
}

// ParseQualityRules decodes the raw JSONB column into a JSON value.
// Returns nil when empty or invalid.
func ParseQualityRules(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return v
}

// NormalizeQualityRules returns a canonical JSON array of contract rules
// with defaults filled in, and error if the shape is invalid.
func NormalizeQualityRules(v any) ([]byte, error) {
	var rules []any
	if v == nil {
		rules = make([]any, 0, 0)
	} else if list, ok := v.([]any); ok {
		rules = list
	} else {
		return nil, fmt.Errorf("quality_rules must be an array")
	}
	for _, r := range rules {
		m, ok := r.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("quality_rules entries must be objects")
		}
		typ := ""
		if t, ok := m["type"]; ok && t != nil {
			if s, sok := t.(string); sok {
				typ = s
			}
		}
		if typ != "freshness" && typ != "completeness" && typ != "validity" {
			return nil, fmt.Errorf("quality_rules[].type must be freshness|completeness|validity")
		}
	}
	raw, err := json.Marshal(rules)
	if err != nil {
		return nil, fmt.Errorf("encode quality_rules: %w", err)
	}
	return raw, nil
}

// IsProductionStatus reports whether a status string should be treated as
// "certified/production" for reads (published is an alias).
func IsProductionStatus(status string) bool {
	return status == "production" || status == "published"
}

// StatusIsCertifiable reports whether a status can be moved to production
// via the gate: draft/suggested/in_review and re-certification of an
// existing production/published row.
func StatusIsCertifiable(status string) bool {
	switch status {
	case "draft", "suggested", "in_review", "production", "published":
		return true
	default:
		return false
	}
}