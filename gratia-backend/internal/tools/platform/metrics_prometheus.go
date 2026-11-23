package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"gratia/internal/db"
)

func init() {
	register("metrics.prometheus_query", actionPrometheusQuery)
}

// Allowed metric name prefixes for free-form PromQL (defense in depth).
var promMetricAllowPrefixes = []string{
	"gratia_",
	"gratiamesh_",
	"background_jobs_",
	"reaper_",
	"rag_",
	"context_policy_",
	"graph_",
}

var promForbidden = regexp.MustCompile(`(?i)(;|\n|\r|\{ *__|process_|\bnode_|\bkube_|\bgo_info\b|config|secret|password)`)

var promPresets = map[string]string{
	"dbpool_acquired": `gratia_dbpool_acquired_conns`,
	"dbpool_max":      `gratia_dbpool_max_conns`,
	"dbpool_idle":     `gratia_dbpool_idle_conns`,
	"dbpool_total":    `gratia_dbpool_total_conns`,
	"dbpool_pressure": `rate(gratia_dbpool_empty_acquire_total[5m])`,
	"dbpool_wait":     `rate(gratia_dbpool_acquire_seconds_total[5m])`,
	"http_rps":        `sum(rate(gratia_http_requests_total[5m]))`,
	"http_5xx":        `sum(rate(gratia_http_requests_total{status=~"5.."}[5m])) or vector(0)`,
	"http_p95":        `histogram_quantile(0.95, sum(rate(gratia_http_duration_seconds_bucket[5m])) by (le)) or vector(0)`,
	"http_p50":        `histogram_quantile(0.50, sum(rate(gratia_http_duration_seconds_bucket[5m])) by (le)) or vector(0)`,
	"goroutines":      `gratia_goroutines`,
	"memory_alloc":    `gratia_memory_alloc_bytes`,
	"heap_inuse":      `gratia_heap_inuse_bytes`,
	"jobs_pending":    `background_jobs_pending`,
	"jobs_running":    `background_jobs_running`,
	"agent_runs":      `sum by (status) (rate(gratia_agent_runs_total[5m]))`,
	"tokens":          `sum by (direction) (rate(gratia_llm_tokens_total[5m]))`,
	"rag_errors":      `rate(rag_retrieval_errors_total[5m])`,
	"failed_jobs":     `sum by (kind) (rate(gratia_failed_jobs_total[5m]))`,
	"quota_blocks":    `sum by (kind) (rate(gratiamesh_guardrail_blocks_total[5m]))`,
	"ingest_fail":     `sum by (kind) (rate(gratia_failed_jobs_total{kind=~"Ingest.*|Sync.*|Reindex.*"}[5m]))`,
	"ingest_docs":     `sum by (outcome) (rate(gratia_ingest_documents_total[5m]))`,
	"sync_enqueue":    `sum by (source_type) (rate(gratia_sync_enqueued_total[5m]))`,
	"embed_coverage":  `gratia_knowledge_embedding_coverage`,
	"db_size":         `gratia_pg_database_bytes`,
	"s3_bytes":        `sum(gratia_s3_bytes)`,
	"s3_objects":      `sum(gratia_s3_objects)`,
	"tika_errors":     `rate(gratia_tika_extraction_errors_total[5m])`,
	"rag_degraded":    `rate(rag_reranker_degraded_total[5m])`,
	"graph_extract":   `sum by (outcome) (rate(graph_extraction_jobs_total[5m]))`,
	"ds_probes":       `sum by (kind,result) (rate(gratia_datasource_probes_total[5m]))`,
}

