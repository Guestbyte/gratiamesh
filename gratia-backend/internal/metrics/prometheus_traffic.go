package metrics

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// HTTP / traffic / usage series documented in docs/OPERATIONS.md §2.

var (
	httpMu       sync.Mutex
	httpRequests = map[string]*atomic.Uint64{} // key: method|path|status
	httpDurMu    sync.Mutex
	httpDuration = map[string]*httpHist{} // key: method|path

	agentRunsCompleted atomic.Uint64
	agentRunsFailed    atomic.Uint64

	llmTokMu    sync.Mutex
	llmTokens   = map[string]*atomic.Uint64{} // key: direction|model
	chatMsgMu   sync.Mutex
	chatMsgs    = map[string]*atomic.Uint64{} // key: role
	failedJobMu sync.Mutex
	failedJobs  = map[string]*atomic.Uint64{} // key: kind|error_kind

	channelMu     sync.Mutex
	channelEvents = map[string]*atomic.Uint64{} // key: event|kind

	tikaErrors     atomic.Uint64
	tikaDurSumNs   atomic.Uint64
	tikaDurCount   atomic.Uint64
	tikaDurBuckets [httpDurationBucketCount]atomic.Uint64
)

const httpDurationBucketCount = 11

// httpDurationBuckets are upper bounds in seconds (Prometheus histogram le).
var httpDurationBuckets = [httpDurationBucketCount]float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

type httpHist struct {
	sumNs   atomic.Uint64
	count   atomic.Uint64
	buckets [httpDurationBucketCount]atomic.Uint64
}

func httpReqKey(method, path, status string) string {
	return method + "|" + path + "|" + status
}

func httpDurKey(method, path string) string {
	return method + "|" + path
}

// ObserveHTTP records one finished HTTP request.
func ObserveHTTP(method, path string, status int, d time.Duration) {
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		method = "UNKNOWN"
	}
	path = normalizeHTTPPath(path)
	statusClass := fmt.Sprintf("%d", status)
	if status < 100 || status > 599 {
		statusClass = "0"
	}

	k := httpReqKey(method, path, statusClass)
	httpMu.Lock()
	c, ok := httpRequests[k]
	if !ok {
		c = &atomic.Uint64{}
		httpRequests[k] = c
	}
	httpMu.Unlock()
	c.Add(1)

	sec := d.Seconds()
	dk := httpDurKey(method, path)
	httpDurMu.Lock()
	h, ok := httpDuration[dk]
	if !ok {
		h = &httpHist{}
		httpDuration[dk] = h
	}
	httpDurMu.Unlock()
	h.count.Add(1)
	if sec > 0 {
		h.sumNs.Add(uint64(d.Nanoseconds()))
	}
	for i, le := range httpDurationBuckets {
		if sec <= le {
			h.buckets[i].Add(1)
		}
	}
}

func normalizeHTTPPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return "unknown"
	}
	if len(path) > 120 {
		path = path[:120]
	}
	return path
}

// IncAgentRun increments agent run counters (status: completed|failed).
func IncAgentRun(status string) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed", "ok", "success":
		agentRunsCompleted.Add(1)
	default:
		agentRunsFailed.Add(1)
	}
}

// AddLLMTokens records prompt/completion tokens attributed to a model name.
func AddLLMTokens(model string, tokensIn, tokensOut int32) {
	model = sanitizeLabel(model, 64)
	if model == "" {
		model = "unknown"
	}
	if tokensIn > 0 {
		addLabeledCounter(&llmTokMu, llmTokens, "in|"+model, uint64(tokensIn))
	}
	if tokensOut > 0 {
		addLabeledCounter(&llmTokMu, llmTokens, "out|"+model, uint64(tokensOut))
	}
}

// IncChatMessage increments chat message counter by role.
func IncChatMessage(role string) {
	role = sanitizeLabel(strings.ToLower(strings.TrimSpace(role)), 32)
	if role == "" {
		role = "unknown"
	}
	addLabeledCounter(&chatMsgMu, chatMsgs, role, 1)
}

// IncAgentChannel records channel lifecycle / bootstrap events (create|rotate|delete|embed_boot).
func IncAgentChannel(event, kind string) {
	event = sanitizeLabel(strings.ToLower(strings.TrimSpace(event)), 32)
	if event == "" {
		event = "unknown"
	}
	kind = sanitizeLabel(strings.ToLower(strings.TrimSpace(kind)), 32)
	if kind == "" {
		kind = "unknown"
	}
	addLabeledCounter(&channelMu, channelEvents, event+"|"+kind, 1)
}

