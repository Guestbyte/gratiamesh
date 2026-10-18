package autoscaling

import (
	"math"
	"sort"
	"sync"
	"time"
)

// DefaultHTTPLoad is the process-wide sampler used by API middleware.
var DefaultHTTPLoad = NewHTTPLoad(2 * time.Minute)

// httpSample is one observed request.
type httpSample struct {
	at        time.Time
	latencyMs float64
	status    int
}

// HTTPLoad is a thread-safe sliding-window HTTP load sampler.
type HTTPLoad struct {
	mu      sync.Mutex
	window  time.Duration
	samples []httpSample
}

// NewHTTPLoad retains samples for the given retention window.
func NewHTTPLoad(retain time.Duration) *HTTPLoad {
	if retain <= 0 {
		retain = 2 * time.Minute
	}
	return &HTTPLoad{window: retain, samples: make([]httpSample, 0, 256)}
}

// Observe records one finished request.
func (h *HTTPLoad) Observe(status int, latency time.Duration) {
	if h == nil {
		return
	}
	now := time.Now()
	ms := float64(latency) / float64(time.Millisecond)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.samples = append(h.samples, httpSample{at: now, latencyMs: ms, status: status})
	h.trimLocked(now)
}

func (h *HTTPLoad) trimLocked(now time.Time) {
	cut := now.Add(-h.window)
	i := 0
	for i < len(h.samples) && h.samples[i].at.Before(cut) {
		i++
	}
	if i > 0 {
		h.samples = append([]httpSample(nil), h.samples[i:]...)
	}
	// Cap memory under extreme load.
	const maxSamples = 20000
	if len(h.samples) > maxSamples {
		h.samples = append([]httpSample(nil), h.samples[len(h.samples)-maxSamples:]...)
	}
}

// APILoadSnapshot is the JSON flushed to autoscaling_live_signals.
type APILoadSnapshot struct {
	WindowSec    int     `json:"window_sec"`
	Requests     int64   `json:"requests"`
	RPS          float64 `json:"rps"`
	P95LatencyMs float64 `json:"p95_latency_ms"`
	Rate5xx      float64 `json:"rate_5xx"`
	Rate429      float64 `json:"rate_429"`
	InFlightHint int64   `json:"in_flight_hint,omitempty"`
	SampledAt    string  `json:"sampled_at"`
}

// Snapshot aggregates samples in the last windowSec seconds.
func (h *HTTPLoad) Snapshot(windowSec int) APILoadSnapshot {
	out := APILoadSnapshot{WindowSec: windowSec, SampledAt: time.Now().UTC().Format(time.RFC3339)}
	if h == nil {
		return out
	}
	if windowSec <= 0 {
		windowSec = 60
		out.WindowSec = windowSec
	}
	now := time.Now()
	cut := now.Add(-time.Duration(windowSec) * time.Second)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.trimLocked(now)

	var latencies []float64
	var n5xx, n429 int64
	for _, s := range h.samples {
		if s.at.Before(cut) {
			continue
		}
		out.Requests++
		latencies = append(latencies, s.latencyMs)
		if s.status >= 500 {
			n5xx++
		}
		if s.status == 429 {
			n429++
		}
	}
	if out.Requests > 0 {
		out.RPS = float64(out.Requests) / float64(windowSec)
		out.Rate5xx = float64(n5xx) / float64(out.Requests)
		out.Rate429 = float64(n429) / float64(out.Requests)
		out.P95LatencyMs = percentile(latencies, 0.95)
	}
	return out
}

func percentile(vals []float64, p float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := append([]float64(nil), vals...)
	sort.Float64s(cp)
	if p <= 0 {
		return cp[0]
	}
	if p >= 1 {
		return cp[len(cp)-1]
	}
	idx := int(math.Ceil(p*float64(len(cp)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(cp) {
		idx = len(cp) - 1
	}
	return cp[idx]
}
