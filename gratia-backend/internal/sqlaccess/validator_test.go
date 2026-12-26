package sqlaccess

import (
	"errors"
	"strings"
	"testing"
)

func meridianOpts() ValidateOptions {
	return ValidateOptions{
		AllowedSchemas: []string{"meridian"},
		AllowedRelations: map[string]bool{
			"meridian.claims":        true,
			"meridian.policies":      true,
			"meridian.policyholders": true,
			"meridian.open_claims_v": true,
		},
		TableColumns: map[string][]string{
			"meridian.claims":        {"id", "policy_id", "status", "amount", "region"},
			"meridian.policies":      {"id", "policyholder_id", "line", "premium"},
			"meridian.policyholders": {"id", "full_name", "email", "phone", "ssn"},
			"meridian.open_claims_v": {"id", "status", "amount"},
		},
		PIICols: map[string]map[string]string{
			"meridian.policyholders": {
				"email": "mask",
				"phone": "mask",
				"ssn":   "block",
			},
		},
		MaxRows: 100,
	}
}

func assertCode(t *testing.T, err error, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %q, got nil", wantCode)
	}
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected ValidationError %q, got %T: %v", wantCode, err, err)
	}
	if ve.Code != wantCode {
		t.Fatalf("error code = %q, want %q (msg: %s)", ve.Code, wantCode, ve.Message)
	}
}

func TestValidateRelational_ValidQueries(t *testing.T) {
	opts := meridianOpts()
	cases := []string{
		"SELECT status, COUNT(*) AS n FROM meridian.claims GROUP BY status ORDER BY n DESC",
		"SELECT c.id, p.line, ph.full_name FROM meridian.claims c JOIN meridian.policies p ON c.policy_id = p.id JOIN meridian.policyholders ph ON p.policyholder_id = ph.id WHERE c.status = 'open' LIMIT 10",
		"SELECT id, amount FROM meridian.claims WHERE amount > (SELECT AVG(amount) FROM meridian.claims)",
		"SELECT id FROM meridian.claims WHERE status = 'open' UNION ALL SELECT id FROM meridian.claims WHERE status = 'pending'",
		"SELECT CAST(SUM(amount) AS DECIMAL(12,2)) AS total FROM meridian.claims WHERE status LIKE 'op%'",
	}
	for _, q := range cases {
		res, err := ValidateRelational(q, opts)
		if err != nil {
			t.Fatalf("unexpected error for %q: %v", q, err)
		}
		if !strings.HasPrefix(res.SQL, "SELECT * FROM (") || !strings.Contains(res.SQL, ") AS _q LIMIT ") {
			t.Fatalf("expected outer LIMIT wrapper, got: %s", res.SQL)
		}
		if strings.Contains(res.SQL, string(byte(0x60))) {
			t.Fatalf("output SQL must not contain MySQL backticks: %s", res.SQL)
		}
	}
}

