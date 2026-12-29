package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/rbac"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestEvalDatasetCases_PreviewAndAdd(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	queries := db.New(db.Pool)

	if err := db.RunMigrations(ctx); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	admin, err := queries.CreateUser(ctx, db.CreateUserParams{
		Email:        "eval-phase2-" + uuid.NewString()[:8] + "@test.invalid",
		Name:         "Eval Phase2 Admin",
		PasswordHash: "x",
		Role:         "admin",
	})
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	if _, err := db.Pool.Exec(ctx, "INSERT INTO gratia.user_roles (user_id, role_id) SELECT $1, id FROM gratia.roles WHERE name='admin' ON CONFLICT DO NOTHING", admin.ID); err != nil {
		t.Fatalf("assign admin role: %v", err)
	}
	rbac.ResetShared()
	t.Cleanup(func() { _, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.users WHERE id = $1", admin.ID) })

	// Create dataset + v1
	dsName := "eval-phase2-" + uuid.New().String()[:8]
	ds, err := queries.CreateEvalDataset(ctx, db.CreateEvalDatasetParams{
		Name:        dsName,
		Description: "phase 2 test",
		CreatedBy:   admin.ID,
	})
	if err != nil {
		t.Fatalf("create dataset: %v", err)
	}
	t.Cleanup(func() { _ = queries.DeleteEvalDataset(ctx, ds.ID) })

	v1Rows, err := eval.NormalizeCases([]eval.Case{
		{Query: "What is the deductible?", ExpectedAnswer: "500 EUR"},
	})
	if err != nil {
		t.Fatal(err)
	}
	v1, err := eval.PublishVersion(ctx, db.Pool, eval.PublishParams{
		DatasetID:   ds.ID,
		PublishedBy: admin.ID,
		Stage:       "seed",
		Rows:        v1Rows,
	})
	if err != nil {
		t.Fatalf("publish v1: %v", err)
	}

	// Create a suite + run + failed result referencing v1 row 0
	var suiteID, runID, resultID uuid.UUID
	rowsV1, err := queries.ListEvalDatasetRowsAll(ctx, v1.Version.ID)
	if err != nil || len(rowsV1) != 1 {
		t.Fatalf("list v1 rows: %v (len=%d)", err, len(rowsV1))
	}
	llm, err := queries.CreateLLM(ctx, db.CreateLLMParams{Name: "eval-llm-" + uuid.NewString()[:8], Provider: "openai", ModelName: "gpt-4o", Enabled: true})
	if err != nil {
		t.Fatalf("create llm: %v", err)
	}
	t.Cleanup(func() { _ = queries.DeleteLLM(context.Background(), llm.ID) })

	if err := db.Pool.QueryRow(ctx, `
		INSERT INTO gratia.eval_suites (name, dataset_id, pinned_dataset_version_id, target_kind, target_llm_id, judges, created_by)
		VALUES ($1, $2, $3, 'llm', $4, '[]'::jsonb, $5) RETURNING id
	`, "suite-"+uuid.New().String()[:8], ds.ID, v1.Version.ID, llm.ID, admin.ID).Scan(&suiteID); err != nil {
		t.Fatalf("insert suite: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Pool.Exec(ctx, "DELETE FROM gratia.eval_suites WHERE id = $1", suiteID) })

	if err := db.Pool.QueryRow(ctx, `
		INSERT INTO gratia.eval_runs (suite_id, dataset_version_id, status, created_by)
		VALUES ($1, $2, 'completed', $3) RETURNING id
	`, suiteID, v1.Version.ID, admin.ID).Scan(&runID); err != nil {
		t.Fatalf("insert run: %v", err)
	}
	if err := db.Pool.QueryRow(ctx, `
		INSERT INTO gratia.eval_run_results (run_id, row_id, response, passed)
		VALUES ($1, $2, '{"text":"Wrong answer"}'::jsonb, false) RETURNING id
	`, runID, rowsV1[0].ID).Scan(&resultID); err != nil {
		t.Fatalf("insert result: %v", err)
	}

	r := chi.NewRouter()
	r.Get("/api/v1/eval/case-preview", PreviewEvalCase)
	r.Post("/api/v1/eval/datasets/{id}/cases", AddEvalDatasetCase)

	doReq := func(method, target string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, target, &buf)
		req = req.WithContext(auth.ContextWithUserID(req.Context(), admin.ID))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	// 1. Preview from eval_result
	w := doReq(http.MethodGet, "/api/v1/eval/case-preview?source=eval_result&id="+resultID.String(), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("preview eval_result: %d %s", w.Code, w.Body.String())
	}
	var prev evalCasePreviewResponse
	if err := json.Unmarshal(w.Body.Bytes(), &prev); err != nil {
		t.Fatal(err)
	}
	if prev.Query != "What is the deductible?" || prev.ExpectedAnswer != "500 EUR" || prev.ActualResponse != "Wrong answer" || prev.DatasetID != ds.ID.String() {
		t.Fatalf("unexpected eval_result preview: %+v", prev)
	}

	// 2. Reject missing expected_answer / expected_behavior
	w = doReq(http.MethodPost, "/api/v1/eval/datasets/"+ds.ID.String()+"/cases", map[string]any{
		"source":       "eval_result",
		"source_id":    resultID.String(),
		"base_version": 1,
		"query":        "New query without expected",
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing expected, got %d: %s", w.Code, w.Body.String())
	}

	// 3. Reject stale base_version -> 409
	w = doReq(http.MethodPost, "/api/v1/eval/datasets/"+ds.ID.String()+"/cases", map[string]any{
		"source":          "eval_result",
		"source_id":       resultID.String(),
		"base_version":    0,
		"query":           "Another query",
		"expected_answer": "42",
	})
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409 for stale base_version, got %d: %s", w.Code, w.Body.String())
	}

	// 4. Duplicate query -> 409 unless allow_duplicate=true
	w = doReq(http.MethodPost, "/api/v1/eval/datasets/"+ds.ID.String()+"/cases", map[string]any{
		"source":          "eval_result",
		"source_id":       resultID.String(),
		"base_version":    1,
		"query":           "what is the deductible?",
		"expected_answer": "500 EUR",
	})
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate query, got %d: %s", w.Code, w.Body.String())
	}

	// 5. Add new case -> creates v2 with stage=traces, preserves v1 row
	w = doReq(http.MethodPost, "/api/v1/eval/datasets/"+ds.ID.String()+"/cases", map[string]any{
		"source":            "eval_result",
		"source_id":         resultID.String(),
		"base_version":      1,
		"query":             "What is the claim limit?",
		"expected_behavior": "Must state 10000 EUR",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	var createdVer evalVersionResponse
	if err := json.Unmarshal(w.Body.Bytes(), &createdVer); err != nil {
		t.Fatal(err)
	}
	if createdVer.Version != 2 || createdVer.Stage != "traces" || createdVer.RowCount != 2 {
		t.Fatalf("unexpected v2: %+v", createdVer)
	}
	v2ID, _ := uuid.Parse(createdVer.ID)
	v2Rows, err := queries.ListEvalDatasetRowsAll(ctx, v2ID)
	if err != nil || len(v2Rows) != 2 {
		t.Fatalf("expected 2 rows in v2, got %d (err=%v)", len(v2Rows), err)
	}
	var meta map[string]any
	_ = json.Unmarshal(v2Rows[1].Metadata, &meta)
	if meta["source"] != "eval_result" || meta["source_id"] != resultID.String() {
		t.Fatalf("unexpected metadata on new row: %+v", meta)
	}
	if _, hasUser := meta["user_id"]; hasUser {
		t.Fatalf("metadata must not contain user_id: %+v", meta)
	}

	// 6. Preview from negative feedback (valid message + deleted message -> 410)
	var sessionID, userMsgID, asstMsgID, fbID, deletedFbID uuid.UUID
	if err := db.Pool.QueryRow(ctx, `
		INSERT INTO gratia.chat_sessions (user_id, llm_id, title) VALUES ($1, $2, 'fb test') RETURNING id
	`, admin.ID, llm.ID).Scan(&sessionID); err != nil {
		t.Fatalf("insert chat_session: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Pool.Exec(ctx, "DELETE FROM gratia.chat_sessions WHERE id = $1", sessionID) })

	if err := db.Pool.QueryRow(ctx, `
		INSERT INTO gratia.chat_messages (session_id, ord, role, content)
		VALUES ($1, 1, 'user', 'What is my policy premium?') RETURNING id
	`, sessionID).Scan(&userMsgID); err != nil {
		t.Fatalf("insert user msg: %v", err)
	}
	if err := db.Pool.QueryRow(ctx, `
		INSERT INTO gratia.chat_messages (session_id, ord, role, content)
		VALUES ($1, 2, 'assistant', 'I do not know.') RETURNING id
	`, sessionID).Scan(&asstMsgID); err != nil {
		t.Fatalf("insert assistant msg: %v", err)
	}
	if err := db.Pool.QueryRow(ctx, `
		INSERT INTO gratia.feedback (user_id, message_id, rating, comment)
		VALUES ($1, $2, -1, 'missed the policy table') RETURNING id
	`, admin.ID, asstMsgID).Scan(&fbID); err != nil {
		t.Fatalf("insert feedback: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Pool.Exec(ctx, "DELETE FROM gratia.feedback WHERE id = $1", fbID) })

	w = doReq(http.MethodGet, "/api/v1/eval/case-preview?source=feedback&id="+fbID.String(), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("preview feedback: %d %s", w.Code, w.Body.String())
	}
	var fbPrev evalCasePreviewResponse
	if err := json.Unmarshal(w.Body.Bytes(), &fbPrev); err != nil {
		t.Fatal(err)
	}
	if fbPrev.Query != "What is my policy premium?" || fbPrev.ActualResponse != "I do not know." || fbPrev.Comment != "missed the policy table" {
		t.Fatalf("unexpected feedback preview: %+v", fbPrev)
	}

	// Deleted message (message_id NULL) -> 410 Gone
	if err := db.Pool.QueryRow(ctx, `
		INSERT INTO gratia.feedback (user_id, message_id, rating, comment)
		VALUES ($1, NULL, -1, 'expired chat') RETURNING id
	`, admin.ID).Scan(&deletedFbID); err != nil {
		t.Fatalf("insert deleted feedback: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Pool.Exec(ctx, "DELETE FROM gratia.feedback WHERE id = $1", deletedFbID) })

	w = doReq(http.MethodGet, "/api/v1/eval/case-preview?source=feedback&id="+deletedFbID.String(), nil)
	if w.Code != http.StatusGone {
		t.Fatalf("expected 410 Gone for deleted message feedback, got %d: %s", w.Code, w.Body.String())
	}
}
