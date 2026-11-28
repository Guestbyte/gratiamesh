package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/slugutil"
	"gratia/internal/textgraphsvc"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
)

type fakeDILLM struct {
	content string
	err     error
}

func (f fakeDILLM) Complete(context.Context, textgraphsvc.CompletionRequest) (textgraphsvc.CompletionResponse, error) {
	return textgraphsvc.CompletionResponse{Content: f.content}, f.err
}

func diRequest(method, body string, params map[string]string) *http.Request {
	r := httptest.NewRequest(method, "/", bytes.NewBufferString(body))
	rc := chi.NewRouteContext()
	for k, v := range params {
		rc.URLParams.Add(k, v)
	}
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rc))
}

func diTestKnowledge(t *testing.T, q *db.Queries) db.GratiaKnowledge {
	t.Helper()
	name := "di-" + uuid.NewString()[:8]
	k, err := q.CreateKnowledgeCollection(context.Background(), db.CreateKnowledgeCollectionParams{
		Name: name, Slug: slugutil.FromName(name, "knowledge"), SourceType: "files", ExtractionMode: "inherit",
	})
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = q.DeleteKnowledge(context.Background(), k.ID) })
	return k
}

func diTestDP(t *testing.T, q *db.Queries, k db.GratiaKnowledge, status, key string) db.GratiaDataProduct {
	t.Helper()
	dp, err := q.InsertDataProduct(context.Background(), db.InsertDataProductParams{
		Name: "dp-" + uuid.NewString()[:8], DisplayName: "DP", Version: "1.0.0", Status: status, Kind: "tabular",
		SourceType: "knowledge", SourceConfig: []byte("{}"), QualityRules: []byte("[]"),
		KnowledgeID: uuid.NullUUID{UUID: k.ID, Valid: true},
		ProductKey:  pgtype.Text{String: key, Valid: key != ""},
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM gratia.data_products WHERE id=$1`, dp.ID)
	})
	return dp
}

func TestApplyKnowledgeDI_RequiresProbeBeforeEnable(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	q := db.New(db.Pool)
	k := diTestKnowledge(t, q)

	on := true
	_, _, err := applyKnowledgeDI(ctx, q, k, diFlagsRequest{DIEnabled: &on})
	require.Error(t, err, "DI on without probe must be refused")
	require.Contains(t, err.Error(), "probe")

	llm, err := q.CreateLLM(ctx, db.CreateLLMParams{
		Name: "di-llm-" + uuid.NewString()[:8], Provider: "openai", ModelName: "gpt-4o", Enabled: true,
	})
	require.NoError(t, err)
	cleanupLLM(t, q, llm.ID)
	probed, err := q.UpdateKnowledgeDIProbed(ctx, db.UpdateKnowledgeDIProbedParams{
		ID: k.ID, DiLLMID: uuid.NullUUID{UUID: llm.ID, Valid: true}, DiLLMProbed: true,
	})
	require.NoError(t, err)

	got, turnedOn, err := applyKnowledgeDI(ctx, q, probed, diFlagsRequest{DIEnabled: &on})
	require.NoError(t, err)
	require.True(t, turnedOn)
	require.True(t, got.DiEnabled)
	require.True(t, got.DiLLMProbed)
	require.Equal(t, "deep", got.DiscoveryProfile)

	off := false
	got, _, err = applyKnowledgeDI(ctx, q, got, diFlagsRequest{DIEnabled: &off})
	require.NoError(t, err)
	require.Equal(t, "off", got.DiscoveryProfile)

	_, _, err = applyKnowledgeDI(ctx, q, got, diFlagsRequest{DILLMID: json.RawMessage(`"` + uuid.NewString() + `"`)})
	require.Error(t, err, "unknown di_llm_id must be refused")
}

func TestProbeKnowledgeDILLM_NoSecretsAndSetsProbed(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	q := db.New(db.Pool)
	k := diTestKnowledge(t, q)
	llm, err := q.CreateLLM(ctx, db.CreateLLMParams{
		Name: "di-llm-" + uuid.NewString()[:8], Provider: "openai", ModelName: "gpt-4o", Enabled: true,
	})
	require.NoError(t, err)
	cleanupLLM(t, q, llm.ID)
	body := `{"di_llm_id":"` + llm.ID.String() + `"}`

	orig := diProbeClientOverride
	t.Cleanup(func() { diProbeClientOverride = orig })

	diProbeClientOverride = func() textgraphsvc.LLMClient {
		return fakeDILLM{err: errors.New("upstream 401 bad key sk-SECRET-123")}
	}
	w := httptest.NewRecorder()
	ProbeKnowledgeDILLM(w, diRequest(http.MethodPost, body, map[string]string{"id": k.ID.String()}))
	require.Equal(t, http.StatusBadGateway, w.Code)
	require.NotContains(t, w.Body.String(), "sk-SECRET")
	got, _ := q.GetKnowledgeByID(ctx, k.ID)
	require.False(t, got.DiLLMProbed)

	diProbeClientOverride = func() textgraphsvc.LLMClient { return fakeDILLM{content: `{"ok":true}`} }
	w = httptest.NewRecorder()
	ProbeKnowledgeDILLM(w, diRequest(http.MethodPost, body, map[string]string{"id": k.ID.String()}))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got, _ = q.GetKnowledgeByID(ctx, k.ID)
	require.True(t, got.DiLLMProbed)
	require.Equal(t, llm.ID, got.DiLLMID.UUID)
}

func TestPatchDataProductStatus_RejectDenylistsKey(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	q := db.New(db.Pool)
	k := diTestKnowledge(t, q)
	dp := diTestDP(t, q, k, "in_review", "clientes")

	w := httptest.NewRecorder()
	PatchDataProductStatus(w, diRequest(http.MethodPatch, `{"status":"rejected"}`, map[string]string{"pid": dp.ID.String()}))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	rejected, err := q.IsKnowledgeDIRejectedKey(ctx, db.IsKnowledgeDIRejectedKeyParams{KnowledgeID: k.ID, ProductKey: "clientes"})
	require.NoError(t, err)
	require.True(t, rejected)

	prod := diTestDP(t, q, k, "production", "facturas")
	w = httptest.NewRecorder()
	PatchDataProductStatus(w, diRequest(http.MethodPatch, `{"status":"rejected"}`, map[string]string{"pid": prod.ID.String()}))
	require.Equal(t, http.StatusConflict, w.Code)

	w = httptest.NewRecorder()
	PatchDataProductStatus(w, diRequest(http.MethodPatch, `{"status":"production"}`, map[string]string{"pid": dp.ID.String()}))
	require.Equal(t, http.StatusBadRequest, w.Code, "production only via certify")
}

func TestAcceptPendingField_ProductionAltersAdditively(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	q := db.New(db.Pool)
	k := diTestKnowledge(t, q)
	dp := diTestDP(t, q, k, "production", "contratos")

	schema := dataproducts.AttributeSchema{Version: 1, Fields: []dataproducts.AttributeField{{Name: "cliente", Type: "text"}}}
	rel := "dp_di_test_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	require.NoError(t, dataproducts.CreateRecordsTable(ctx, db.Pool, rel, schema))
	t.Cleanup(func() { _, _ = db.Pool.Exec(context.Background(), `DROP TABLE IF EXISTS gratia_records.`+rel) })
	raw, _ := dataproducts.MarshalAttributeSchema(schema)
	_, err := q.UpdateDataProductAttributeSchema(ctx, db.UpdateDataProductAttributeSchemaParams{
		ID: dp.ID, AttributeSchema: raw, RecordsEnabled: pgtype.Bool{Bool: true, Valid: true},
	})
	require.NoError(t, err)
	_, err = q.UpdateDataProductRecordsRelation(ctx, db.UpdateDataProductRecordsRelationParams{
		ID: dp.ID, RecordsRelation: pgtype.Text{String: "gratia_records." + rel, Valid: true},
	})
	require.NoError(t, err)
	pending, _ := json.Marshal([]dataproducts.PendingField{
		{Name: "importe", Type: "number", Description: "total"},
		{Name: "obsoleto", Type: "text"},
	})
	_, err = q.UpdateDataProductPendingFields(ctx, db.UpdateDataProductPendingFieldsParams{ID: dp.ID, PendingFields: pending})
	require.NoError(t, err)

	params := map[string]string{"pid": dp.ID.String(), "field": "importe"}
	w := httptest.NewRecorder()
	AcceptDataProductPendingField(w, diRequest(http.MethodPost, "", params))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var n int
	require.NoError(t, db.Pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
		WHERE table_schema='gratia_records' AND table_name=$1 AND column_name='importe'`, rel).Scan(&n))
	require.Equal(t, 1, n, "ALTER ADD COLUMN must have run")
	got, _ := q.GetDataProductByID(ctx, dp.ID)
	merged, _ := dataproducts.ParseAttributeSchema(got.AttributeSchema)
	require.Len(t, merged.Fields, 2)
	require.Equal(t, "numeric", merged.Fields[1].Type)
	require.Equal(t, "1.1.0", got.Version)
	left := dataproducts.ParsePendingFields(got.PendingFields)
	require.Len(t, left, 1)

	w = httptest.NewRecorder()
	RejectDataProductPendingField(w, diRequest(http.MethodPost, "", map[string]string{"pid": dp.ID.String(), "field": "obsoleto"}))
	require.Equal(t, http.StatusOK, w.Code)
	got, _ = q.GetDataProductByID(ctx, dp.ID)
	require.Empty(t, dataproducts.ParsePendingFields(got.PendingFields))
	merged, _ = dataproducts.ParseAttributeSchema(got.AttributeSchema)
	require.Len(t, merged.Fields, 2, "reject must not touch the schema")
}

func TestListDataProductsFilter_HasPending(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	q := db.New(db.Pool)
	k := diTestKnowledge(t, q)
	withPending := diTestDP(t, q, k, "in_review", "a")
	_ = diTestDP(t, q, k, "in_review", "b")
	pending, _ := json.Marshal([]dataproducts.PendingField{{Name: "x", Type: "text"}})
	_, err := q.UpdateDataProductPendingFields(ctx, db.UpdateDataProductPendingFieldsParams{ID: withPending.ID, PendingFields: pending})
	require.NoError(t, err)

	r := httptest.NewRequest(http.MethodGet, "/?knowledge_id="+k.ID.String()+"&status=in_review&has_pending=true", nil)
	p, err := parseDataProductFilter(r)
	require.NoError(t, err)
	rows, err := q.ListDataProductsFiltered(ctx, p)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, withPending.ID, rows[0].ID)

	_, err = parseDataProductFilter(httptest.NewRequest(http.MethodGet, "/?status=bogus", nil))
	require.Error(t, err)
}
