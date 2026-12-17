package dataproducts

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

const MaxUserFields = 32

var allowedTypes = map[string]string{
	"text":        "TEXT",
	"boolean":     "BOOLEAN",
	"int":         "INTEGER",
	"int4":        "INTEGER",
	"bigint":      "BIGINT",
	"int8":        "BIGINT",
	"numeric":     "NUMERIC",
	"float":       "DOUBLE PRECISION",
	"float8":      "DOUBLE PRECISION",
	"timestamptz": "TIMESTAMPTZ",
	"date":        "DATE",
	"uuid":        "UUID",
	"jsonb":       "JSONB",
}

var reservedSystemCols = map[string]struct{}{
	"id": {}, "external_key": {}, "document_id": {}, "source": {},
	"source_missing": {}, "override_fields": {}, "deleted_at": {},
	"created_at": {}, "updated_at": {}, "created_by": {},
}

var fieldNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// AttributeField is one user-declared column in attribute_schema.
type AttributeField struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	Required     bool   `json:"required,omitempty"`
	Unique       bool   `json:"unique,omitempty"`
	Index        string `json:"index,omitempty"`
	Description  string `json:"description,omitempty"`
	ExtractHint  string `json:"extract_hint,omitempty"`
	PIIHandling  string `json:"pii_handling,omitempty"`
	GlossaryTerm string `json:"glossary_term,omitempty"`
	Ref          string `json:"ref,omitempty"`
	// Coerce=false keeps identifier-like values verbatim (leading zeros, long digits); text only.
	Coerce *bool `json:"coerce,omitempty"`
}

// CoerceEnabled reports whether extractors may reinterpret the value (default true).
func (f AttributeField) CoerceEnabled() bool { return f.Coerce == nil || *f.Coerce }

// AttributeSchema is the catalog contract for DP records (not the row store).
type AttributeSchema struct {
	Version    int              `json:"version"`
	PrimaryKey []string         `json:"primary_key,omitempty"`
	NaturalKey []string         `json:"natural_key,omitempty"`
	Fields     []AttributeField `json:"fields"`
}

// ParseAttributeSchema decodes JSONB; empty → zero schema.
func ParseAttributeSchema(raw []byte) (AttributeSchema, error) {
	if len(raw) == 0 || string(raw) == "{}" || string(raw) == "null" {
		return AttributeSchema{Version: 1, Fields: nil}, nil
	}
	var s AttributeSchema
	if err := json.Unmarshal(raw, &s); err != nil {
		return AttributeSchema{}, fmt.Errorf("attribute_schema: %w", err)
	}
	if s.Version == 0 {
		s.Version = 1
	}
	return s, nil
}

// NormalizeType maps aliases to canonical schema type.
func NormalizeType(t string) (string, string, error) {
	key := strings.ToLower(strings.TrimSpace(t))
	// LLM / pending aliases (propose_llm uses "number"; pending used these before).
	switch key {
	case "number", "decimal", "money", "currency":
		key = "numeric"
	case "integer":
		key = "int"
	case "datetime", "timestamp":
		key = "timestamptz"
	case "bool":
		key = "boolean"
	case "json", "object":
		key = "jsonb"
	}
	pg, ok := allowedTypes[key]
	if !ok {
		return "", "", fmt.Errorf("unsupported type %q", t)
	}
	canon := key
	switch key {
	case "int4":
		canon = "int"
	case "int8":
		canon = "bigint"
	case "float8":
		canon = "float"
	}
	return canon, pg, nil
}

// ValidateAttributeSchema checks hard limits and shape. reserved names that
// map to system columns (external_key, document_id) are allowed in fields.
func ValidateAttributeSchema(s AttributeSchema) error {
	if len(s.Fields) > MaxUserFields {
		return fmt.Errorf("attribute_schema: at most %d user fields", MaxUserFields)
	}
	seen := map[string]struct{}{}
	jsonbCount := 0
	fieldSet := map[string]struct{}{}
	for i, f := range s.Fields {
		name := strings.ToLower(strings.TrimSpace(f.Name))
		if !fieldNameRe.MatchString(name) {
			return fmt.Errorf("attribute_schema.fields[%d].name invalid", i)
		}
		if _, dup := seen[name]; dup {
			return fmt.Errorf("attribute_schema: duplicate field %q", name)
		}
		seen[name] = struct{}{}
		fieldSet[name] = struct{}{}
		if _, sys := reservedSystemCols[name]; sys && name != "external_key" && name != "document_id" {
			return fmt.Errorf("attribute_schema: %q is a reserved system column", name)
		}
		canon, _, err := NormalizeType(f.Type)
		if err != nil {
			return fmt.Errorf("attribute_schema.fields[%d]: %w", i, err)
		}
		if canon == "jsonb" {
			jsonbCount++
		}
		if !f.CoerceEnabled() && canon != "text" {
			return fmt.Errorf("attribute_schema.fields[%d]: coerce=false requires type text", i)
		}
	}
	if jsonbCount > 1 {
		return fmt.Errorf("attribute_schema: at most one jsonb field")
	}
	for _, pk := range s.PrimaryKey {
		if _, ok := fieldSet[strings.ToLower(pk)]; !ok && strings.ToLower(pk) != "external_key" {
			return fmt.Errorf("attribute_schema: primary_key %q not in fields", pk)
		}
	}
	for _, nk := range s.NaturalKey {
		if _, ok := fieldSet[strings.ToLower(nk)]; !ok {
			return fmt.Errorf("attribute_schema: natural_key %q not in fields", nk)
		}
	}
	return nil
}

