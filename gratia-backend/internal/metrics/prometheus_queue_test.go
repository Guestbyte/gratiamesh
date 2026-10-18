package metrics

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWriteBackgroundJobsPrometheus(t *testing.T) {
	var buf bytes.Buffer
	WriteBackgroundJobsPrometheus(&buf, context.Background(), nil)

	out := buf.String()
	require.Contains(t, out, "# HELP background_jobs_pending Pending background jobs")
	require.Contains(t, out, "# TYPE background_jobs_pending gauge")
	require.Contains(t, out, "background_jobs_pending 0\n")
	require.Contains(t, out, "# TYPE background_jobs_running gauge")
	require.Contains(t, out, "background_jobs_running 0\n")
	require.Contains(t, out, "# TYPE reaper_reclaimed_total counter")
	require.True(t, strings.Contains(out, "reaper_reclaimed_total "))
}

func TestAddReaperReclaimed(t *testing.T) {
	before := ReaperReclaimedTotal()
	AddReaperReclaimed(2)
	require.Equal(t, before+2, ReaperReclaimedTotal())
	AddReaperReclaimed(0)
	AddReaperReclaimed(-1)
	require.Equal(t, before+2, ReaperReclaimedTotal())
}