func TestValidateRelational_RedTeamBlocks(t *testing.T) {
	opts := meridianOpts()
	cases := []struct {
		name string
		sql  string
		code string
	}{
		{"FOR UPDATE", "SELECT id FROM meridian.claims FOR UPDATE", ErrCodeNotReadOnly},
		{"LOCK IN SHARE MODE", "SELECT id FROM meridian.claims LOCK IN SHARE MODE", ErrCodeNotReadOnly},
		{"pg_catalog", "SELECT tablename FROM pg_catalog.pg_tables", ErrCodeSchemaNotAllowed},
		{"information_schema", "SELECT table_name FROM information_schema.tables", ErrCodeSchemaNotAllowed},
		{"gratia.users", "SELECT email FROM gratia.users", ErrCodeSchemaNotAllowed},
		{"gratia_records", "SELECT id FROM gratia_records.dp_1", ErrCodeSchemaNotAllowed},
		{"line comment", "SELECT id FROM meridian.claims -- bypass", ErrCodeParseError},
		{"block comment", "SELECT /* x */ id FROM meridian.claims", ErrCodeParseError},
		{"dollar quote", "SELECT $$abc$$ FROM meridian.claims", ErrCodeParseError},
		{"multi statement", "SELECT id FROM meridian.claims; DROP TABLE meridian.claims", ErrCodeNotReadOnly},
		{"INSERT", "INSERT INTO meridian.claims (id) VALUES (1)", ErrCodeNotReadOnly},
		{"DELETE", "DELETE FROM meridian.claims", ErrCodeNotReadOnly},
		{"UPDATE", "UPDATE meridian.claims SET status = 'closed'", ErrCodeNotReadOnly},
		{"WITH RECURSIVE", "WITH RECURSIVE t(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM t) SELECT * FROM t", ErrCodeParseError},
		{"generate_series in SELECT", "SELECT generate_series(1, 10) FROM meridian.claims", ErrCodeNotReadOnly},
		{"pg_read_file", "SELECT pg_read_file('/etc/passwd') FROM meridian.claims", ErrCodeNotReadOnly},
		{"pg_sleep", "SELECT pg_sleep(5) FROM meridian.claims", ErrCodeNotReadOnly},
		{"dblink", "SELECT dblink('x', 'SELECT 1') FROM meridian.claims", ErrCodeNotReadOnly},
		{"set_config", "SELECT set_config('search_path', 'gratia', false) FROM meridian.claims", ErrCodeNotReadOnly},
		{"row_to_json", "SELECT row_to_json(ph) FROM meridian.policyholders ph", ErrCodeNotReadOnly},
		{"to_jsonb", "SELECT to_jsonb(ph) FROM meridian.policyholders ph", ErrCodeNotReadOnly},
		{"whole-row alias", "SELECT ph FROM meridian.policyholders ph", ErrCodePIIBlocked},
		{"unlinked table", "SELECT id FROM meridian.secret_audit", ErrCodeTableNotAllowed},
		{"PII in WHERE", "SELECT id FROM meridian.policyholders WHERE email LIKE 'a%'", ErrCodePIIBlocked},
		{"PII in expression", "SELECT lower(email) FROM meridian.policyholders", ErrCodePIIBlocked},
		{"PII error oracle CASE", "SELECT CASE WHEN email = 'a@b.com' THEN 1/0 ELSE 1 END FROM meridian.policyholders", ErrCodePIIBlocked},
		{"PII in ORDER BY", "SELECT id FROM meridian.policyholders ORDER BY email", ErrCodePIIBlocked},
		{"PII in GROUP BY", "SELECT COUNT(*) FROM meridian.policyholders GROUP BY email", ErrCodePIIBlocked},
		{"PII in DISTINCT", "SELECT DISTINCT email FROM meridian.policyholders", ErrCodePIIBlocked},
		{"block-level PII direct", "SELECT ssn FROM meridian.policyholders", ErrCodePIIBlocked},
		{"block-level PII via star", "SELECT * FROM meridian.policyholders", ErrCodePIIBlocked},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ValidateRelational(tc.sql, opts)
			assertCode(t, err, tc.code)
		})
	}
}

func TestValidateRelational_PositionalPIIAlias(t *testing.T) {
	opts := meridianOpts()
	res, err := ValidateRelational("SELECT id, email AS e, phone AS p FROM meridian.policyholders", opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.OutputPII) != 2 {
		t.Fatalf("OutputPII len = %d, want 2: %+v", len(res.OutputPII), res.OutputPII)
	}
	if res.OutputPII[0].Position != 1 || res.OutputPII[0].Column != "email" || res.OutputPII[0].Handling != "mask" {
		t.Fatalf("unexpected pos 0: %+v", res.OutputPII[0])
	}
	if res.OutputPII[1].Position != 2 || res.OutputPII[1].Column != "phone" || res.OutputPII[1].Handling != "mask" {
		t.Fatalf("unexpected pos 1: %+v", res.OutputPII[1])
	}
}

func TestValidateRelational_RLSRewriteJoinSubqueryUnionAndViewBlock(t *testing.T) {
	opts := meridianOpts()
	opts.RLSProvider = func(rel string, startArg int) (string, []any, bool) {
		switch rel {
		case "meridian.claims":
			return `("region"::text = $` + string(rune('0'+startArg)) + `)`, []any{"EU"}, false
		case "meridian.open_claims_v":
			return "", nil, true // view backed by RLS table -> fail closed
		default:
			return "", nil, false
		}
	}

	// JOIN rewrite
	res, err := ValidateRelational("SELECT c.id, p.line FROM meridian.claims c JOIN meridian.policies p ON c.policy_id = p.id", opts)
	if err != nil {
		t.Fatalf("JOIN RLS error: %v", err)
	}
	if !strings.Contains(res.SQL, `(SELECT * FROM "meridian"."claims" WHERE ("region"::text = $1)) AS "c"`) {
		t.Fatalf("expected RLS subquery in JOIN, got: %s", res.SQL)
	}
	if len(res.Args) != 1 || res.Args[0] != "EU" {
		t.Fatalf("unexpected args: %+v", res.Args)
	}

	// UNION rewrite (2 occurrences -> $1 and $2)
	resU, err := ValidateRelational("SELECT id FROM meridian.claims WHERE status = 'open' UNION SELECT id FROM meridian.claims WHERE status = 'closed'", opts)
	if err != nil {
		t.Fatalf("UNION RLS error: %v", err)
	}
	if len(resU.Args) != 2 || !strings.Contains(resU.SQL, "$1") || !strings.Contains(resU.SQL, "$2") {
		t.Fatalf("expected $1 and $2 in UNION RLS, got SQL=%s args=%+v", resU.SQL, resU.Args)
	}

	// View with RLS base table fails closed
	_, err = ValidateRelational("SELECT id FROM meridian.open_claims_v", opts)
	assertCode(t, err, ErrCodeRLSUnavailable)
}
