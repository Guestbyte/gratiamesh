package dataproducts

import (
	"encoding/json"
	"fmt"
	"strings"
)

// PendingField is a column proposed by Data Intelligence that an admin has not
// accepted yet. It never touches the live schema until AcceptPendingField.
type PendingField struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	PIIHandling string `json:"pii_handling,omitempty"`
}

// ParsePendingFields decodes data_products.pending_fields; bad JSON → empty.
func ParsePendingFields(raw []byte) []PendingField {
	var out []PendingField
	if len(raw) == 0 || json.Unmarshal(raw, &out) != nil {
		return []PendingField{}
	}
	if out == nil {
		return []PendingField{}
	}
	return out
}

func pendingKey(name string) string { return slugField(name) }

// RejectPendingField removes name from pending; error when absent.
func RejectPendingField(pending []PendingField, name string) ([]PendingField, error) {
	key := pendingKey(name)
	out := make([]PendingField, 0, len(pending))
	found := false
	for _, p := range pending {
		if pendingKey(p.Name) == key {
			found = true
			continue
		}
		out = append(out, p)
	}
	if !found {
		return nil, fmt.Errorf("pending field %q not found", name)
	}
	return out, nil
}

// AcceptPendingField merges one pending column into schema, additive only: an
// existing field is never retyped, renamed or dropped (it is just dropped from
// pending). added reports whether the schema gained a column (callers ALTER the
// live table only then).
func AcceptPendingField(schema AttributeSchema, pending []PendingField, name string) (next AttributeSchema, remaining []PendingField, added *AttributeField, err error) {
	key := pendingKey(name)
	var pf *PendingField
	for i := range pending {
		if pendingKey(pending[i].Name) == key {
			pf = &pending[i]
			break
		}
	}
	if pf == nil {
		return schema, nil, nil, fmt.Errorf("pending field %q not found", name)
	}
	remaining, _ = RejectPendingField(pending, name)
	next = schema
	next.Fields = append([]AttributeField(nil), schema.Fields...)
	for _, f := range schema.Fields {
		if strings.EqualFold(f.Name, key) {
			return next, remaining, nil, nil
		}
	}
	if key == "" || key == "external_key" || key == "document_id" {
		return schema, nil, nil, fmt.Errorf("pending field %q has an invalid or reserved name", name)
	}
	if _, sys := reservedSystemCols[key]; sys {
		return schema, nil, nil, fmt.Errorf("pending field %q is a reserved system column", name)
	}
	field := AttributeField{
		Name:        key,
		Type:        normalizePendingType(pf.Type),
		Description: pf.Description,
	}
	switch pf.PIIHandling {
	case "allow", "mask", "redact", "block":
		field.PIIHandling = pf.PIIHandling
	}
	next.Fields = append(next.Fields, field)
	if err := ValidateAttributeSchema(next); err != nil {
		return schema, nil, nil, err
	}
	return next, remaining, &field, nil
}

func normalizePendingType(t string) string {
	if c, _, err := NormalizeType(t); err == nil {
		return c
	}
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "number", "decimal", "money", "currency":
		return "numeric"
	case "integer":
		return "int"
	case "datetime", "timestamp":
		return "timestamptz"
	case "bool":
		return "boolean"
	case "json", "object":
		return "jsonb"
	default:
		return "text"
	}
}
