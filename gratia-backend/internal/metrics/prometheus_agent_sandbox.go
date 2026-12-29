package metrics

import (
	"fmt"
	"io"
	"sync"
	"sync/atomic"
)

var (
	agentSandboxMu            sync.Mutex
	agentSandboxActive        = map[string]*atomic.Int64{}
	agentSandboxCmds          = map[string]*atomic.Uint64{}
	agentSandboxApprovals     = map[string]*atomic.Uint64{}
	agentSandboxEgress        = map[string]*atomic.Uint64{}
	agentSandboxQuotaExceeded = map[string]*atomic.Uint64{}
	agentSandboxActiveSeconds atomic.Int64
	agentSandboxArtifactBytes atomic.Int64
)

func setLabeledGauge(mu *sync.Mutex, m map[string]*atomic.Int64, key string, delta int64) {
	mu.Lock()
	g, ok := m[key]
	if !ok {
		g = &atomic.Int64{}
		m[key] = g
	}
	mu.Unlock()
	if g.Add(delta) < 0 {
		g.Store(0)
	}
}

// AddAgentSandboxActive adjusts the active agent sandbox sessions gauge (template|runtime).
func AddAgentSandboxActive(template, runtime string, delta int64) {
	if template == "" {
		template = "unknown"
	}
	if runtime == "" {
		runtime = "unknown"
	}
	setLabeledGauge(&agentSandboxMu, agentSandboxActive, template+"|"+runtime, delta)
}

// IncAgentSandboxCommand counts one agent sandbox command outcome (template|runtime|result).
func IncAgentSandboxCommand(template, runtime, result string) {
	if template == "" {
		template = "unknown"
	}
	if runtime == "" {
		runtime = "unknown"
	}
	if result == "" {
		result = "error"
	}
	addLabeledCounter(&agentSandboxMu, agentSandboxCmds, template+"|"+runtime+"|"+result, 1)
}

// IncAgentSandboxApproval counts HITL approval outcomes (mode|result).
func IncAgentSandboxApproval(mode, result string) {
	if mode == "" {
		mode = "balanced"
	}
	if result == "" {
		result = "unknown"
	}
	addLabeledCounter(&agentSandboxMu, agentSandboxApprovals, mode+"|"+result, 1)
}

// IncAgentSandboxEgress counts egress proxy decisions (allowed|denied) without high-cardinality host labels.
func IncAgentSandboxEgress(decision string) {
	if decision != "allowed" {
		decision = "denied"
	}
	addLabeledCounter(&agentSandboxMu, agentSandboxEgress, decision, 1)
}

// AddAgentSandboxActiveSeconds adds active sandbox seconds to the total counter.
func AddAgentSandboxActiveSeconds(n int64) {
	if n > 0 {
		agentSandboxActiveSeconds.Add(n)
	}
}

// IncAgentSandboxQuotaExceeded counts quota denials by kind (daily_minutes|persistent_bytes).
func IncAgentSandboxQuotaExceeded(kind string) {
	if kind == "" {
		kind = "unknown"
	}
	addLabeledCounter(&agentSandboxMu, agentSandboxQuotaExceeded, kind, 1)
}

// AddAgentSandboxArtifactBytes adds published artifact bytes to the counter.
func AddAgentSandboxArtifactBytes(n int64) {
	if n > 0 {
		agentSandboxArtifactBytes.Add(n)
	}
}

// WriteAgentSandboxPrometheus emits Prometheus metrics for agent Linux workspaces.
func WriteAgentSandboxPrometheus(w io.Writer) {
	agentSandboxMu.Lock()
	defer agentSandboxMu.Unlock()
	fmt.Fprintf(w, "# HELP gratiamesh_agent_sandbox_sessions_active Active agent Linux workspace sessions\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_agent_sandbox_sessions_active gauge\n")
	for k, g := range agentSandboxActive {
		tpl, rt, _ := splitTwo(k)
		fmt.Fprintf(w, "gratiamesh_agent_sandbox_sessions_active{template=%q,runtime=%q} %d\n", tpl, rt, g.Load())
	}
	fmt.Fprintf(w, "# HELP gratiamesh_agent_sandbox_commands_total Agent sandbox commands executed by template, runtime and result\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_agent_sandbox_commands_total counter\n")
	for k, c := range agentSandboxCmds {
		tpl, rest, _ := splitTwo(k)
		rt, res, _ := splitTwo(rest)
		fmt.Fprintf(w, "gratiamesh_agent_sandbox_commands_total{template=%q,runtime=%q,result=%q} %d\n", tpl, rt, res, c.Load())
	}
	fmt.Fprintf(w, "# HELP gratiamesh_agent_sandbox_approvals_total Agent sandbox approval decisions\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_agent_sandbox_approvals_total counter\n")
	for k, c := range agentSandboxApprovals {
		mode, res, _ := splitTwo(k)
		fmt.Fprintf(w, "gratiamesh_agent_sandbox_approvals_total{mode=%q,result=%q} %d\n", mode, res, c.Load())
	}
	fmt.Fprintf(w, "# HELP gratiamesh_agent_sandbox_artifact_bytes_total Total bytes published as agent sandbox artifacts\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_agent_sandbox_artifact_bytes_total counter\n")
	fmt.Fprintf(w, "gratiamesh_agent_sandbox_artifact_bytes_total %d\n", agentSandboxArtifactBytes.Load())
	fmt.Fprintf(w, "# HELP gratiamesh_agent_sandbox_egress_total Agent sandbox egress proxy decisions\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_agent_sandbox_egress_total counter\n")
	for decision, c := range agentSandboxEgress {
		fmt.Fprintf(w, "gratiamesh_agent_sandbox_egress_total{decision=%q} %d\n", decision, c.Load())
	}
	fmt.Fprintf(w, "# HELP gratiamesh_agent_sandbox_active_seconds_total Total active agent sandbox seconds\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_agent_sandbox_active_seconds_total counter\n")
	fmt.Fprintf(w, "gratiamesh_agent_sandbox_active_seconds_total %d\n", agentSandboxActiveSeconds.Load())
	fmt.Fprintf(w, "# HELP gratiamesh_agent_sandbox_quota_exceeded_total Agent sandbox quota denials by kind\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_agent_sandbox_quota_exceeded_total counter\n")
	for kind, c := range agentSandboxQuotaExceeded {
		fmt.Fprintf(w, "gratiamesh_agent_sandbox_quota_exceeded_total{kind=%q} %d\n", kind, c.Load())
	}
}
