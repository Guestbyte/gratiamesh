package dataproducts

import (
	"gratia/internal/db"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func strPtr(s string) *string { return &s }

func TestCompileRecordScope_Unit(t *testing.T) {
	schema := AttributeSchema{
		Version:    1,
		NaturalKey: []string{"email"},
		Fields: []AttributeField{
			{Name: "region", Type: "text"},
			{Name: "owner_email", Type: "text"},
			{Name: "email", Type: "text", PIIHandling: "mask"},
			{Name: "ssn", Type: "text"},
			{Name: "amount", Type: "numeric"},
		},
	}
	uid := uuid.New()
	gIberia := uuid.New()
	gAudit := uuid.New()
	gOther := uuid.New()

	rules := []RowRule{
		{SubjectType: "group", SubjectID: &gIberia, ColumnName: "region", Operator: "eq", Value: strPtr("ES")},
		{SubjectType: "any", ColumnName: "owner_email", Operator: "eq", ValueRef: strPtr("$user.email")},
		{SubjectType: "group", SubjectID: &gOther, ColumnName: "region", Operator: "in", Value: strPtr("FR,DE")},
		// SQL injection attempt in column name must be ignored
		{SubjectType: "any", ColumnName: "region; DROP TABLE users;--", Operator: "eq", Value: strPtr("X")},
	}
	pii := []PIIEntry{
		{ColumnName: "email", Handling: "mask", UnmaskGroups: []uuid.UUID{gAudit}},
		{ColumnName: "ssn", Handling: "redact", UnmaskGroups: []uuid.UUID{gAudit}},
		// Strictest wins: block overrides mask
		{ColumnName: "ssn", Handling: "block"},
	}

	// Normal user in gIberia: matches group rule OR any($user.email); email & ssn masked
	u1 := &UserIdentity{UserID: uid, Email: "ana@empresa.com", GroupIDs: map[uuid.UUID]bool{gIberia: true}, Groups: []string{gIberia.String(), "iberia"}}
	s1 := CompileRecordScope(schema, rules, pii, u1)
	if s1 == nil || s1.DenyAll || len(s1.Rules) != 2 {
		t.Fatalf("expected 2 compiled rules, got %+v", s1)
	}
	sql, args := s1.WhereSQL(2)
	if !strings.Contains(sql, `"region"::text = $2`) || !strings.Contains(sql, `"owner_email"::text = $3`) || !strings.Contains(sql, " OR ") {
		t.Fatalf("unexpected WhereSQL: %s args=%v", sql, args)
	}
	if !s1.MatchesRow(map[string]any{"region": "ES", "owner_email": "other@x.com"}, "k1") {
		t.Fatal("expected ES row to match")
	}
	if !s1.MatchesRow(map[string]any{"region": "US", "owner_email": "ana@empresa.com"}, "k2") {
		t.Fatal("expected owner_email row to match via OR")
	}
	if s1.MatchesRow(map[string]any{"region": "US", "owner_email": "bob@empresa.com"}, "k3") {
		t.Fatal("expected US/bob row to be denied")
	}
	if s1.MaskedCols["email"] != "mask" || s1.MaskedCols["ssn"] != "block" {
		t.Fatalf("unexpected masked cols: %v", s1.MaskedCols)
	}

	// User in gAudit: unmasked for both email and ssn
	uAudit := &UserIdentity{UserID: uid, Email: "auditor@empresa.com", GroupIDs: map[uuid.UUID]bool{gAudit: true}}
	sAudit := CompileRecordScope(schema, rules, pii, uAudit)
	if len(sAudit.MaskedCols) != 0 {
		t.Fatalf("expected auditor to unmask PII, got %v", sAudit.MaskedCols)
	}

	// Missing user with rules -> fail-closed DenyAll
	sAnon := CompileRecordScope(schema, rules, pii, nil)
	if sAnon == nil || !sAnon.DenyAll {
		t.Fatalf("expected DenyAll for nil user, got %+v", sAnon)
	}
	if w, _ := sAnon.WhereSQL(1); w != "FALSE" {
		t.Fatalf("expected FALSE for DenyAll, got %q", w)
	}

	// User with no matching rules -> fail-closed DenyAll
	onlyGroupRules := []RowRule{
		{SubjectType: "group", SubjectID: &gOther, ColumnName: "region", Operator: "eq", Value: strPtr("FR")},
	}
	sNoMatch := CompileRecordScope(schema, onlyGroupRules, nil, u1)
	if sNoMatch == nil || !sNoMatch.DenyAll {
		t.Fatalf("expected DenyAll when no rule matches user, got %+v", sNoMatch)
	}

	// MaskValue checks
	if got := MaskValue("ana@empresa.com", "mask"); got != "a***@empresa.com" {
		t.Fatalf("email mask = %v", got)
	}
	if got := MaskValue("123456789", "mask"); got != "***6789" {
		t.Fatalf("phone/id mask = %v", got)
	}
	if got := MaskValue("abc", "mask"); got != "***" {
		t.Fatalf("short mask = %v", got)
	}
	if got := MaskValue("secret", "redact"); got != "[REDACTED]" {
		t.Fatalf("redact = %v", got)
	}
	if got := MaskValue("secret", "block"); got != "[REDACTED]" {
		t.Fatalf("block = %v", got)
	}
}

func TestRecordsScope_DB_RLS_PII_AntiInference(t *testing.T) {
	pool := testRecordsPool(t)
	ctx := context.Background()
	schema := AttributeSchema{
		Version:    1,
		NaturalKey: []string{"email"},
		Fields: []AttributeField{
			{Name: "region", Type: "text"},
			{Name: "owner_email", Type: "text"},
			{Name: "email", Type: "text", PIIHandling: "mask"},
			{Name: "phone", Type: "text"},
			{Name: "amount", Type: "numeric"},
		},
	}
	rel := fmt.Sprintf("dp_v2_%s", uuid.New().String()[:8])
	if err := CreateRecordsTable(ctx, pool, rel, schema); err != nil {
		t.Fatalf("create table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), fmt.Sprintf("DROP TABLE IF EXISTS gratia_records.%q", rel))
	})

	// Seed unscoped (ingestion mode)
	unscoped := RecordStore{Pool: pool, Relation: rel, Schema: schema}
	seed := []struct {
		key  string
		vals map[string]any
	}{
		{"r1", map[string]any{"region": "ES", "owner_email": "ana@acme.com", "email": "client1@acme.com", "phone": "+34600112233", "amount": 100}},
		{"r2", map[string]any{"region": "ES", "owner_email": "bob@acme.com", "email": "client2@acme.com", "phone": "+34600998877", "amount": 250}},
		{"r3", map[string]any{"region": "US", "owner_email": "bob@acme.com", "email": "usclient@acme.com", "phone": "+12025550199", "amount": 900}},
	}
	for _, row := range seed {
		if _, err := unscoped.UpsertRecord(ctx, row.key, row.vals, "ingest", nil, nil); err != nil {
			t.Fatalf("seed %s: %v", row.key, err)
		}
	}

	// Zero-regression check: unscoped sees all 3 rows unmasked
	all, total, err := unscoped.ListRecordsPage(ctx, 10, 0, nil, "")
	if err != nil || total != 3 || len(all) != 3 {
		t.Fatalf("unscoped list: total=%d len=%d err=%v", total, len(all), err)
	}
	if all[0]["email"] == "c***@acme.com" {
		t.Fatalf("unscoped must not mask")
	}

	// Scoped user: sees only region=ES; email=mask, phone=redact
	uid := uuid.New()
	gES := uuid.New()
	scope := CompileRecordScope(schema,
		[]RowRule{{SubjectType: "group", SubjectID: &gES, ColumnName: "region", Operator: "eq", Value: strPtr("ES")}},
		[]PIIEntry{{ColumnName: "phone", Handling: "redact"}},
		&UserIdentity{UserID: uid, Email: "ana@acme.com", GroupIDs: map[uuid.UUID]bool{gES: true}},
	)
	scoped := RecordStore{Pool: pool, Relation: rel, Schema: schema, Scope: scope}

	// 1. ListRecordsPage: only 2 ES rows, total=2, PII masked
	rows, total, err := scoped.ListRecordsPage(ctx, 10, 0, nil, "")
	if err != nil || total != 2 || len(rows) != 2 {
		t.Fatalf("scoped ListRecordsPage: total=%d len=%d err=%v", total, len(rows), err)
	}
	for _, r := range rows {
		if r["region"] != "ES" {
			t.Fatalf("leaked non-ES row: %v", r)
		}
		if r["email"] != "c***@acme.com" {
			t.Fatalf("email not masked: %v", r["email"])
		}
		if r["phone"] != "[REDACTED]" {
			t.Fatalf("phone not redacted: %v", r["phone"])
		}
	}

	// 2. ListRecords: only 2 ES rows, masked
	lrows, err := scoped.ListRecords(ctx, 10, 0, false, nil)
	if err != nil || len(lrows) != 2 {
		t.Fatalf("scoped ListRecords: len=%d err=%v", len(lrows), err)
	}
	if lrows[0]["phone"] != "[REDACTED]" {
		t.Fatalf("ListRecords phone not redacted: %v", lrows[0]["phone"])
	}

	// 3. GetRecord: r1 visible (masked), r3 hidden (pgx.ErrNoRows)
	r1, err := scoped.GetRecord(ctx, "r1", false)
	if err != nil || r1["email"] != "c***@acme.com" {
		t.Fatalf("GetRecord r1: %v err=%v", r1, err)
	}
	if _, err := scoped.GetRecord(ctx, "r3", false); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected ErrNoRows for hidden r3, got %v", err)
	}

	// 4. AggregateRecords: COUNT=2, SUM(amount)=350 (US row 900 excluded!)
	aggCount, err := scoped.AggregateRecords(ctx, "count", "", "", nil, "", 10)
	if err != nil || len(aggCount) != 1 || fmt.Sprintf("%v", aggCount[0]["value"]) != "2" {
		t.Fatalf("scoped count: %v err=%v", aggCount, err)
	}
	aggSum, err := scoped.AggregateRecords(ctx, "sum", "amount", "", nil, "", 10)
	if err != nil || len(aggSum) != 1 || fmt.Sprintf("%v", aggSum[0]["value"]) != "350" {
		t.Fatalf("scoped sum: %v err=%v", aggSum, err)
	}

	// 5. Anti-inference: filter, search prefix, group_by, min/max, natural_key on masked column
	if _, err := scoped.ListRecords(ctx, 10, 0, false, map[string]string{"email": "client1@acme.com"}); !errors.Is(err, ErrMaskedColumnQuery) {
		t.Fatalf("expected ErrMaskedColumnQuery on ListRecords filter, got %v", err)
	}
	if _, _, err := scoped.ListRecordsPage(ctx, 10, 0, map[string]string{"phone": "+34600112233"}, ""); !errors.Is(err, ErrMaskedColumnQuery) {
		t.Fatalf("expected ErrMaskedColumnQuery on ListRecordsPage filter, got %v", err)
	}
	// Search by prefix of masked email/phone must return 0 hits
	searchHits, searchTotal, err := scoped.ListRecordsPage(ctx, 10, 0, nil, "client1@")
	if err != nil || searchTotal != 0 || len(searchHits) != 0 {
		t.Fatalf("expected 0 hits searching masked email prefix, got total=%d hits=%v err=%v", searchTotal, searchHits, err)
	}
	if _, err := scoped.AggregateRecords(ctx, "count", "", "email", nil, "", 10); !errors.Is(err, ErrMaskedColumnQuery) {
		t.Fatalf("expected ErrMaskedColumnQuery on group_by masked col, got %v", err)
	}
	if _, err := scoped.AggregateRecords(ctx, "min", "phone", "", nil, "", 10); !errors.Is(err, ErrMaskedColumnQuery) {
		t.Fatalf("expected ErrMaskedColumnQuery on min masked col, got %v", err)
	}
	// GetRecordByKey natural_key fallback must NOT resolve masked email
	if _, err := scoped.GetRecordByKey(ctx, "client1@acme.com", false); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected ErrNoRows on masked natural_key lookup, got %v", err)
	}

	// 6. Write guards: UpsertRecord out-of-scope -> ErrRowForbidden; in-scope -> ok & masked; SoftDelete hidden -> ErrNoRows
	if _, err := scoped.UpsertRecord(ctx, "r4", map[string]any{"region": "US", "email": "new@acme.com", "amount": 10}, "api", nil, nil); !errors.Is(err, ErrRowForbidden) {
		t.Fatalf("expected ErrRowForbidden inserting US row, got %v", err)
	}
	if _, err := scoped.UpsertRecord(ctx, "r3", map[string]any{"region": "ES", "amount": 10}, "api", nil, nil); !errors.Is(err, ErrRowForbidden) {
		t.Fatalf("expected ErrRowForbidden hijacking hidden US row r3, got %v", err)
	}
	if _, err := scoped.UpsertRecord(ctx, "r1", map[string]any{"region": "US"}, "api", nil, nil); !errors.Is(err, ErrRowForbidden) {
		t.Fatalf("expected ErrRowForbidden moving r1 out of scope, got %v", err)
	}
	if _, err := scoped.UpsertRecord(ctx, "r5", map[string]any{"region": "ES", "email": "fresh@acme.com", "amount": 50}, "api", nil, nil); !errors.Is(err, ErrMaskedColumnWrite) {
		t.Fatalf("expected ErrMaskedColumnWrite writing masked email, got %v", err)
	}
	upserted, err := scoped.UpsertRecord(ctx, "r5", map[string]any{"region": "ES", "amount": 50}, "api", nil, nil)
	if err != nil {
		t.Fatalf("in-scope non-PII upsert failed: %v", err)
	}
	if upserted["region"] != "ES" {
		t.Fatalf("unexpected upserted row: %v", upserted)
	}
	if err := scoped.SoftDelete(ctx, "r3"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected ErrNoRows deleting hidden r3, got %v", err)
	}
	if err := scoped.SoftDelete(ctx, "r5"); err != nil {
		t.Fatalf("expected SoftDelete on visible r5 to succeed, got %v", err)
	}
}

