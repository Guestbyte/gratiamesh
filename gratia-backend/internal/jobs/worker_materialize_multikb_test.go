package jobs

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/textgraphsvc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type multikbStubLLM struct {
	fn func(context.Context, textgraphsvc.CompletionRequest) (textgraphsvc.CompletionResponse, error)
}

func (s multikbStubLLM) Complete(ctx context.Context, req textgraphsvc.CompletionRequest) (textgraphsvc.CompletionResponse, error) {
	return s.fn(ctx, req)
}

func TestExtractRecordsWithMode_TabularStrictAndMatchHint(t *testing.T) {
	schema := dataproducts.AttributeSchema{
		Version:    1,
		NaturalKey: []string{"policy_number"},
		Fields: []dataproducts.AttributeField{
			{Name: "policy_number", Type: "text", Required: true},
			{Name: "reserve_amount", Type: "numeric"},
		},
	}

	var capturedPrompt string
	stub := multikbStubLLM{fn: func(_ context.Context, req textgraphsvc.CompletionRequest) (textgraphsvc.CompletionResponse, error) {
		capturedPrompt = req.UserPrompt
		return textgraphsvc.CompletionResponse{
			Content: `{"records":[{"policy_number":"COM-1","reserve_amount":250,"extra_ignored":"nope"}]}`,
		}, nil
	}}

	// tabular_strict on non-CSV/JSON must NOT call LLM
	docXlsx := db.GratiaKnowledgeDocument{FileName: "claims_2026.xlsx"}
	rows := extractRecordsWithMode(context.Background(), stub, "m", docXlsx, schema, "COM-1	250", dataproducts.ExtractModeTabularStrict, "hint")
	if len(rows) != 0 || capturedPrompt != "" {
		t.Fatalf("tabular_strict should not invoke LLM: rows=%d prompt=%q", len(rows), capturedPrompt)
	}

	// llm_structured passes match_hint and strips unknown fields
	rows = extractRecordsWithMode(context.Background(), stub, "m", docXlsx, schema, "COM-1	250", dataproducts.ExtractModeLLMStructured, "amounts in EUR")
	if len(rows) != 1 || rows[0]["policy_number"] != "COM-1" {
		t.Fatalf("llm_structured rows=%#v", rows)
	}
	if _, hasExtra := rows[0]["extra_ignored"]; hasExtra {
		t.Fatal("unknown field must be stripped")
	}
	if !strings.Contains(capturedPrompt, "Extraction hint: amounts in EUR") {
		t.Fatalf("match_hint missing from prompt: %s", capturedPrompt)
	}
}

func TestFilterAllowedValuesAndPartialRequired(t *testing.T) {
	allowed := map[string]struct{}{"policy_number": {}, "reserve_amount": {}}
	filtered := filterAllowedValues(map[string]any{
		"policy_number":  "COM-1",
		"reserve_amount": 100,
		"region":         "SHOULD_DROP",
	}, allowed)
	if _, ok := filtered["region"]; ok {
		t.Fatal("field outside target_fields must be dropped")
	}
	if missingRequired(filtered, []string{"policy_number", "reserve_amount"}) {
		t.Fatal("expected all scoped required fields present")
	}
	if !missingRequired(map[string]any{"policy_number": "COM-1"}, []string{"policy_number", "reserve_amount"}) {
		t.Fatal("expected missing reserve_amount to be detected")
	}
}

func TestMaterializeSummaryJSONIncludesMultiKBFields(t *testing.T) {
	s := materializeSummary{
		KnowledgeID:    "kb-1",
		OK:             3,
		Fail:           1,
		Skipped:        2,
		FailClosed:     true,
		Inserted:       1,
		Updated:        2,
		SkippedNoMatch: 1,
		SkippedFilter:  1,
		IncompleteRows: 4,
	}.withTime()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"knowledge_id", "inserted", "updated", "skipped_no_match", "skipped_filter", "incomplete_rows"} {
		if !strings.Contains(string(raw), key) {
			t.Fatalf("missing %q in %s", key, string(raw))
		}
	}
	if err := s.verdict(); err == nil {
		t.Fatal("fail_closed with Fail=1 must error")
	}
}