func actionPrometheusQuery(ctx context.Context, _ *db.Queries, args json.RawMessage) (string, error) {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("GRATIA_PROMETHEUS_URL")), "/")
	if base == "" {
		return encodeJSON(map[string]any{
			"ok":      false,
			"error":   "prometheus_not_configured",
			"message": "GRATIA_PROMETHEUS_URL is unset. Enable observability (make observability-up) or point to an internal Prometheus. Use gm_runtime_snapshot for in-process pool/process gauges without Prometheus.",
			"presets": presetNames(),
		})
	}

	var params struct {
		Preset string `json:"preset"`
		Query  string `json:"query"`
		Range  bool   `json:"range"`
		Window string `json:"window"` // e.g. 15m, 1h (range only); default 15m, max 6h
		Step   string `json:"step"`   // default 30s
	}
	_ = json.Unmarshal(emptyArgs(args), &params)

	expr := strings.TrimSpace(params.Query)
	presetUsed := ""
	if p := strings.TrimSpace(params.Preset); p != "" {
		q, ok := promPresets[p]
		if !ok {
			return "", fmt.Errorf("unknown preset %q; allowed: %s", p, strings.Join(presetNames(), ", "))
		}
		expr = q
		presetUsed = p
	}
	if expr == "" {
		return "", fmt.Errorf("provide preset or query")
	}
	if err := validatePromQL(expr); err != nil {
		return "", err
	}

	timeout := 8 * time.Second
	qctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	client := &http.Client{Timeout: timeout}
	var (
		rawURL string
		kind   string
	)
	if params.Range {
		window := parsePromWindow(params.Window, 15*time.Minute, 6*time.Hour)
		step := strings.TrimSpace(params.Step)
		if step == "" {
			step = "30s"
		}
		end := time.Now().UTC()
		start := end.Add(-window)
		u, err := url.Parse(base + "/api/v1/query_range")
		if err != nil {
			return "", fmt.Errorf("prometheus url: %w", err)
		}
		q := u.Query()
		q.Set("query", expr)
		q.Set("start", fmt.Sprintf("%d", start.Unix()))
		q.Set("end", fmt.Sprintf("%d", end.Unix()))
		q.Set("step", step)
		u.RawQuery = q.Encode()
		rawURL = u.String()
		kind = "range"
	} else {
		u, err := url.Parse(base + "/api/v1/query")
		if err != nil {
			return "", fmt.Errorf("prometheus url: %w", err)
		}
		q := u.Query()
		q.Set("query", expr)
		u.RawQuery = q.Encode()
		rawURL = u.String()
		kind = "instant"
	}

	req, err := http.NewRequestWithContext(qctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return encodeJSON(map[string]any{
			"ok":      false,
			"error":   "prometheus_unreachable",
			"message": err.Error(),
			"preset":  presetUsed,
			"query":   expr,
		})
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return "", fmt.Errorf("read prometheus: %w", err)
	}
	if resp.StatusCode >= 300 {
		return encodeJSON(map[string]any{
			"ok":         false,
			"error":      "prometheus_http_error",
			"status":     resp.StatusCode,
			"body":       truncateRunes(string(body), 800),
			"preset":     presetUsed,
			"query":      expr,
			"query_kind": kind,
		})
	}

	var prom any
	if err := json.Unmarshal(body, &prom); err != nil {
		return encodeJSON(map[string]any{
			"ok":     false,
			"error":  "prometheus_bad_json",
			"body":   truncateRunes(string(body), 800),
			"preset": presetUsed,
			"query":  expr,
		})
	}
	return encodeJSON(map[string]any{
		"ok":          true,
		"preset":      presetUsed,
		"query":       expr,
		"query_kind":  kind,
		"result":      prom,
		"grafana_url": strings.TrimSpace(os.Getenv("GRATIA_GRAFANA_PUBLIC_URL")),
	})
}

func presetNames() []string {
	out := make([]string, 0, len(promPresets))
	for k := range promPresets {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func validatePromQL(expr string) error {
	if len(expr) > 800 {
		return fmt.Errorf("query too long (max 800 chars)")
	}
	if promForbidden.MatchString(expr) {
		return fmt.Errorf("query rejected by allowlist safety filter")
	}
	lower := strings.ToLower(expr)
	okPrefix := false
	for _, p := range promMetricAllowPrefixes {
		if strings.Contains(lower, strings.ToLower(p)) {
			okPrefix = true
			break
		}
	}
	// vector(0) alone is used in presets with OR — still need a gratia metric in the same expr
	if !okPrefix {
		return fmt.Errorf("query must reference an allowed metric prefix (%s)", strings.Join(promMetricAllowPrefixes, ", "))
	}
	return nil
}

func parsePromWindow(s string, def, max time.Duration) time.Duration {
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return def
	}
	if d > max {
		return max
	}
	return d
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
