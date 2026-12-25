package dataproducts

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"
)

const (
	ExtractModeAuto          = "auto"
	ExtractModeTabularStrict = "tabular_strict"
	ExtractModeLLMStructured = "llm_structured"

	LinkModeUpsert     = "upsert"
	LinkModeEnrichOnly = "enrich_only"

	KeyNormalizeNone      = "none"
	KeyNormalizeTrimUpper = "trim_upper"
	KeyNormalizeTrimLower = "trim_lower"

	maxMatchHintRunes = 500
)

// ExtractConfig defines per-link extraction & merge rules on gratia.knowledge_data_products.
// Empty/zero struct preserves legacy single-KB behavior.
type ExtractConfig struct {
	TargetFields  []string `json:"target_fields,omitempty"`
	FileGlobs     []string `json:"file_globs,omitempty"`
	FilenameRegex string   `json:"filename_regex,omitempty"`
	ExtractMode   string   `json:"extract_mode,omitempty"`
	MatchHint     string   `json:"match_hint,omitempty"`
	Mode          string   `json:"mode,omitempty"`
	KeyNormalize  string   `json:"key_normalize,omitempty"`
}

// ParseExtractConfig decodes JSONB bytes; empty/null yields zero-value defaults.
func ParseExtractConfig(raw []byte) (ExtractConfig, error) {
	var cfg ExtractConfig
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" || s == "{}" {
		return cfg, nil
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("extract_config: %w", err)
	}
	cfg.TargetFields = normalizeFieldList(cfg.TargetFields)
	cfg.FileGlobs = trimNonEmpty(cfg.FileGlobs)
	cfg.FilenameRegex = strings.TrimSpace(cfg.FilenameRegex)
	cfg.ExtractMode = strings.ToLower(strings.TrimSpace(cfg.ExtractMode))
	cfg.MatchHint = strings.TrimSpace(cfg.MatchHint)
	cfg.Mode = strings.ToLower(strings.TrimSpace(cfg.Mode))
	cfg.KeyNormalize = strings.ToLower(strings.TrimSpace(cfg.KeyNormalize))
	return cfg, nil
}

// MarshalExtractConfig encodes cfg as compact JSON (empty struct → "{}").
func MarshalExtractConfig(cfg ExtractConfig) ([]byte, error) {
	cfg.TargetFields = normalizeFieldList(cfg.TargetFields)
	cfg.FileGlobs = trimNonEmpty(cfg.FileGlobs)
	cfg.FilenameRegex = strings.TrimSpace(cfg.FilenameRegex)
	cfg.ExtractMode = strings.ToLower(strings.TrimSpace(cfg.ExtractMode))
	cfg.MatchHint = strings.TrimSpace(cfg.MatchHint)
	cfg.Mode = strings.ToLower(strings.TrimSpace(cfg.Mode))
	cfg.KeyNormalize = strings.ToLower(strings.TrimSpace(cfg.KeyNormalize))
	return json.Marshal(cfg)
}

// ValidateExtractConfig checks enums, regex syntax, glob syntax, and field membership against schema.
func ValidateExtractConfig(cfg ExtractConfig, schema AttributeSchema) error {
	switch cfg.ExtractMode {
	case "", ExtractModeAuto, ExtractModeTabularStrict, ExtractModeLLMStructured:
	default:
		return fmt.Errorf("extract_config.extract_mode invalid: %q", cfg.ExtractMode)
	}
	switch cfg.Mode {
	case "", LinkModeUpsert, LinkModeEnrichOnly:
	default:
		return fmt.Errorf("extract_config.mode invalid: %q", cfg.Mode)
	}
	switch cfg.KeyNormalize {
	case "", KeyNormalizeNone, KeyNormalizeTrimUpper, KeyNormalizeTrimLower:
	default:
		return fmt.Errorf("extract_config.key_normalize invalid: %q", cfg.KeyNormalize)
	}
	if len([]rune(cfg.MatchHint)) > maxMatchHintRunes {
		return fmt.Errorf("extract_config.match_hint exceeds %d chars", maxMatchHintRunes)
	}
	for _, g := range cfg.FileGlobs {
		if _, err := path.Match(strings.ToLower(g), "probe"); err != nil {
			return fmt.Errorf("extract_config.file_globs %q invalid: %w", g, err)
		}
	}
	if cfg.FilenameRegex != "" {
		if _, err := regexp.Compile(cfg.FilenameRegex); err != nil {
			return fmt.Errorf("extract_config.filename_regex invalid: %w", err)
		}
	}
	if len(cfg.TargetFields) > 0 && len(schema.Fields) > 0 {
		known := map[string]struct{}{}
		for _, f := range schema.Fields {
			known[strings.ToLower(f.Name)] = struct{}{}
		}
		for _, tf := range cfg.TargetFields {
			n := strings.ToLower(strings.TrimSpace(tf))
			if _, ok := known[n]; !ok {
				return fmt.Errorf("extract_config.target_fields: unknown field %q", tf)
			}
		}
	}
	return nil
}

func (c ExtractConfig) EffectiveExtractMode() string {
	if c.ExtractMode == "" {
		return ExtractModeAuto
	}
	return c.ExtractMode
}

