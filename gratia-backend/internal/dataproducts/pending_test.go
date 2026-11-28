package dataproducts

import "testing"

func TestAcceptPendingFieldAdditive(t *testing.T) {
	schema := AttributeSchema{Version: 1, Fields: []AttributeField{{Name: "email", Type: "text"}}}
	pending := []PendingField{
		{Name: "Total Amount", Type: "number", Description: "invoice total", PIIHandling: "bogus"},
		{Name: "email", Type: "int"},
	}

	next, rest, added, err := AcceptPendingField(schema, pending, "total_amount")
	if err != nil || added == nil {
		t.Fatalf("accept: added=%v err=%v", added, err)
	}
	if added.Name != "total_amount" || added.Type != "numeric" || added.PIIHandling != "" {
		t.Fatalf("unexpected field %+v", *added)
	}
	if len(next.Fields) != 2 || len(schema.Fields) != 1 || len(rest) != 1 {
		t.Fatalf("merge not additive: next=%d schema=%d rest=%d", len(next.Fields), len(schema.Fields), len(rest))
	}

	// Existing column: never retyped, only cleared from pending.
	next, rest, added, err = AcceptPendingField(schema, pending, "email")
	if err != nil || added != nil || len(rest) != 1 || next.Fields[0].Type != "text" {
		t.Fatalf("existing column must not change: added=%v err=%v type=%s", added, err, next.Fields[0].Type)
	}

	if _, _, _, err := AcceptPendingField(schema, pending, "missing"); err == nil {
		t.Fatal("missing pending field must error")
	}
	if _, _, _, err := AcceptPendingField(schema, []PendingField{{Name: "created_at", Type: "text"}}, "created_at"); err == nil {
		t.Fatal("reserved system column must be refused")
	}
}

func TestRejectPendingField(t *testing.T) {
	rest, err := RejectPendingField([]PendingField{{Name: "a"}, {Name: "b"}}, "a")
	if err != nil || len(rest) != 1 || rest[0].Name != "b" {
		t.Fatalf("reject: %v %v", rest, err)
	}
	if _, err := RejectPendingField(rest, "a"); err == nil {
		t.Fatal("expected not found")
	}
}
