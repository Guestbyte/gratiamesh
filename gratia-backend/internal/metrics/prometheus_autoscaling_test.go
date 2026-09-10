package metrics

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWriteAutoscalingPrometheus(t *testing.T) {
	beforeApplied := AutoscalingAppliedTotal()
	beforeDry := AutoscalingDryRunTotal()
	beforeBlocked := AutoscalingBlockedTotal()

	RecordAutoscalingEvent("applied")
	RecordAutoscalingEvent("dry_run")
	RecordAutoscalingEvent("blocked")
	RecordAutoscalingEvent("other")

	require.Equal(t, beforeApplied+1, AutoscalingAppliedTotal())
	require.Equal(t, beforeDry+1, AutoscalingDryRunTotal())
	require.Equal(t, beforeBlocked+1, AutoscalingBlockedTotal())

	var buf bytes.Buffer
	WriteAutoscalingPrometheus(&buf, context.Background(), nil)
	out := buf.String()
	require.Contains(t, out, "gratiamesh_autoscaling_events_total{result=\"applied\"}")
	require.Contains(t, out, "gratiamesh_autoscaling_events_total{result=\"dry_run\"}")
	require.Contains(t, out, "gratiamesh_autoscaling_events_total{result=\"blocked\"}")
	require.Contains(t, out, "gratiamesh_autoscaling_reconcile_events_total")
	require.Contains(t, out, "gratiamesh_autoscaling_events_24h{target_type=\"worker\"} 0")
	require.Contains(t, out, "gratiamesh_autoscaling_events_outcome_24h{result=\"dry_run\"} 0")
	require.True(t, strings.Contains(out, "# TYPE gratiamesh_autoscaling_events_total counter"))
}
