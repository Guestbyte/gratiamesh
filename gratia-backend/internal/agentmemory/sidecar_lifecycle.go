package agentmemory

import (
	"context"
	"os"
	"strings"
	"time"
)

func sidecarMode() string {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("GRATIA_MEMORY_SIDECAR_MODE"))) {
	case "none", "off":
		return "none"
	case "docker", "operator":
		return "operator"
	case "k8s", "kubernetes":
		return "k8s"
	default:
		if os.Getenv("KUBERNETES_SERVICE_HOST") != "" {
			return "k8s"
		}
		if strings.TrimSpace(os.Getenv("GRATIA_SANDBOX_OPERATOR_URL")) != "" {
			return "operator"
		}
		return "none"
	}
}

// EnsureSidecarRunning starts ai-memory when settings turn enabled (best-effort per environment).
func EnsureSidecarRunning(ctx context.Context, cfg RuntimeConfig) (runtimeState string, startErr error) {
	_ = cfg
	switch sidecarMode() {
	case "k8s":
		return "k8s", EnsureSidecarK8s(ctx)
	case "operator":
		return "docker", EnsureSidecarViaOperator(ctx)
	default:
		return "manual", nil
	}
}

// EnsureSidecarAndProbe starts the sidecar when settings newly enable memory, then probes until ready or timeout.
func EnsureSidecarAndProbe(ctx context.Context, cfg RuntimeConfig, wasEnabled bool) SidecarHealth {
	if !cfg.Enabled {
		return ProbeSidecar(ctx, cfg)
	}
	if wasEnabled {
		return ProbeSidecar(ctx, cfg)
	}
	out := SidecarHealth{}
	state, err := EnsureSidecarRunning(ctx, cfg)
	out.RuntimeState = state
	if err != nil {
		out.StartError = err.Error()
	}
	deadline := time.Now().Add(90 * time.Second)
	for {
		probe := ProbeSidecar(ctx, cfg)
		out.Reachable = probe.Reachable
		out.AdminOK = probe.AdminOK
		out.ProbeError = probe.ProbeError
		if sidecarProbeOK(cfg, probe) {
			out.StartError = ""
			return out
		}
		if time.Now().After(deadline) {
			if !out.Reachable && out.ProbeError == "" {
				out.ProbeError = "sidecar not reachable after start attempt"
			}
			return out
		}
		select {
		case <-ctx.Done():
			return out
		case <-time.After(2 * time.Second):
		}
	}
}

func sidecarProbeOK(cfg RuntimeConfig, probe SidecarHealth) bool {
	if !probe.Reachable {
		return false
	}
	if cfg.HasRootToken || strings.TrimSpace(os.Getenv("AI_MEMORY_ROOT_TOKEN")) != "" {
		return probe.AdminOK
	}
	return true
}