// UserFieldsExcludingSystem returns fields that need physical DDL columns
// beyond the always-present system set (skips external_key/document_id aliases).
func UserFieldsExcludingSystem(s AttributeSchema) []AttributeField {
	out := make([]AttributeField, 0, len(s.Fields))
	for _, f := range s.Fields {
		n := strings.ToLower(f.Name)
		if n == "external_key" || n == "document_id" {
			continue
		}
		out = append(out, f)
	}
	return out
}

// SanitizeRelationName builds dp_<slug> suitable for PG identifiers.
func SanitizeRelationName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	b.WriteString("dp_")
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := b.String()
	out = regexp.MustCompile(`_+`).ReplaceAllString(out, "_")
	out = strings.Trim(out, "_")
	if out == "dp" || out == "" {
		out = "dp_product"
	}
	if len(out) > 48 {
		out = out[:48]
	}
	return out
}

// MarshalAttributeSchema encodes for storage.
func MarshalAttributeSchema(s AttributeSchema) ([]byte, error) {
	if s.Version == 0 {
		s.Version = 1
	}
	if s.Fields == nil {
		s.Fields = []AttributeField{}
	}
	return json.Marshal(s)
}

// SuggestedSchemaFromEvidence builds a draft schema from discovery evidence columns/keys.
func SuggestedSchemaFromEvidence(evidence map[string]any, payload map[string]any) AttributeSchema {
	s := AttributeSchema{Version: 1, PrimaryKey: []string{"external_key"}, Fields: nil}
	var names []string
	appendNames := func(list []any) {
		for _, c := range list {
			switch v := c.(type) {
			case string:
				names = append(names, v)
			case map[string]any:
				if n, ok := v["name"].(string); ok {
					names = append(names, n)
				}
			}
		}
	}
	if cols, ok := evidence["columns"].([]any); ok {
		appendNames(cols)
	}
	if keys, ok := evidence["keys"].([]any); ok {
		appendNames(keys)
	}
	// DI LLM writes "fields"; older paths used "suggested_fields".
	for _, src := range []map[string]any{payload, evidence} {
		if src == nil {
			continue
		}
		if sf, ok := src["fields"].([]any); ok {
			appendNames(sf)
		}
		if sf, ok := src["suggested_fields"].([]any); ok {
			appendNames(sf)
		}
	}
	seen := map[string]struct{}{}
	for _, raw := range names {
		n := slugField(raw)
		if n == "" || n == "external_key" || n == "document_id" {
			continue
		}
		if _, ok := seen[n]; ok {
			continue
		}
		if _, sys := reservedSystemCols[n]; sys {
			continue
		}
		seen[n] = struct{}{}
		typ := "text"
		asNK := false
		if m, ok := findSuggestedField(payload, evidence, raw); ok {
			if t, ok := m["type"].(string); ok && t != "" {
				if c, _, err := NormalizeType(t); err == nil {
					typ = c
				}
			}
			if d, ok := m["description"].(string); ok && strings.TrimSpace(d) != "" {
				raw = d
			}
			if b, ok := m["natural_key"].(bool); ok && b {
				asNK = true
			}
		}
		s.Fields = append(s.Fields, AttributeField{
			Name:        n,
			Type:        typ,
			Description: raw,
		})
		if asNK {
			s.NaturalKey = appendUniqueFold(s.NaturalKey, n)
		}
		if len(s.Fields) >= MaxUserFields {
			break
		}
	}
	if len(s.NaturalKey) == 0 {
		s.NaturalKey = GuessNaturalKey(s.Fields)
	}
	return s
}

// GuessNaturalKey picks stable business identifiers when LLM did not mark natural_key.
// Prefer *_number / *_id / code-like names; at most two fields.
func GuessNaturalKey(fields []AttributeField) []string {
	var out []string
	prefer := []string{"policy_number", "contract_number", "account_number", "invoice_number", "order_id", "external_id", "code"}
	byName := map[string]struct{}{}
	for _, f := range fields {
		byName[strings.ToLower(f.Name)] = struct{}{}
	}
	for _, p := range prefer {
		if _, ok := byName[p]; ok {
			out = append(out, p)
			break
		}
	}
	if len(out) > 0 {
		return out
	}
	for _, f := range fields {
		n := strings.ToLower(f.Name)
		if strings.HasSuffix(n, "_number") || strings.HasSuffix(n, "_id") || n == "sku" || n == "iban" {
			out = append(out, n)
			if len(out) >= 2 {
				break
			}
		}
	}
	return out
}

func appendUniqueFold(list []string, v string) []string {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" {
		return list
	}
	for _, x := range list {
		if strings.EqualFold(x, v) {
			return list
		}
	}
	return append(list, v)
}

func findSuggestedField(payload, evidence map[string]any, raw string) (map[string]any, bool) {
	for _, src := range []map[string]any{payload, evidence} {
		if src == nil {
			continue
		}
		for _, key := range []string{"fields", "suggested_fields"} {
			sf, ok := src[key].([]any)
			if !ok {
				continue
			}
			for _, c := range sf {
				m, ok := c.(map[string]any)
				if !ok {
					continue
				}
				if n, _ := m["name"].(string); strings.EqualFold(n, raw) || strings.EqualFold(slugField(n), slugField(raw)) {
					return m, true
				}
			}
		}
	}
	return nil, false
}

func slugField(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for i, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			if i == 0 && r >= '0' && r <= '9' {
				b.WriteByte('f')
			}
			b.WriteRune(r)
		} else if r == ' ' || r == '-' {
			b.WriteByte('_')
		}
	}
	out := regexp.MustCompile(`_+`).ReplaceAllString(b.String(), "_")
	out = strings.Trim(out, "_")
	if !fieldNameRe.MatchString(out) {
		return ""
	}
	return out
}
