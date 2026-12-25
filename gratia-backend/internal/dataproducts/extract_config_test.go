package dataproducts

import (
	"strings"
	"testing"
)

func TestExtractConfigParseAndValidate(t *testing.T) {
	schema := AttributeSchema{
		Version:    1,
		NaturalKey: []string{"policy_number"},
		Fields: []AttributeField{
			{Name: "policy_number", Type: "text", Required: true},
			{Name: "insured_name", Type: "text", Required: true},
			{Name: "region", Type: "text"},
			{Name: "reserve_amount", Type: "numeric", Required: true},
		},
	}

	// Empty / {} defaults
	for _, raw := range []string{"", "null", "{}"} {
		cfg, err := ParseExtractConfig([]byte(raw))
		if err != nil {
			t.Fatalf("parse %q: %v", raw, err)
		}
		if err := ValidateExtractConfig(cfg, schema); err != nil {
			t.Fatalf("validate %q: %v", raw, err)
		}
		if cfg.EffectiveExtractMode() != ExtractModeAuto || cfg.EffectiveMode() != LinkModeUpsert {
			t.Fatalf("unexpected defaults: %+v", cfg)
		}
		if cfg.EffectiveKeyNormalize(false) != KeyNormalizeNone {
			t.Fatalf("single-KB default must be none, got %q", cfg.EffectiveKeyNormalize(false))
		}
		if cfg.EffectiveKeyNormalize(true) != KeyNormalizeTrimUpper {
			t.Fatalf("multi-KB default must be trim_upper, got %q", cfg.EffectiveKeyNormalize(true))
		}
	}

	// Full valid config
	validJSON := []byte(`{"target_fields":["reserve_amount"],"file_globs":["claims_*.xlsx"],"filename_regex":"^claims_","extract_mode":"llm_structured","match_hint":"EUR amounts","mode":"enrich_only","key_normalize":"trim_upper"}`)
	cfg, err := ParseExtractConfig(validJSON)
	if err != nil {
		t.Fatalf("parse valid: %v", err)
	}
	if err := ValidateExtractConfig(cfg, schema); err != nil {
		t.Fatalf("validate valid: %v", err)
	}

	// Invalid cases
	badCases := []ExtractConfig{
		{ExtractMode: "magic"},
		{Mode: "delete_all"},
		{KeyNormalize: "reverse"},
		{FilenameRegex: "[unclosed"},
		{FileGlobs: []string{"[bad"}},
		{TargetFields: []string{"nonexistent"}},
		{MatchHint: strings.Repeat("x", 501)},
	}
	for i, bc := range badCases {
		if err := ValidateExtractConfig(bc, schema); err == nil {
			t.Fatalf("badCases[%d] expected error, got nil", i)
		}
	}

	// Overlaps (excluding natural_key)
	a := ExtractConfig{TargetFields: []string{"policy_number", "region"}}
	b := ExtractConfig{TargetFields: []string{"policy_number", "region", "reserve_amount"}}
	overlaps := FindFieldOverlaps(a, b, schema.NaturalKey)
	if len(overlaps) != 1 || overlaps[0] != "region" {
		t.Fatalf("overlaps=%v want [region]", overlaps)
	}
}

func TestMatchesDocFilter(t *testing.T) {
	cfg := ExtractConfig{
		FileGlobs:     []string{"claims_*.xlsx", "loss_*.csv"},
		FilenameRegex: `2026`,
	}
	if !cfg.MatchesDocFilter("CLAIMS_2026.XLSX") {
		t.Fatal("expected case-insensitive glob + regex match")
	}
	if !cfg.MatchesDocFilter("folder/loss_2026.csv") {
		t.Fatal("expected basename glob match")
	}
	if cfg.MatchesDocFilter("claims_2025.xlsx") {
		t.Fatal("regex 2026 should reject 2025")
	}
	if cfg.MatchesDocFilter("notes_2026.txt") {
		t.Fatal("glob should reject notes_2026.txt")
	}
	if !(ExtractConfig{}).MatchesDocFilter("anything.pdf") {
		t.Fatal("empty filter must match everything")
	}
}

func TestKeyNormalizeAndExternalKey(t *testing.T) {
	schema := AttributeSchema{
		Version:    1,
		NaturalKey: []string{"policy_number"},
		Fields:     []AttributeField{{Name: "policy_number", Type: "text"}},
	}
	kUpper1 := ExternalKeyFromValuesNormalized(schema, map[string]any{"policy_number": " com-0000053 "}, "d1", 0, KeyNormalizeTrimUpper)
	kUpper2 := ExternalKeyFromValuesNormalized(schema, map[string]any{"policy_number": "COM-0000053"}, "d2", 0, KeyNormalizeTrimUpper)
	if kUpper1 == "" || kUpper1 != kUpper2 {
		t.Fatalf("trim_upper mismatch: %q vs %q", kUpper1, kUpper2)
	}
	kNone1 := ExternalKeyFromValuesNormalized(schema, map[string]any{"policy_number": "com-0000053"}, "d1", 0, KeyNormalizeNone)
	kNone2 := ExternalKeyFromValuesNormalized(schema, map[string]any{"policy_number": "COM-0000053"}, "d2", 0, KeyNormalizeNone)
	if kNone1 == kNone2 {
		t.Fatal("none mode must preserve case distinction")
	}
	kLower1 := ExternalKeyFromValuesNormalized(schema, map[string]any{"policy_number": "  COM-1 "}, "d1", 0, KeyNormalizeTrimLower)
	kLower2 := ExternalKeyFromValuesNormalized(schema, map[string]any{"policy_number": "com-1"}, "d2", 0, KeyNormalizeTrimLower)
	if kLower1 != kLower2 {
		t.Fatalf("trim_lower mismatch: %q vs %q", kLower1, kLower2)
	}
}

func TestScopedSchemaAndRequiredFields(t *testing.T) {
	schema := AttributeSchema{
		Version:    1,
		NaturalKey: []string{"policy_number"},
		Fields: []AttributeField{
			{Name: "policy_number", Type: "text", Required: true},
			{Name: "insured_name", Type: "text", Required: true},
			{Name: "reserve_amount", Type: "numeric", Required: true},
			{Name: "adjuster", Type: "text"},
		},
	}
	cfg := ExtractConfig{TargetFields: []string{"reserve_amount", "adjuster"}}
	scoped := cfg.ScopedSchema(schema)
	if len(scoped.Fields) != 3 { // policy_number (NK) + reserve_amount + adjuster
		t.Fatalf("scoped fields=%d want 3: %+v", len(scoped.Fields), scoped.Fields)
	}
	req := cfg.RequiredFieldsForLink(schema)
	// policy_number + reserve_amount (NOT insured_name, owned by other KB)
	if len(req) != 2 {
		t.Fatalf("required=%v want [policy_number reserve_amount]", req)
	}
}
