package handlers

import (
	"strings"
	"testing"

	"gratia/internal/sqlaccess"
)

func TestDefaultSQLDPPreviewUsesColumnIdentifiers(t *testing.T) {
	cases := []struct {
		schema, relation string
		cols             []string
	}{
		{"meridian", "policies", []string{"policy_id", "email"}},
		{"meridian", "order", []string{"order", "user"}}, // reserved words
	}
	for _, c := range cases {
		quoted := make([]string, len(c.cols))
		for i, col := range c.cols {
			quoted[i] = mysqlQuoteIdent(col)
		}
		raw := defaultSQLDPPreview(c.schema, c.relation, quoted, 5)
		if strings.Contains(raw, `"`) {
			t.Fatalf("default SQL must not use double quotes: %s", raw)
		}
		rel := c.schema + "." + c.relation
		vq, err := sqlaccess.ValidateRelational(raw, sqlaccess.ValidateOptions{
			AllowedSchemas:   []string{c.schema},
			AllowedRelations: map[string]bool{rel: true},
			TableColumns:     map[string][]string{rel: c.cols},
			MaxRows:          5,
		})
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		for _, col := range c.cols {
			if strings.Contains(vq.SQL, "'"+col+"'") {
				t.Fatalf("%s rendered as string literal: %s", col, vq.SQL)
			}
			if !strings.Contains(vq.SQL, `"`+col+`"`) {
				t.Fatalf("%s not rendered as Postgres identifier: %s", col, vq.SQL)
			}
		}
		if !strings.Contains(vq.SQL, `"`+c.schema+`"."`+c.relation+`"`) {
			t.Fatalf("relation not rendered as Postgres identifier: %s", vq.SQL)
		}
	}
}
