package knowledgesvc

import (
	"context"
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

// ResolveMode resolves a knowledge collection's effective extraction mode
// honouring the inherit -> app_settings.extraction_mode fallback. The
// returned Mode is always one of ModeTika / ModeInternal — never inherit.
func ResolveMode(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) (extraction.Mode, error) {
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		return "", fmt.Errorf("resolve mode: get knowledge: %w", err)
	}
	mode := strings.TrimSpace(k.ExtractionMode)
	switch mode {
	case string(extraction.ModeTika), string(extraction.ModeInternal):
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
		return extraction.Mode(m), nil
	default:
		// Unknown values (shouldn't survive the CHECK constraint) fall
		// back to Tika rather than failing the ingest path.
		return extraction.ModeTika, nil
	}
}

// EnsureModeAvailable probes the active backend. For tika it does a short
// HTTP HEAD/GET against TIKA_BASE_URL (2s timeout) cached for 30s. For
// internal the check is a no-op (always available in Fase 1; the lack of
// a catch-all is reported per-MIME by the registry).
func EnsureModeAvailable(ctx context.Context, mode extraction.Mode) error {
	switch mode {
	case extraction.ModeTika:
		return ensureTikaReachable(ctx)
	case extraction.ModeInternal:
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
// Exposed for tests; production code has no need to call this.
func InvalidateTikaProbe() {
	tikaProbeMu.Lock()
	defer tikaProbeMu.Unlock()
	tikaProbeAt = time.Time{}
	tikaProbeCache = false
}