// IncFailedJob increments DLQ / exhausted job counter.
func IncFailedJob(kind, errorKind string) {
	kind = sanitizeLabel(kind, 64)
	if kind == "" {
		kind = "unknown"
	}
	errorKind = sanitizeLabel(errorKind, 64)
	if errorKind == "" {
		errorKind = "unknown"
	}
	addLabeledCounter(&failedJobMu, failedJobs, kind+"|"+errorKind, 1)
}

// ObserveTika records one Tika extract attempt (duration always; errors on err != nil).
func ObserveTika(d time.Duration, err error) {
	tikaDurCount.Add(1)
	if d > 0 {
		tikaDurSumNs.Add(uint64(d.Nanoseconds()))
	}
	sec := d.Seconds()
	for i, le := range httpDurationBuckets {
		if sec <= le {
			tikaDurBuckets[i].Add(1)
		}
	}
	if err != nil {
		tikaErrors.Add(1)
	}
}

func addLabeledCounter(mu *sync.Mutex, m map[string]*atomic.Uint64, key string, n uint64) {
	mu.Lock()
	c, ok := m[key]
	if !ok {
		c = &atomic.Uint64{}
		m[key] = c
	}
	mu.Unlock()
	c.Add(n)
}

func sanitizeLabel(s string, max int) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, `"`, "")
	s = strings.ReplaceAll(s, "\n", " ")
	if max > 0 && len(s) > max {
		s = s[:max]
	}
	return s
}

// WriteTrafficPrometheus emits HTTP, agent runs, tokens, chat, failed jobs, Tika series.
func WriteTrafficPrometheus(w io.Writer) {
	writeHTTPRequests(w)
	writeHTTPDuration(w)
	writeMemorySync(w)

	fmt.Fprintf(w, "# HELP gratia_agent_runs_total Agent run terminal outcomes\n")
	fmt.Fprintf(w, "# TYPE gratia_agent_runs_total counter\n")
	fmt.Fprintf(w, "gratia_agent_runs_total{status=\"completed\"} %d\n", agentRunsCompleted.Load())
	fmt.Fprintf(w, "gratia_agent_runs_total{status=\"failed\"} %d\n", agentRunsFailed.Load())

	fmt.Fprintf(w, "# HELP gratia_llm_tokens_total LLM tokens recorded in usage_log by direction and model\n")
	fmt.Fprintf(w, "# TYPE gratia_llm_tokens_total counter\n")
	writeSplitMap(w, &llmTokMu, llmTokens, func(key string, v uint64) {
		parts := strings.SplitN(key, "|", 2)
		dir, model := "unknown", "unknown"
		if len(parts) == 2 {
			dir, model = parts[0], parts[1]
		}
		fmt.Fprintf(w, "gratia_llm_tokens_total{direction=%q,model=%q} %d\n", dir, model, v)
	})

	fmt.Fprintf(w, "# HELP gratia_chat_messages_total Chat messages persisted by role\n")
	fmt.Fprintf(w, "# TYPE gratia_chat_messages_total counter\n")
	writeSplitMap(w, &chatMsgMu, chatMsgs, func(key string, v uint64) {
		fmt.Fprintf(w, "gratia_chat_messages_total{role=%q} %d\n", key, v)
	})

	fmt.Fprintf(w, "# HELP gratia_agent_channel_events_total Agent channel admin/bootstrap events\n")
	fmt.Fprintf(w, "# TYPE gratia_agent_channel_events_total counter\n")
	writeSplitMap(w, &channelMu, channelEvents, func(key string, v uint64) {
		parts := strings.SplitN(key, "|", 2)
		event, kind := "unknown", "unknown"
		if len(parts) == 2 {
			event, kind = parts[0], parts[1]
		}
		fmt.Fprintf(w, "gratia_agent_channel_events_total{event=%q,kind=%q} %d\n", event, kind, v)
	})

	fmt.Fprintf(w, "# HELP gratia_failed_jobs_total Background jobs exhausted into DLQ by kind and error_kind\n")
	fmt.Fprintf(w, "# TYPE gratia_failed_jobs_total counter\n")
	writeSplitMap(w, &failedJobMu, failedJobs, func(key string, v uint64) {
		parts := strings.SplitN(key, "|", 2)
		kind, ek := "unknown", "unknown"
		if len(parts) == 2 {
			kind, ek = parts[0], parts[1]
		}
		fmt.Fprintf(w, "gratia_failed_jobs_total{kind=%q,error_kind=%q} %d\n", kind, ek, v)
	})

	fmt.Fprintf(w, "# HELP gratia_tika_extraction_errors_total Tika extract failures\n")
	fmt.Fprintf(w, "# TYPE gratia_tika_extraction_errors_total counter\n")
	fmt.Fprintf(w, "gratia_tika_extraction_errors_total %d\n", tikaErrors.Load())

	fmt.Fprintf(w, "# HELP gratia_tika_extraction_duration_seconds Tika extract latency\n")
	fmt.Fprintf(w, "# TYPE gratia_tika_extraction_duration_seconds histogram\n")
	for i, le := range httpDurationBuckets {
		// Each ObserveTika increments every bucket with le >= duration → already cumulative.
		fmt.Fprintf(w, "gratia_tika_extraction_duration_seconds_bucket{le=\"%g\"} %d\n", le, tikaDurBuckets[i].Load())
	}
	fmt.Fprintf(w, "gratia_tika_extraction_duration_seconds_bucket{le=\"+Inf\"} %d\n", tikaDurCount.Load())
	fmt.Fprintf(w, "gratia_tika_extraction_duration_seconds_sum %.6f\n", float64(tikaDurSumNs.Load())/1e9)
	fmt.Fprintf(w, "gratia_tika_extraction_duration_seconds_count %d\n", tikaDurCount.Load())
}

