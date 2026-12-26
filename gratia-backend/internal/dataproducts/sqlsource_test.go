package dataproducts

import (
	"testing"
)

func TestBuildAndMergeSQLAttributeSchema_Idempotent(t *testing.T) {
	cols := []SQLColumnSpec{
		{Name: "id", DataType: "integer", Nullable: false, PrimaryKey: true},
		{Name: "email", DataType: "character varying", Nullable: false, SuggestedPII: "mask"},
		{Name: "policy_id", DataType: "integer", ForeignKeyRef: "meridian.policies.id"},
	}
	glossary := map[string]string{"policy_id": "Policy ID"}
	schema := BuildSQLAttributeSchema(cols, glossary)
	if len(schema.Fields) != 3 || len(schema.PrimaryKey) != 1 || schema.PrimaryKey[0] != "id" {
		t.Fatalf("unexpected schema: %+v", schema)
	}
	if schema.Fields[1].PIIHandling != "mask" || schema.Fields[2].Ref != "meridian.policies.id" || schema.Fields[2].GlossaryTerm != "Policy ID" {
		t.Fatalf("expected PII/FK/Glossary links: %+v", schema.Fields)
	}

	// Admin manually upgrades email to redact; re-discovery adds new col + drops policy_id + changes id type.
	schema.Fields[1].PIIHandling = "redact"
	nextCols := []SQLColumnSpec{
		{Name: "id", DataType: "bigint"},
		{Name: "email", DataType: "character varying", SuggestedPII: "mask"},
		{Name: "phone", DataType: "character varying", SuggestedPII: "mask"},
	}
	pending, added, drift := MergeSQLSchemaDiff(schema, nil, nextCols)
	if schema.Fields[1].PIIHandling != "redact" {
		t.Fatal("manual PII edit must never be overwritten")
	}
	if len(added) != 1 || added[0] != "phone" || len(pending) != 1 {
		t.Fatalf("expected phone in pending_fields, got added=%v pending=%+v", added, pending)
	}
	if len(drift) != 2 {
		t.Fatalf("expected 2 drift notices (type change + removed col), got %v", drift)
	}
}
