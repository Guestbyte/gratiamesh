package agentmemory

import (
	"context"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// AgentMemoryDiagnostics explains why runtime memory tools may be absent for an agent.
type AgentMemoryDiagnostics struct {
	MemoryEnabled   bool   `json:"memory_enabled"`
	ToolsAvailable  bool   `json:"tools_available"`
	Reason          string `json:"reason"`
	ReadyMemories   int    `json:"ready_memories"`
	BoundMemories   int    `json:"bound_memories"`
	CredentialReady bool   `json:"credential_ready"`
}

// DiagnosticsForAgent inspects config, bindings, and credentials (no MCP calls).
func DiagnosticsForAgent(ctx context.Context, q *db.Queries, agentID uuid.UUID) (AgentMemoryDiagnostics, error) {
	out := AgentMemoryDiagnostics{Reason: "ok"}
	cfgRaw, err := q.GetMemoryConfig(ctx)
	if err != nil {
		return out, err
	}
	cfg, err := ParseRuntimeConfig(cfgRaw)
	if err != nil {
		return out, err
	}
	out.MemoryEnabled = cfg.Enabled
	if !cfg.Enabled {
		out.Reason = "memory_disabled"
		return out, nil
	}
	all, err := q.ListAgentMemoryMembershipsForAgent(ctx, agentID)
	if err != nil {
		return out, err
	}
	out.BoundMemories = len(all)
	if len(all) == 0 {
		out.Reason = "no_bindings"
		return out, nil
	}
	ready, err := q.ListMemoriesForAgent(ctx, agentID)
	if err != nil {
		return out, err
	}
	out.ReadyMemories = len(ready)
	if len(ready) == 0 {
		out.Reason = "memory_not_ready"
		return out, nil
	}
	cred, err := q.GetAgentMemoryCredential(ctx, agentID)
	if err != nil || cred.Status != "ready" || len(cred.APIKeyEnc) == 0 {
		out.Reason = "credential_not_ready"
		return out, nil
	}
	out.CredentialReady = true
	out.ToolsAvailable = true
	return out, nil
}
