package eval

import (
	"encoding/json"
	"math"
)

// OperationalConfig is global eval caps from app_settings.eval_operational_config.
type OperationalConfig struct {
	MaxCostUSDPerRun *float64 `json:"max_cost_usd_per_run,omitempty"`
	MaxConcurrency   *int     `json:"max_concurrency,omitempty"`
}

// ParseOperationalConfig reads JSONB from app_settings.
func ParseOperationalConfig(raw []byte) OperationalConfig {
	if len(raw) == 0 {
		return OperationalConfig{}
	}
	var c OperationalConfig
	_ = json.Unmarshal(raw, &c)
	if c.MaxConcurrency != nil && *c.MaxConcurrency < 1 {
		c.MaxConcurrency = nil
	}
	if c.MaxCostUSDPerRun != nil && (math.IsNaN(*c.MaxCostUSDPerRun) || *c.MaxCostUSDPerRun <= 0) {
		c.MaxCostUSDPerRun = nil
	}
	return c
}

// ApplyGlobalBudgets clamps suite budgets with instance-wide ceilings.
func ApplyGlobalBudgets(b BudgetsSpec, global OperationalConfig) BudgetsSpec {
	b = NormalizeBudgets(b)
	if global.MaxConcurrency != nil && *global.MaxConcurrency > 0 {
		cap := *global.MaxConcurrency
		if cap > MaxConcurrency {
			cap = MaxConcurrency
		}
		if b.Concurrency > cap {
			b.Concurrency = cap
		}
	}
	if global.MaxCostUSDPerRun != nil && *global.MaxCostUSDPerRun > 0 {
		cap := *global.MaxCostUSDPerRun
		if b.MaxCostUSD <= 0 || b.MaxCostUSD > cap {
			b.MaxCostUSD = cap
		}
	}
	return b
}

// EnforceGlobalRunCost returns true when accumulated run cost exceeds global cap.
// NormalizeOperationalConfigJSON validates and stores operational config JSONB.
func NormalizeOperationalConfigJSON(raw json.RawMessage) ([]byte, error) {
	c := ParseOperationalConfig(raw)
	b, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// EnforceGlobalRunCost returns true when accumulated run cost exceeds global cap.
func EnforceGlobalRunCost(global OperationalConfig, accumulated float64) bool {
	if global.MaxCostUSDPerRun == nil || *global.MaxCostUSDPerRun <= 0 {
		return false
	}
	return accumulated >= *global.MaxCostUSDPerRun
}
