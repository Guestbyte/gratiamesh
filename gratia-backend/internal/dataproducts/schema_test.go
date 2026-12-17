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

func TestSuggestedSchemaFromEvidence_LLMFieldsTypes(t *testing.T) {
	// DI propose_llm stores typed fields under payload/evidence "fields" (not suggested_fields).
	payload := map[string]any{
		"fields": []any{
			map[string]any{"name": "policy_number", "type": "text", "natural_key": true},
			map[string]any{"name": "annual_premium", "type": "number"},
			map[string]any{"name": "policy_start_date", "type": "date"},
		},
	}
	evidence := map[string]any{
		"columns": []any{"policy_number", "annual_premium", "policy_start_date"},
		"fields":  payload["fields"],
	}
	s := SuggestedSchemaFromEvidence(evidence, payload)
	if len(s.Fields) != 3 {
		t.Fatalf("fields=%d %#v", len(s.Fields), s.Fields)
	}
	byName := map[string]string{}
	for _, f := range s.Fields {
		byName[f.Name] = f.Type
	}
	if byName["annual_premium"] != "numeric" {
		t.Fatalf("annual_premium type=%q want numeric", byName["annual_premium"])
	}
	if byName["policy_start_date"] != "date" {
		t.Fatalf("policy_start_date type=%q want date", byName["policy_start_date"])
	}
	if len(s.NaturalKey) != 1 || s.NaturalKey[0] != "policy_number" {
		t.Fatalf("natural_key=%v want [policy_number]", s.NaturalKey)
	}
}

func TestGuessNaturalKey(t *testing.T) {
	got := GuessNaturalKey([]AttributeField{
		{Name: "named_insured", Type: "text"},
		{Name: "policy_number", Type: "text"},
	})
	if len(got) != 1 || got[0] != "policy_number" {
		t.Fatalf("got %v", got)
	}
}

func TestNormalizeType_NumberAlias(t *testing.T) {
	c, _, err := NormalizeType("number")
	if err != nil || c != "numeric" {
		t.Fatalf("got %q %v", c, err)
	}
}

func TestExternalKeyNatural(t *testing.T) {
	s := AttributeSchema{NaturalKey: []string{"a"}}
	k1 := ExternalKeyFromValues(s, map[string]any{"a": "x"}, "doc", 0)
	k2 := ExternalKeyFromValues(s, map[string]any{"a": "x"}, "doc", 1)
	if k1 != k2 {
		t.Fatal("natural key should be stable")
	}
	if ExternalKeyFromValues(s, map[string]any{"a": ""}, "doc", 0) != "" {
		t.Fatal("empty natural key parts must yield empty ek")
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