func (c ExtractConfig) EffectiveMode() string {
	if c.Mode == "" {
		return LinkModeUpsert
	}
	return c.Mode
}

// EffectiveKeyNormalize resolves key normalization: explicit value wins; otherwise
// defaults to trim_upper when the DP has >1 linked KB and none for single-KB DPs.
func (c ExtractConfig) EffectiveKeyNormalize(multiKB bool) string {
	if c.KeyNormalize != "" {
		return c.KeyNormalize
	}
	if multiKB {
		return KeyNormalizeTrimUpper
	}
	return KeyNormalizeNone
}

// AllowedFieldSet returns lowercase field names this link may write (target_fields ∪ natural_key),
// or nil when target_fields is empty (all fields allowed).
func (c ExtractConfig) AllowedFieldSet(schema AttributeSchema) map[string]struct{} {
	if len(c.TargetFields) == 0 {
		return nil
	}
	out := make(map[string]struct{}, len(c.TargetFields)+len(schema.NaturalKey))
	for _, f := range c.TargetFields {
		if n := strings.ToLower(strings.TrimSpace(f)); n != "" {
			out[n] = struct{}{}
		}
	}
	for _, nk := range schema.NaturalKey {
		if n := strings.ToLower(strings.TrimSpace(nk)); n != "" {
			out[n] = struct{}{}
		}
	}
	return out
}

// ScopedSchema returns a copy of schema restricted to AllowedFieldSet (for extraction prompts/parsers).
func (c ExtractConfig) ScopedSchema(schema AttributeSchema) AttributeSchema {
	allowed := c.AllowedFieldSet(schema)
	if allowed == nil {
		return schema
	}
	out := schema
	out.Fields = make([]AttributeField, 0, len(allowed))
	for _, f := range schema.Fields {
		if _, ok := allowed[strings.ToLower(f.Name)]; ok {
			out.Fields = append(out.Fields, f)
		}
	}
	return out
}

// RequiredFieldsForLink returns lowercase field names that are required on schema
// and within this link's scope (required ∩ allowed).
func (c ExtractConfig) RequiredFieldsForLink(schema AttributeSchema) []string {
	allowed := c.AllowedFieldSet(schema)
	var out []string
	for _, f := range UserFieldsExcludingSystem(schema) {
		if !f.Required {
			continue
		}
		n := strings.ToLower(f.Name)
		if allowed != nil {
			if _, ok := allowed[n]; !ok {
				continue
			}
		}
		out = append(out, n)
	}
	return out
}

// MatchesDocFilter reports whether fileName passes file_globs (OR, case-insensitive)
// and filename_regex (AND, RE2). Empty filter matches all files.
func (c ExtractConfig) MatchesDocFilter(fileName string) bool {
	if len(c.FileGlobs) > 0 {
		lowerFull := strings.ToLower(fileName)
		lowerBase := strings.ToLower(path.Base(strings.ReplaceAll(fileName, "\\", "/")))
		matched := false
		for _, g := range c.FileGlobs {
			lg := strings.ToLower(strings.TrimSpace(g))
			if lg == "" {
				continue
			}
			if ok, _ := path.Match(lg, lowerBase); ok {
				matched = true
				break
			}
			if ok, _ := path.Match(lg, lowerFull); ok {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if c.FilenameRegex != "" {
		re, err := regexp.Compile(c.FilenameRegex)
		if err != nil || !re.MatchString(fileName) {
			return false
		}
	}
	return true
}

// NormalizeNaturalKey applies key_normalize to one natural_key component.
func NormalizeNaturalKey(v any, mode string) string {
	s := fmt.Sprintf("%v", v)
	switch mode {
	case KeyNormalizeTrimUpper:
		return strings.ToUpper(strings.TrimSpace(s))
	case KeyNormalizeTrimLower:
		return strings.ToLower(strings.TrimSpace(s))
	default:
		return s
	}
}

// FindFieldOverlaps returns non-natural-key fields declared in both a and b.
func FindFieldOverlaps(a, b ExtractConfig, naturalKey []string) []string {
	if len(a.TargetFields) == 0 || len(b.TargetFields) == 0 {
		return nil
	}
	nk := map[string]struct{}{}
	for _, k := range naturalKey {
		nk[strings.ToLower(strings.TrimSpace(k))] = struct{}{}
	}
	inA := map[string]struct{}{}
	for _, f := range a.TargetFields {
		inA[strings.ToLower(strings.TrimSpace(f))] = struct{}{}
	}
	var overlaps []string
	for _, f := range b.TargetFields {
		n := strings.ToLower(strings.TrimSpace(f))
		if _, isNK := nk[n]; isNK {
			continue
		}
		if _, ok := inA[n]; ok {
			overlaps = append(overlaps, n)
		}
	}
	return overlaps
}

func normalizeFieldList(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		n := strings.ToLower(strings.TrimSpace(s))
		if n == "" {
			continue
		}
		if _, ok := seen[n]; ok {
			continue
		}
		seen[n] = struct{}{}
		out = append(out, n)
	}
	return out
}

func trimNonEmpty(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
