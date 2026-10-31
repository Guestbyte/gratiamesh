package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"gratia/internal/build"
	"gratia/internal/db"
	"gratia/internal/jobs/grpcserver"
	"gratia/internal/llmgateway"
	"gratia/internal/observability"
	"gratia/internal/storage"
)

type footerStatusResponse struct {
	Version            string                     `json:"version"`
	Commit             string                     `json:"commit,omitempty"`
	AppName            string                     `json:"app_name"`
	HealthStatus       string                     `json:"health_status"`
	HealthComponents   map[string]healthComponent `json:"health_components"`
	ChatRequests5m     int64                      `json:"chat_requests_5m"`
	ChatTokens5m       int64                      `json:"chat_tokens_5m"`
	ChatSessionsActive int64                      `json:"chat_sessions_active_5m"`
	GrafanaURL         string                     `json:"grafana_url,omitempty"`
	CheckedAt          string                     `json:"checked_at"`
}

func FooterStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.PoolHandle())

	out := footerStatusResponse{
		Version:          build.ReleaseVersion(),
		Commit:           build.ReleaseCommit(),
		AppName:          "GratiaMesh",
		HealthStatus:     "ok",
		HealthComponents: collectHealthComponents(ctx),
		GrafanaURL:       strings.TrimSpace(os.Getenv("GRATIA_GRAFANA_PUBLIC_URL")),
		CheckedAt:        time.Now().Format(time.RFC3339),
	}

	since5m := timestamptzSince(5 * time.Minute)
	if c, err := queries.CountUsageLogChatSince(ctx, since5m); err == nil {
		out.ChatRequests5m = c
	}
	if t, err := queries.SumUsageTokensChatSince(ctx, since5m); err == nil {
		out.ChatTokens5m = t
	}
	if c, err := queries.CountChatSessionsActiveSince(ctx, since5m); err == nil {
		out.ChatSessionsActive = c
	}

	for _, c := range out.HealthComponents {
		if c.Status != "ok" {
			out.HealthStatus = "degraded"
			break
		}
	}

	if lf := observability.CheckLangfuse(ctx); lf != nil && lf.Connected {
		detail := "connected"
		if lf.Project != "" {
			detail = lf.Project
		}
		out.HealthComponents["langfuse"] = healthComponent{Status: "ok", Detail: detail}
	}
	if ls := observability.CheckLangSmith(); ls != nil && ls.Connected {
		detail := "connected"
		if ls.Project != "" {
			detail = ls.Project
		}
		out.HealthComponents["langsmith"] = healthComponent{Status: "ok", Detail: detail}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func collectHealthComponents(ctx context.Context) map[string]healthComponent {
	out := map[string]healthComponent{
		"app":       {Status: "ok"},
		"postgres":  {Status: "unknown"},
		"bifrost":   {Status: "unknown"},
		"seaweedfs": {Status: "unknown"},
		"worker":    {Status: "unknown"},
	}

	if db.Pool == nil {
		out["postgres"] = healthComponent{Status: "error", Detail: "not connected"}
	} else {
		start := time.Now()
		if err := db.Pool.Ping(ctx); err != nil {
			out["postgres"] = healthComponent{Status: "error", Detail: err.Error(), Latency: time.Since(start).Milliseconds()}
		} else {
			out["postgres"] = healthComponent{Status: "ok", Latency: time.Since(start).Milliseconds()}
		}
	}

	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	st, detail, lat := storage.Probe(probeCtx)
	cancel()
	switch st {
	case "ok":
		out["seaweedfs"] = healthComponent{Status: "ok", Latency: lat}
	case "disabled":
		out["seaweedfs"] = healthComponent{Status: "ok", Detail: "disabled"}
	default:
		if detail == "" {
			detail = "unavailable"
		}
		out["seaweedfs"] = healthComponent{Status: "error", Detail: detail, Latency: lat}
	}

	out["worker"] = probeWorker(ctx)

	needBifrost := true
	if db.Pool != nil {
		if ok, err := llmgateway.AnyProviderRequiresBifrost(ctx, db.New(db.Pool)); err == nil {
			needBifrost = ok
		}
	}
	if needBifrost {
		bifrostStart := time.Now()
		bifrostResp, bifrostErr := bifrostAPI(http.MethodGet, "/v1/models", nil)
		if bifrostErr != nil {
			out["bifrost"] = healthComponent{Status: "error", Detail: bifrostErr.Error(), Latency: time.Since(bifrostStart).Milliseconds()}
		} else {
			defer bifrostResp.Body.Close()
			if bifrostResp.StatusCode >= 200 && bifrostResp.StatusCode < 300 {
				out["bifrost"] = healthComponent{Status: "ok", Latency: time.Since(bifrostStart).Milliseconds()}
			} else {
				out["bifrost"] = healthComponent{Status: "error", Detail: bifrostResp.Status, Latency: time.Since(bifrostStart).Milliseconds()}
			}
		}
	} else {
		out["bifrost"] = healthComponent{Status: "ok", Detail: "skipped"}
	}
	return out
}

func probeWorker(ctx context.Context) healthComponent {
	addr := strings.TrimSpace(os.Getenv("GRPC_WORKER_ADDRESS"))
	if addr == "" {
		return healthComponent{Status: "ok", Detail: "not configured"}
	}
	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	start := time.Now()
	client, err := grpcserver.Dial(addr)
	if err != nil {
		return healthComponent{Status: "error", Detail: err.Error(), Latency: time.Since(start).Milliseconds()}
	}
	defer client.Close()
	if err := client.Ping(pingCtx); err != nil {
		return healthComponent{Status: "error", Detail: err.Error(), Latency: time.Since(start).Milliseconds()}
	}
	return healthComponent{Status: "ok", Latency: time.Since(start).Milliseconds()}
}