func writeHTTPRequests(w io.Writer) {
	fmt.Fprintf(w, "# HELP gratia_http_requests_total HTTP requests by method, path pattern, and status\n")
	fmt.Fprintf(w, "# TYPE gratia_http_requests_total counter\n")
	httpMu.Lock()
	keys := make([]string, 0, len(httpRequests))
	for k := range httpRequests {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts := strings.SplitN(k, "|", 3)
		if len(parts) != 3 {
			continue
		}
		fmt.Fprintf(w, "gratia_http_requests_total{method=%q,path=%q,status=%q} %d\n",
			parts[0], parts[1], parts[2], httpRequests[k].Load())
	}
	httpMu.Unlock()
}

func writeHTTPDuration(w io.Writer) {
	fmt.Fprintf(w, "# HELP gratia_http_duration_seconds HTTP request duration by method and path pattern\n")
	fmt.Fprintf(w, "# TYPE gratia_http_duration_seconds histogram\n")
	httpDurMu.Lock()
	keys := make([]string, 0, len(httpDuration))
	for k := range httpDuration {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		h := httpDuration[k]
		parts := strings.SplitN(k, "|", 2)
		if len(parts) != 2 {
			continue
		}
		method, path := parts[0], parts[1]
		for i, le := range httpDurationBuckets {
			fmt.Fprintf(w, "gratia_http_duration_seconds_bucket{method=%q,path=%q,le=%q} %d\n",
				method, path, fmt.Sprintf("%g", le), h.buckets[i].Load())
		}
		fmt.Fprintf(w, "gratia_http_duration_seconds_bucket{method=%q,path=%q,le=\"+Inf\"} %d\n",
			method, path, h.count.Load())
		fmt.Fprintf(w, "gratia_http_duration_seconds_sum{method=%q,path=%q} %.6f\n",
			method, path, float64(h.sumNs.Load())/1e9)
		fmt.Fprintf(w, "gratia_http_duration_seconds_count{method=%q,path=%q} %d\n",
			method, path, h.count.Load())
	}
	httpDurMu.Unlock()
}

func writeSplitMap(w io.Writer, mu *sync.Mutex, m map[string]*atomic.Uint64, emit func(key string, v uint64)) {
	mu.Lock()
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		emit(k, m[k].Load())
	}
	mu.Unlock()
}

// ResetTrafficForTest clears traffic counters (unit tests only).
func ResetTrafficForTest() {
	httpMu.Lock()
	httpRequests = map[string]*atomic.Uint64{}
	httpMu.Unlock()
	httpDurMu.Lock()
	httpDuration = map[string]*httpHist{}
	httpDurMu.Unlock()
	agentRunsCompleted.Store(0)
	agentRunsFailed.Store(0)
	llmTokMu.Lock()
	llmTokens = map[string]*atomic.Uint64{}
	llmTokMu.Unlock()
	chatMsgMu.Lock()
	chatMsgs = map[string]*atomic.Uint64{}
	chatMsgMu.Unlock()
	failedJobMu.Lock()
	failedJobs = map[string]*atomic.Uint64{}
	failedJobMu.Unlock()
	tikaErrors.Store(0)
	tikaDurSumNs.Store(0)
	tikaDurCount.Store(0)
	for i := range tikaDurBuckets {
		tikaDurBuckets[i].Store(0)
	}
}
