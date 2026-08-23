package knowledgesvc

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"gratia/internal/db"
	"gratia/internal/extraction"

	"github.com/google/uuid"
)

// ErrModeUnavailable is returned by EnsureModeAvailable when the active
// mode cannot run (e.g. Tika sidecar unreachable).
var ErrModeUnavailable = fmt.Errorf("extraction mode unavailable")

// ErrDocumentSkipped means the document was intentionally omitted (status=skipped).
// Ingest must not treat this as a pipeline error / DLQ failure.
var ErrDocumentSkipped = errors.New("document skipped")

// TikaState classifies the Tika sidecar for mode=auto triage (§3.1).
type TikaState string

const (
	TikaOK       TikaState = "ok"
	TikaDisabled TikaState = "disabled" // intentional off (no URL)
	TikaDown     TikaState = "down"     // configured but unreachable
)

// ResolveMode resolves a knowledge collection's effective extraction mode
// honouring inherit → app_settings. Returns tika | internal | auto (never inherit).
func ResolveMode(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) (extraction.Mode, error) {
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		return "", fmt.Errorf("resolve mode: get knowledge: %w", err)
	}
	mode := strings.TrimSpace(k.ExtractionMode)
	switch mode {
	case string(extraction.ModeTika), string(extraction.ModeInternal), string(extraction.ModeAuto):
		return extraction.Mode(mode), nil
	case string(extraction.ModeInherit), "":
		settings, err := q.GetAppSettings(ctx)
		if err != nil {
			return "", fmt.Errorf("resolve mode: get settings: %w", err)
		}
		m := strings.TrimSpace(settings.ExtractionMode)
		if m == "" {
			return extraction.ModeTika, nil
		}
		switch m {
		case string(extraction.ModeTika), string(extraction.ModeInternal), string(extraction.ModeAuto):
			return extraction.Mode(m), nil
		default:
			return extraction.ModeTika, nil
		}
	default:
		return extraction.ModeTika, nil
	}
}

// ProbeTikaState returns ok | disabled | down (cached 30s for reachability).
func ProbeTikaState(ctx context.Context) TikaState {
	base := strings.TrimSpace(os.Getenv("TIKA_BASE_URL"))
	if base == "" {
		return TikaDisabled
	}
	if err := ensureTikaReachable(ctx); err != nil {
		return TikaDown
	}
	return TikaOK
}

// AutoRouteDecision is the outcome of mode=auto triage before extraction.
type AutoRouteDecision struct {
	Routed     extraction.Mode
	SkipReason string // non-empty → ErrDocumentSkipped
	TikaDown   bool   // → ErrModeUnavailable + knowledge degraded
}

// DecideAutoRoute chooses internal vs Tika (or skip) for one document under mode=auto.
func DecideAutoRoute(ct, fileName string, reg extraction.Registry, state TikaState) AutoRouteDecision {
	switch state {
	case TikaDown:
		return AutoRouteDecision{TikaDown: true}
	case TikaDisabled:
		if !extraction.InternalCapable(ct, fileName, reg) {
			return AutoRouteDecision{SkipReason: extraction.SkipReasonTikaDisabledUnsupportedMIME}
		}
		return AutoRouteDecision{Routed: extraction.ModeInternal}
	default:
		return AutoRouteDecision{Routed: extraction.RouteAuto(ct, fileName, reg)}
	}
}

// EnsureModeAvailable probes the active backend. For tika it does a short
// HTTP GET against TIKA_BASE_URL (2s timeout) cached for 30s. For internal
// and auto the check is a no-op (auto probes per document in extractText).
func EnsureModeAvailable(ctx context.Context, mode extraction.Mode) error {
	switch mode {
	case extraction.ModeTika:
		return ensureTikaReachable(ctx)
	case extraction.ModeInternal, extraction.ModeAuto:
		return nil
	default:
		return fmt.Errorf("%w: unknown mode %q", ErrModeUnavailable, mode)
	}
}

var (
	tikaProbeCache   bool
	tikaProbeAt      time.Time
	tikaProbeMu      sync.Mutex
	tikaProbeTTL     = 30 * time.Second
	tikaProbeTimeout = 2 * time.Second
)

func ensureTikaReachable(ctx context.Context) error {
	tikaProbeMu.Lock()
	defer tikaProbeMu.Unlock()
	if time.Since(tikaProbeAt) < tikaProbeTTL && tikaProbeAt.IsZero() == false {
		if tikaProbeCache {
			return nil
		}
		return fmt.Errorf("%w: tika", ErrModeUnavailable)
	}
	base := strings.TrimSpace(os.Getenv("TIKA_BASE_URL"))
	if base == "" {
		tikaProbeCache = false
		tikaProbeAt = time.Now()
		return fmt.Errorf("%w: TIKA_BASE_URL unset (tika sidecar disabled or not configured)", ErrModeUnavailable)
	}
	if _, err := url.Parse(base); err != nil {
		return fmt.Errorf("%w: invalid TIKA_BASE_URL", ErrModeUnavailable)
	}
	probeCtx, cancel := context.WithTimeout(ctx, tikaProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, strings.TrimRight(base, "/")+"/version", nil)
	if err != nil {
		return fmt.Errorf("%w: build request: %v", ErrModeUnavailable, err)
	}
	client := &http.Client{Timeout: tikaProbeTimeout}
	resp, err := client.Do(req)
	if err != nil {
		tikaProbeCache = false
		tikaProbeAt = time.Now()
		return fmt.Errorf("%w: %v", ErrModeUnavailable, err)
	}
	defer resp.Body.Close()
	tikaProbeCache = resp.StatusCode < 500
	tikaProbeAt = time.Now()
	if !tikaProbeCache {
		return fmt.Errorf("%w: tika responded %s", ErrModeUnavailable, resp.Status)
	}
	return nil
}

// InvalidateTikaProbe forces the next EnsureModeAvailable call to re-probe.
func InvalidateTikaProbe() {
	tikaProbeMu.Lock()
	defer tikaProbeMu.Unlock()
	tikaProbeAt = time.Time{}
	tikaProbeCache = false
}
