package evalrunner

import (
	"context"
	"testing"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/google/uuid"
)

func TestWithEvalActor_InjectsCreatedBy(t *testing.T) {
	uid := uuid.MustParse("c5b15fad-d22e-48eb-a040-d2a0c498c76d")
	ctx := withEvalActor(context.Background(), db.GratiaEvalRun{
		CreatedBy: uuid.NullUUID{UUID: uid, Valid: true},
	})
	got, err := auth.CurrentUserID(ctx)
	if err != nil || got != uid.String() {
		t.Fatalf("CurrentUserID=%q err=%v want %s", got, err, uid)
	}
}

func TestWithEvalActor_PrefersRunAsUserID(t *testing.T) {
	creator := uuid.New()
	runAs := uuid.New()
	ctx := withEvalActor(context.Background(), db.GratiaEvalRun{
		CreatedBy:   uuid.NullUUID{UUID: creator, Valid: true},
		RunAsUserID: uuid.NullUUID{UUID: runAs, Valid: true},
	})
	got, err := auth.CurrentUserID(ctx)
	if err != nil || got != runAs.String() {
		t.Fatalf("CurrentUserID=%q err=%v want run_as %s", got, err, runAs)
	}
}

func TestWithEvalActor_NoCreatedBy(t *testing.T) {
	ctx := withEvalActor(context.Background(), db.GratiaEvalRun{})
	if _, err := auth.CurrentUserID(ctx); err == nil {
		t.Fatal("expected missing user")
	}
}
