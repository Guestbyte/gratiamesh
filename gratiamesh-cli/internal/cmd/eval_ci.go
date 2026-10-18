package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

var (
	evalFailOnRegression bool
	evalMinPassRate      float64 = -1
)

func evalCIGatesEnabled() bool {
	return evalFailOnRegression || evalMinPassRate >= 0
}

// enforceEvalRunCI exits non-zero when CI gates fail (used with --wait).
func enforceEvalRunCI(cmd *cobra.Command, run map[string]any) {
	if !evalCIGatesEnabled() {
		return
	}
	if run == nil {
		dief("eval run response empty")
	}
	status := field(run, "status")
	if status != "completed" {
		dief("eval CI gate: run status=%s (expected completed)", status)
	}
	summary := evalNestedMap(run, "summary")
	passRate := evalFloat(summary, "pass_rate")
	if evalMinPassRate >= 0 && passRate < evalMinPassRate {
		dief("eval CI gate: pass_rate %.3f < min %.3f", passRate, evalMinPassRate)
	}
	if evalFailOnRegression {
		comp := evalNestedMap(run, "comparison")
		if reg, ok := comp["regression"].(bool); ok && reg {
			delta := evalFloat(comp, "delta_pp")
			dief("eval CI gate: regression detected (delta_pp %.2f)", delta)
		}
	}
	fmt.Fprintln(cmd.ErrOrStderr(), "eval CI gate: passed")
}

func evalNestedMap(m map[string]any, key string) map[string]any {
	if m == nil {
		return nil
	}
	raw := m[key]
	switch v := raw.(type) {
	case map[string]any:
		return v
	case json.RawMessage:
		var out map[string]any
		if json.Unmarshal(v, &out) == nil {
			return out
		}
	case []byte:
		var out map[string]any
		if json.Unmarshal(v, &out) == nil {
			return out
		}
	case string:
		var out map[string]any
		if json.Unmarshal([]byte(v), &out) == nil {
			return out
		}
	}
	return nil
}

func evalFloat(m map[string]any, key string) float64 {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case float64:
		return v
	case json.Number:
		f, _ := v.Float64()
		return f
	case int:
		return float64(v)
	case int64:
		return float64(v)
	default:
		return 0
	}
}