// TestMaterializeLink_MultiKB_EndToEnd verifies 2 KBs (CSV policies + XLSX claims via stub LLM)
// feeding 1 custom DP in B→A→B order, case-normalized key join, file_globs filtering,
// idempotency, dry-run zero-write guarantee, and partial required + fail_closed.
func TestMaterializeLink_MultiKB_EndToEnd(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	defer pool.Close()

	origPool := db.Pool
	db.Pool = pool
	t.Cleanup(func() { db.Pool = origPool })

	q := db.New(pool)
	suffix := uuid.NewString()[:8]

	// Create 2 KBs
	var kbA, kbB uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO gratia.knowledge (name, slug, description, status) VALUES ($1, $1, 'test A', 'ready') RETURNING id`, "mkb_test_a_"+suffix).Scan(&kbA); err != nil {
		t.Fatalf("insert kbA: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO gratia.knowledge (name, slug, description, status) VALUES ($1, $1, 'test B', 'ready') RETURNING id`, "mkb_test_b_"+suffix).Scan(&kbB); err != nil {
		t.Fatalf("insert kbB: %v", err)
	}

	rel := "dp_mkb_e2e_" + suffix
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DROP TABLE IF EXISTS gratia_records."+rel)
		_, _ = pool.Exec(ctx, "DELETE FROM gratia.data_products WHERE name = $1", "mkb_dp_"+suffix)
		_, _ = pool.Exec(ctx, "DELETE FROM gratia.knowledge WHERE id IN ($1, $2)", kbA, kbB)
	})

	// Insert documents: KB A has policies.csv; KB B has claims_2026.xlsx + notes.txt
	csvText := "policy_number,insured_name,annual_premium,region\nCOM-0000053,Acme Corp,1200,Norte\nCOM-0000099,Solo A,800,Sur\n"
	if _, err := pool.Exec(ctx, `INSERT INTO gratia.knowledge_documents (knowledge_id, file_name, status, extracted_text) VALUES ($1, 'policies.csv', 'ready', $2)`, kbA, csvText); err != nil {
		t.Fatalf("insert docA: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO gratia.knowledge_documents (knowledge_id, file_name, status, extracted_text) VALUES ($1, 'claims_2026.xlsx', 'ready', 'com-0000053	450	Ana	open')`, kbB); err != nil {
		t.Fatalf("insert docB1: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO gratia.knowledge_documents (knowledge_id, file_name, status, extracted_text) VALUES ($1, 'notes.txt', 'ready', 'unrelated notes')`, kbB); err != nil {
		t.Fatalf("insert docB2: %v", err)
	}

	schema := dataproducts.AttributeSchema{
		Version:    1,
		NaturalKey: []string{"policy_number"},
		Fields: []dataproducts.AttributeField{
			{Name: "policy_number", Type: "text", Required: true},
			{Name: "insured_name", Type: "text", Required: true},
			{Name: "annual_premium", Type: "numeric"},
			{Name: "region", Type: "text"},
			{Name: "reserve_amount", Type: "numeric", Required: true},
			{Name: "adjuster", Type: "text"},
			{Name: "claim_status", Type: "text"},
		},
	}
	schemaRaw, _ := dataproducts.MarshalAttributeSchema(schema)
	dp, err := q.InsertDataProduct(ctx, db.InsertDataProductParams{
		Name:         "mkb_dp_" + suffix,
		DisplayName:  "MultiKB E2E",
		Version:      "1.0.0",
		Status:       "production",
		Kind:         "entity",
		SourceType:   "knowledge",
		SourceConfig: []byte("{}"),
		KnowledgeID:  uuid.NullUUID{UUID: kbA, Valid: true},
		QualityRules: []byte("[]"),
	})
	if err != nil {
		t.Fatalf("insert dp: %v", err)
	}
	if err := dataproducts.CreateRecordsTable(ctx, pool, rel, schema); err != nil {
		t.Fatalf("create table: %v", err)
	}
	dp, err = q.UpdateDataProductAttributeSchema(ctx, db.UpdateDataProductAttributeSchemaParams{
		ID:              dp.ID,
		AttributeSchema: schemaRaw,
		RecordsEnabled:  pgtype.Bool{Bool: true, Valid: true},
	})
	if err != nil {
		t.Fatalf("update schema: %v", err)
	}
	dp, err = q.UpdateDataProductRecordsRelation(ctx, db.UpdateDataProductRecordsRelationParams{
		ID:              dp.ID,
		RecordsRelation: pgtype.Text{String: "gratia_records." + rel, Valid: true},
	})
	if err != nil {
		t.Fatalf("update relation: %v", err)
	}

	// Link KB A (upsert, key_normalize empty → auto trim_upper because multi-KB) and KB B (enrich_only, file_globs claims_*)
	cfgA, _ := dataproducts.MarshalExtractConfig(dataproducts.ExtractConfig{
		TargetFields: []string{"policy_number", "insured_name", "annual_premium", "region"},
		Mode:         dataproducts.LinkModeUpsert,
	})
	cfgB, _ := dataproducts.MarshalExtractConfig(dataproducts.ExtractConfig{
		TargetFields: []string{"reserve_amount", "adjuster", "claim_status"},
		FileGlobs:    []string{"claims_*"},
		Mode:         dataproducts.LinkModeEnrichOnly,
	})
	if _, err := q.UpsertKnowledgeDataProductLink(ctx, db.UpsertKnowledgeDataProductLinkParams{
		KnowledgeID: kbA, DataProductID: dp.ID, MaterializeOnReindex: true, ExtractConfig: cfgA,
	}); err != nil {
		t.Fatalf("link A: %v", err)
	}
	if _, err := q.UpsertKnowledgeDataProductLink(ctx, db.UpsertKnowledgeDataProductLinkParams{
		KnowledgeID: kbB, DataProductID: dp.ID, MaterializeOnReindex: true, ExtractConfig: cfgB,
	}); err != nil {
		t.Fatalf("link B: %v", err)
	}

	llmStub := multikbStubLLM{fn: func(_ context.Context, _ textgraphsvc.CompletionRequest) (textgraphsvc.CompletionResponse, error) {
		return textgraphsvc.CompletionResponse{
			Content: `{"records":[
				{"policy_number":"com-0000053","reserve_amount":450,"adjuster":"Ana","claim_status":"open"},
				{"policy_number":"ORPHAN-999","reserve_amount":100,"adjuster":"Bob","claim_status":"open"}
			]}`,
		}, nil
	}}

	// 1. Order B before A: B (enrich_only) inserts 0, skips 2 no_match, filters notes.txt (DocsFiltered=1)
	resB0, err := MaterializeLink(ctx, q, dp, kbB, false, llmStub)
	if err != nil {
		t.Fatalf("B0: %v", err)
	}
	if resB0.Inserted != 0 || resB0.SkippedNoMatch != 2 || resB0.DocsFiltered != 1 || resB0.DocsMatched != 1 {
		t.Fatalf("B0 unexpected: %+v", resB0)
	}

	// 2. Dry-run A: projects 2 inserts, writes 0 rows
	dryA, err := MaterializeLink(ctx, q, dp, kbA, true, llmStub)
	if err != nil {
		t.Fatalf("dryA: %v", err)
	}
	if dryA.Inserted != 2 {
		t.Fatalf("dryA inserted=%d want 2", dryA.Inserted)
	}
	store := dataproducts.RecordStore{Pool: pool, Relation: rel, Schema: schema}
	if rows, _ := store.ListRecords(ctx, 10, 0, false, nil); len(rows) != 0 {
		t.Fatalf("dry-run wrote %d rows", len(rows))
	}

	// 3. Real A: inserts 2 rows (COM-0000053 and COM-0000099)
	resA, err := MaterializeLink(ctx, q, dp, kbA, false, llmStub)
	if err != nil {
		t.Fatalf("resA: %v", err)
	}
	if resA.Inserted != 2 || resA.Fail != 0 {
		t.Fatalf("resA unexpected: %+v", resA)
	}

	// 4. Real B: enriches COM-0000053 (case-normalized com-0000053 → COM-0000053), skips ORPHAN-999
	resB, err := MaterializeLink(ctx, q, dp, kbB, false, llmStub)
	if err != nil {
		t.Fatalf("resB: %v", err)
	}
	if resB.Updated != 1 || resB.SkippedNoMatch != 1 || resB.Inserted != 0 || resB.Fail != 0 {
		t.Fatalf("resB unexpected: %+v", resB)
	}

	rows, err := store.ListRecords(ctx, 10, 0, false, nil)
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows=%d err=%v want 2", len(rows), err)
	}
	ek53 := dataproducts.ExternalKeyFromValuesNormalized(schema, map[string]any{"policy_number": "COM-0000053"}, "", 0, dataproducts.KeyNormalizeTrimUpper)
	r53, err := store.GetRecord(ctx, ek53, false)
	if err != nil {
		t.Fatalf("get COM-0000053: %v", err)
	}
	if r53["insured_name"] != "Acme Corp" || r53["region"] != "Norte" || r53["adjuster"] != "Ana" || r53["claim_status"] != "open" {
		t.Fatalf("merged row mismatch: %#v", r53)
	}

	// 5. Idempotency: re-run A and B → still 2 rows, same values
	if _, err := MaterializeLink(ctx, q, dp, kbA, false, llmStub); err != nil {
		t.Fatalf("rerun A: %v", err)
	}
	if _, err := MaterializeLink(ctx, q, dp, kbB, false, llmStub); err != nil {
		t.Fatalf("rerun B: %v", err)
	}
	rows2, _ := store.ListRecords(ctx, 10, 0, false, nil)
	if len(rows2) != 2 {
		t.Fatalf("idempotency failed: rows=%d", len(rows2))
	}

	// 6. Partial required + fail_closed: LLM omits reserve_amount (required in B's target_fields)
	badLLM := multikbStubLLM{fn: func(_ context.Context, _ textgraphsvc.CompletionRequest) (textgraphsvc.CompletionResponse, error) {
		return textgraphsvc.CompletionResponse{
			Content: `{"records":[{"policy_number":"com-0000053","adjuster":"Ana"}]}`,
		}, nil
	}}
	resBad, err := MaterializeLink(ctx, q, dp, kbB, false, badLLM)
	if err != nil {
		t.Fatalf("resBad err: %v", err)
	}
	if resBad.Fail != 1 {
		t.Fatalf("expected Fail=1 for missing scoped required reserve_amount, got %+v", resBad)
	}
	sum := materializeSummary{Fail: resBad.Fail, FailClosed: true}
	if sum.verdict() == nil {
		t.Fatal("fail_closed verdict must error when Fail > 0")
	}
}
