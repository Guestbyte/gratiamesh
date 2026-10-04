package agentrun

import (
	"context"
	"errors"
	"testing"

	"gratia/internal/db"
	"gratia/internal/runtimeconfig"

	"github.com/google/uuid"
)

func TestScheduleAsyncRunFailsClosedBeforeWritingRun(t *testing.T) {
	previous := db.Pool
	db.Pool = nil
	t.Cleanup(func() { db.Pool = previous })
	_, err := ScheduleAsyncRunInput(context.Background(), nil, uuid.New(), uuid.New(), AsyncRunInput{SessionID: uuid.New()})
	if !errors.Is(err, runtimeconfig.ErrRuntimeUnavailable) {
		t.Fatalf("ScheduleAsyncRunInput error = %v, want fail-closed runtime config error", err)
	}
}
