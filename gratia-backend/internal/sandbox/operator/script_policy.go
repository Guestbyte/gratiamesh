package operator

import (
	"fmt"
	"strings"
)

// ScriptPolicy is the static source validator level stored in sandboxes.config.script_policy.
type ScriptPolicy string

const (
	ScriptPolicyOpen     ScriptPolicy = "open"
	ScriptPolicyStandard ScriptPolicy = "standard"
	ScriptPolicyStrict   ScriptPolicy = "strict"
)

// EgressMode is sandboxes.config.egress: cluster-internal only vs HTTPS to the internet.
type EgressMode string

const (
	EgressInternal EgressMode = "internal"
	EgressWeb      EgressMode = "web"
)

func NormalizeScriptPolicy(raw string) ScriptPolicy {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(ScriptPolicyStandard):
		return ScriptPolicyStandard
	case string(ScriptPolicyStrict):
		return ScriptPolicyStrict
	default:
		return ScriptPolicyOpen
	}
}

func NormalizeEgressMode(raw string) EgressMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(EgressInternal), "none", "cluster", "api":
		return EgressInternal
	default:
		return EgressWeb
	}
}

// ValidateScriptPolicy rejects dangerous imports/calls for standard/strict.
// Open only requires the execute contract (checked by the caller).
// Uses structural analysis (strip strings/comments; Go go/parser) rather than raw substrings.
func ValidateScriptPolicy(source, runtimeLanguage string, policy ScriptPolicy) error {
	p := NormalizeScriptPolicy(string(policy))
	if p == ScriptPolicyOpen {
		return nil
	}
	lang := NormalizeLanguage(runtimeLanguage)
	switch lang {
	case "nodejs":
		return validateNodeScriptPolicy(source, p)
	case "go":
		return validateGoScriptPolicy(source, p)
	default:
		return validatePythonScriptPolicy(source, p)
	}
}

func policyForbids(policy ScriptPolicy, what string) error {
	return fmt.Errorf("script_policy %s forbids %s", policy, what)
}
