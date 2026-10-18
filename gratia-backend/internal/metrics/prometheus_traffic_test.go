package metrics

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestWriteTrafficPrometheus_HTTPAgentTokensChatJobsTika(t *testing.T) {
	ResetTrafficForTest()

	ObserveHTTP("GET", "/api/v1/agents/{id}", 200, 25*time.Millisecond)
	ObserveHTTP("GET", "/api/v1/agents/{id}", 500, 100*time.Millisecond)
	IncAgentRun("completed")
	IncAgentRun("failed")
	AddLLMTokens("gpt-test", 10, 20)
	IncChatMessage("user")
	IncChatMessage("assistant")
	IncFailedJob("AgentRunJob", "timeout")
	ObserveTika(50*time.Millisecond, nil)
	ObserveTika(10*time.Millisecond, errSample{})

	var buf bytes.Buffer
	WriteTrafficPrometheus(&buf)
	out := buf.String()

	require.Contains(t, out, `gratia_http_requests_total{method="GET",path="/api/v1/agents/{id}",status="200"} 1`)
	require.Contains(t, out, `gratia_http_requests_total{method="GET",path="/api/v1/agents/{id}",status="500"} 1`)
	require.Contains(t, out, "gratia_http_duration_seconds_bucket")
	require.Contains(t, out, `gratia_agent_runs_total{status="completed"} 1`)
	require.Contains(t, out, `gratia_agent_runs_total{status="failed"} 1`)
	require.Contains(t, out, `gratia_llm_tokens_total{direction="in",model="gpt-test"} 10`)
	require.Contains(t, out, `gratia_llm_tokens_total{direction="out",model="gpt-test"} 20`)
	require.Contains(t, out, `gratia_chat_messages_total{role="user"} 1`)
	require.Contains(t, out, `gratia_chat_messages_total{role="assistant"} 1`)
	require.Contains(t, out, `gratia_failed_jobs_total{kind="AgentRunJob",error_kind="timeout"} 1`)
	require.Contains(t, out, "gratia_tika_extraction_errors_total 1")
	require.Contains(t, out, "gratia_tika_extraction_duration_seconds_count 2")
	require.True(t, strings.Contains(out, "# TYPE gratia_http_requests_total counter"))
}

type errSample struct{}

func (errSample) Error() string { return "tika boom" }
