package eval_test

import (
	"context"
	"os"
	"testing"

	"gratia/internal/db"
	"gratia/internal/eval"

	"github.com/google/uuid"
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