func TestMaskTextPII(t *testing.T) {
	in := "Policyholder PH-00041 (COM-0000053, claim C-1077, premium €2.000) Codice Fiscale (national identifier) OBRHDO27Z88T579X, email martino@meridian.example, SSN 123-45-6789, IBAN IT60X0542811101000000123456."
	got := MaskTextPII(in)
	if strings.Contains(got, "OBRHDO27Z88T579X") {
		t.Fatalf("codice fiscale leaked: %s", got)
	}
	if !strings.Contains(got, "***579X") {
		t.Fatalf("expected last-4 masked codice fiscale ***579X, got: %s", got)
	}
	if strings.Contains(got, "martino@meridian.example") || !strings.Contains(got, "m***@meridian.example") {
		t.Fatalf("email not masked properly: %s", got)
	}
	if strings.Contains(got, "123-45-6789") || !strings.Contains(got, "***6789") {
		t.Fatalf("SSN not masked properly: %s", got)
	}
	if strings.Contains(got, "IT60X0542811101000000123456") || !strings.Contains(got, "***3456") {
		t.Fatalf("IBAN not masked properly: %s", got)
	}
	for _, keep := range []string{"PH-00041", "COM-0000053", "C-1077", "€2.000"} {
		if !strings.Contains(got, keep) {
			t.Fatalf("non-PII token %q was corrupted: %s", keep, got)
		}
	}
}

func TestForceMaskPII_EnforcesMaskingEvenWhenScopeNil(t *testing.T) {
	schema := AttributeSchema{
		Fields: []AttributeField{
			{Name: "policyholder_id", Type: "string"},
			{Name: "national_id", Type: "string", PIIHandling: "mask"},
		},
	}
	scope, err := ForceMaskPII(context.Background(), nil, db.GratiaDataProduct{}, schema, nil)
	if err != nil {
		t.Fatal(err)
	}
	if scope == nil || scope.MaskedCols["national_id"] != "mask" {
		t.Fatalf("expected national_id=mask, got %+v", scope)
	}
	row := map[string]any{"policyholder_id": "PH-00041", "national_id": "OBRHDO27Z88T579X"}
	scope.MaskRecord(row)
	if row["national_id"] != "***579X" {
		t.Fatalf("expected ***579X, got %v", row["national_id"])
	}
	if row["policyholder_id"] != "PH-00041" {
		t.Fatalf("expected PH-00041 intact, got %v", row["policyholder_id"])
	}
}
