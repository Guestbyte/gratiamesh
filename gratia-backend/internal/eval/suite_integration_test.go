package eval_test

import (
	"context"
	"os"
	"testing"

	"gratia/internal/db"
	"gratia/internal/eval"

	"github.com/google/uuid"
	"math/big"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCreateEvalSuite_Integration(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public"
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("postgres ping: %v", err)
	}
	var exists bool
	_ = pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables
			WHERE table_schema='gratia' AND table_name='eval_suites'
		)`).Scan(&exists)
	if !exists {
		t.Skip("eval_suites missing (run migration 00073)")
	}

	q := db.New(pool)
	user, err := q.GetUserByEmail(ctx, "root")
	if err != nil {
		t.Skipf("root: %v", err)
	}
	agents, err := q.ListAgents(ctx, db.ListAgentsParams{Limit: 1, Offset: 0})
	if err != nil || len(agents) == 0 {
		t.Skip("no agents seeded")
	}
	agent := agents[0]

	dsName := "suite-ds-" + uuid.New().String()[:8]
	ds, err := q.CreateEvalDataset(ctx, db.CreateEvalDatasetParams{
		Name: dsName, Description: "suite test", CreatedBy: user.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = q.DeleteEvalDataset(context.Background(), ds.ID) })

	rows, err := eval.NormalizeCases([]eval.Case{
		{Query: "hola", ExpectedAnswer: "mundo"},
	})
	if err != nil {
		t.Fatal(err)
	}
	pub, err := eval.PublishVersion(ctx, pool, eval.PublishParams{
		DatasetID: ds.ID, PublishedBy: user.ID, Stage: "seed", Rows: rows,
	})
	if err != nil {
		t.Fatal(err)
	}

	in := eval.SuiteInput{
		Name:                   "suite-" + uuid.New().String()[:8],
		DatasetID:              ds.ID.String(),
		PinnedDatasetVersionID: pub.Version.ID.String(),
		TargetKind:             eval.TargetKindAgent,
		TargetAgentID:          agent.ID.String(),
	}
	if err := eval.NormalizeSuite(&in); err != nil {
		t.Fatal(err)
	}
	judges, _ := eval.MarshalJudges(in.Judges)
	budgets, _ := eval.MarshalBudgets(in.Budgets)
	thresholds, _ := eval.MarshalThresholds(in.Thresholds)

	suite, err := q.CreateEvalSuite(ctx, db.CreateEvalSuiteParams{
		Name:                    in.Name,
		Description:             "integration",
		DatasetID:               ds.ID,
		PinnedDatasetVersionID:  pub.Version.ID,
		UseLatestDatasetVersion: false,
		TargetKind:              in.TargetKind,
		TargetAgentID:           uuid.NullUUID{UUID: agent.ID, Valid: true},
		CompareBaseline:         in.CompareBaseline,
		CreatedBy:               user.ID,
		TargetOverrides:         []byte(`{}`),
		Judges:                  judges,
		Budgets:                 budgets,
		Thresholds:              thresholds,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = q.DeleteEvalSuite(context.Background(), suite.ID) })

	if suite.TargetKind != "agent" || !suite.TargetAgentID.Valid {
		t.Fatalf("suite=%+v", suite)
	}

	linked, err := q.UpdateAgentEvalSuiteID(ctx, db.UpdateAgentEvalSuiteIDParams{
		ID:          agent.ID,
		EvalSuiteID: uuid.NullUUID{UUID: suite.ID, Valid: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = q.UpdateAgentEvalSuiteID(context.Background(), db.UpdateAgentEvalSuiteIDParams{
			ID: agent.ID, EvalSuiteID: uuid.NullUUID{},
		})
	})
	if !linked.EvalSuiteID.Valid || linked.EvalSuiteID.UUID != suite.ID {
		t.Fatalf("link=%+v", linked.EvalSuiteID)
	}

	latest, err := q.LatestEvalDatasetVersionID(ctx, ds.ID)
	if err != nil || latest != pub.Version.ID {
		t.Fatalf("latest=%v err=%v", latest, err)
	}
}

func TestDiffRuns_Integration(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public"
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("postgres ping: %v", err)
	}

	q := db.New(pool)
	user, err := q.GetUserByEmail(ctx, "root")
	if err != nil {
		t.Skipf("root: %v", err)
	}
	agents, err := q.ListAgents(ctx, db.ListAgentsParams{Limit: 1, Offset: 0})
	if err != nil || len(agents) == 0 {
		t.Skip("no agents seeded")
	}
	agent := agents[0]

	ds, err := q.CreateEvalDataset(ctx, db.CreateEvalDatasetParams{
		Name: "diff-ds-" + uuid.New().String()[:8], Description: "diff test", CreatedBy: user.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = q.DeleteEvalDataset(context.Background(), ds.ID) })

	rows, err := eval.NormalizeCases([]eval.Case{
		{Query: "¿Cuál es el margen bruto?", ExpectedAnswer: "42%"},
		{Query: "¿Cuántos días de vacaciones?", ExpectedAnswer: "25"},
	})
	if err != nil {
		t.Fatal(err)
	}
	pub, err := eval.PublishVersion(ctx, pool, eval.PublishParams{
		DatasetID: ds.ID, PublishedBy: user.ID, Stage: "seed", Rows: rows,
	})
	if err != nil {
		t.Fatal(err)
	}
	dsRows, err := q.ListEvalDatasetRowsAll(ctx, pub.Version.ID)
	if err != nil || len(dsRows) != 2 {
		t.Fatalf("dsRows=%d err=%v", len(dsRows), err)
	}

	in := eval.SuiteInput{
		Name:                   "diff-suite-" + uuid.New().String()[:8],
		DatasetID:              ds.ID.String(),
		PinnedDatasetVersionID: pub.Version.ID.String(),
		TargetKind:             eval.TargetKindAgent,
		TargetAgentID:          agent.ID.String(),
	}
	if err := eval.NormalizeSuite(&in); err != nil {
		t.Fatal(err)
	}
	judges, _ := eval.MarshalJudges(in.Judges)
	budgets, _ := eval.MarshalBudgets(in.Budgets)
	thresholds, _ := eval.MarshalThresholds(in.Thresholds)
	suite, err := q.CreateEvalSuite(ctx, db.CreateEvalSuiteParams{
		Name: in.Name, Description: "diff", DatasetID: ds.ID, PinnedDatasetVersionID: pub.Version.ID,
		TargetKind: in.TargetKind, TargetAgentID: uuid.NullUUID{UUID: agent.ID, Valid: true},
		CompareBaseline: in.CompareBaseline, CreatedBy: user.ID,
		TargetOverrides: []byte(`{}`), Judges: judges, Budgets: budgets, Thresholds: thresholds,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = q.DeleteEvalSuite(context.Background(), suite.ID) })

	mkRun := func() db.GratiaEvalRun {
		r, err := q.CreateEvalRun(ctx, db.CreateEvalRunParams{
			SuiteID: suite.ID, DatasetVersionID: pub.Version.ID, TriggeredBy: "manual",
			TargetSnapshot: []byte(`{}`), CreatedBy: uuid.NullUUID{UUID: user.ID, Valid: true},
		})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	baseRun := mkRun()
	curRun := mkRun()

	// Row 0: pass -> fail (newly_failed). Row 1: fail -> pass (newly_passed).
	for _, rec := range []struct {
		runID  uuid.UUID
		rowID  uuid.UUID
		passed bool
	}{
		{baseRun.ID, dsRows[0].ID, true},
		{baseRun.ID, dsRows[1].ID, false},
		{curRun.ID, dsRows[0].ID, false},
		{curRun.ID, dsRows[1].ID, true},
	} {
		_, err := q.CreateEvalRunResult(ctx, db.CreateEvalRunResultParams{
			RunID: rec.runID, RowID: rec.rowID, Passed: rec.passed,
			CostUsd: pgtype.Numeric{Int: big.NewInt(0), Valid: true},
			Response: []byte(`{"content":"ok"}`), JudgeScores: []byte(`[]`),
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	diff, err := eval.DiffRuns(ctx, q, baseRun.ID, curRun.ID, pub.Version.ID)
	if err != nil {
		t.Fatalf("DiffRuns: %v", err)
	}
	if diff.NewlyFailed.Total != 1 || diff.NewlyFailed.Cases[0].RowID != dsRows[0].ID.String() || diff.NewlyFailed.Cases[0].Query == "" {
		t.Fatalf("newly_failed=%+v", diff.NewlyFailed)
	}
	if diff.NewlyPassed.Total != 1 || diff.NewlyPassed.Cases[0].RowID != dsRows[1].ID.String() || diff.NewlyPassed.Cases[0].Query == "" {
		t.Fatalf("newly_passed=%+v", diff.NewlyPassed)
	}
}
