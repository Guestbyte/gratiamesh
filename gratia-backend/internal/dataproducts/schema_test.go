package dataproducts

import (
	"fmt"
	"testing"
)

func TestValidateAttributeSchema_OK(t *testing.T) {
	s := AttributeSchema{
		Version:    1,
		PrimaryKey: []string{"external_key"},
		NaturalKey: []string{"party_name"},
		Fields: []AttributeField{
			{Name: "external_key", Type: "text", Required: true},
			{Name: "party_name", Type: "text", Required: true, Description: "Party"},
			{Name: "amount_eur", Type: "numeric"},
		},
	}
	if err := ValidateAttributeSchema(s); err != nil {
		t.Fatal(err)
	}
}

func TestValidateAttributeSchema_TooMany(t *testing.T) {
	fields := make([]AttributeField, 33)
	for i := range fields {
		fields[i] = AttributeField{Name: fmt.Sprintf("field_%d", i), Type: "text"}
	}
	if err := ValidateAttributeSchema(AttributeSchema{Fields: fields}); err == nil {
		t.Fatal("expected error")
	}
}

func TestSuggestedSchemaFromEvidence(t *testing.T) {
	s := SuggestedSchemaFromEvidence(map[string]any{
		"columns": []any{"Party Name", "amount_eur"},
	}, nil)
	if len(s.Fields) != 2 {
		t.Fatalf("fields=%d %#v", len(s.Fields), s.Fields)
	}
}

func TestExternalKeyNatural(t *testing.T) {
	s := AttributeSchema{NaturalKey: []string{"a"}}
	k1 := ExternalKeyFromValues(s, map[string]any{"a": "x"}, "doc", 0)
	k2 := ExternalKeyFromValues(s, map[string]any{"a": "x"}, "doc", 1)
	if k1 != k2 {
		t.Fatal("natural key should be stable")
	}
	k3 := ExternalKeyFromValues(AttributeSchema{}, nil, "doc", 2)
	if k3 != "doc:2" {
		t.Fatalf("got %s", k3)
	}
}

func TestValidateAttributeSchemaCoerceFalseRequiresText(t *testing.T) {
	off := false
	ok := AttributeSchema{Fields: []AttributeField{{Name: "sku", Type: "text", Coerce: &off}}}
	if err := ValidateAttributeSchema(ok); err != nil {
		t.Fatal(err)
	}
	bad := AttributeSchema{Fields: []AttributeField{{Name: "qty", Type: "int", Coerce: &off}}}
	if err := ValidateAttributeSchema(bad); err == nil {
		t.Fatal("coerce=false on int must be rejected")
	}
}
