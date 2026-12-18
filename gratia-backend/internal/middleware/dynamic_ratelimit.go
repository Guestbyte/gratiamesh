package middleware

import (
	"context"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/metrics"
)

// bypassPaths are never rate-limited (health, docs, static assets).
var bypassPaths = []string{
	"/health",
	"/livez",
	"/ready",
	"/docs",
	"/openapi.json",
	"/_astro",
}

// dynamicRateConfig holds the in-memory snapshot of rate-limit settings.
type dynamicRateConfig struct {
	enabled       bool
	perMinute     int
	authPerMinute int
}

// DynamicRateLimiter reads gratia.app_settings and reloads the underlying
// sliding-window limiters whenever the DB config changes.
// Anonymous callers are keyed by client IP and path. A valid JWT, cookie, or
// API key is keyed by user id and uses a higher ceiling so Console polling
// is not cut off at the anonymous allowance.
type DynamicRateLimiter struct {
	anon     *RateLimiter
	authLim  *RateLimiter
	cfg      dynamicRateConfig
	mu       sync.RWMutex
	lastLoad time.Time
	resolve  func(*http.Request) (string, bool)
}

// NewDynamicRateLimiter seeds the limiter from DB app_settings.
// Falls back to enabled=true / perMinute=250 if DB is unreachable.
func NewDynamicRateLimiter(ctx context.Context) *DynamicRateLimiter {
	cfg := loadRateConfig(ctx)
	return &DynamicRateLimiter{
		anon:     NewRateLimiter(cfg.perMinute, time.Minute),
		authLim:  NewRateLimiter(cfg.authPerMinute, time.Minute),
		cfg:      cfg,
		lastLoad: time.Now(),
		resolve:  resolveAuthUserID,
	}
}

// StartReload refreshes the config from DB every interval in a background
// goroutine. Call once during server boot; cancel ctx to stop.
func (d *DynamicRateLimiter) StartReload(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	go func() {
		for {
			select {
			case <-ticker.C:
				cfg := loadRateConfig(ctx)
				d.mu.Lock()
				changed := d.cfg.enabled != cfg.enabled || d.cfg.perMinute != cfg.perMinute || d.cfg.authPerMinute != cfg.authPerMinute
				if changed {
					d.anon = NewRateLimiter(cfg.perMinute, time.Minute)
					d.authLim = NewRateLimiter(cfg.authPerMinute, time.Minute)
					d.cfg = cfg
				}
				d.lastLoad = time.Now()
				d.mu.Unlock()
			case <-ctx.Done():
				ticker.Stop()
				return
			}
		}
	}()
}

func loadRateConfig(ctx context.Context) dynamicRateConfig {
	fallback := rateConfig(true, 250)
	if db.Pool == nil {
		return fallback
	}
	row, err := db.New(db.Pool).GetAppSettings(ctx)
	if err != nil {
		return fallback
	}
	perMin := int(row.RateLimitPerMinute)
	if perMin <= 0 {
		perMin = 250
	}
	cfg := rateConfig(row.RateLimitEnabled, perMin)
	if rateLimitDisabledByEnv() {
		cfg.enabled = false
	}
	return cfg
}

func rateConfig(enabled bool, perMinute int) dynamicRateConfig {
	return dynamicRateConfig{
		enabled:       enabled,
		perMinute:     perMinute,
		authPerMinute: authenticatedPerMinute(perMinute),
	}
}

// authenticatedPerMinute is the per-user ceiling. It stays at least the
// anonymous allowance and at least 1000/min so Console polling (eval every
// few seconds, plus the rest of the admin UI) is not limited by the
// anonymous default of 250. ponytail: derived ceiling, no second settings column.
func authenticatedPerMinute(anon int) int {
	n := anon * 4
	if n < 1000 {
		n = 1000
	}
	if n < anon {
		n = anon
	}
	return n
}

// rateLimitDisabledByEnv disables HTTP rate limiting when GRATIA_RATE_LIMIT_ENABLED=false|0|off.
func rateLimitDisabledByEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("GRATIA_RATE_LIMIT_ENABLED"))) {
	case "0", "false", "no", "off":
		return true
	default:
		return false
	}
}

// Middleware is the chi-compatible handler that enforces (or skips) rate limits.
func (d *DynamicRateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, prefix := range bypassPaths {
			if strings.HasPrefix(r.URL.Path, prefix) {
				next.ServeHTTP(w, r)
				return
			}
		}

		d.mu.RLock()
		enabled := d.cfg.enabled
		anon := d.anon
		authLim := d.authLim
		resolve := d.resolve
		d.mu.RUnlock()

		if !enabled {
			next.ServeHTTP(w, r)
			return
		}

		limiter := anon
		key := anon.key(r)
		bucket := "anon"
		if resolve != nil {
			if uid, ok := resolve(r); ok {
				limiter = authLim
				key = "user:" + uid
				bucket = "auth"
			}
		}

		if !limiter.allow(key, time.Now()) {
			metrics.IncHTTPRateLimited(bucket)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limit exceeded"}`))
			return
		}

		next.ServeHTTP(w, r)
	})
}

// CurrentConfig returns the live config for observability.
func (d *DynamicRateLimiter) CurrentConfig() (enabled bool, perMinute int) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.cfg.enabled, d.cfg.perMinute
}

// LastLoad returns when the DB config was last refreshed.
func (d *DynamicRateLimiter) LastLoad() time.Time {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.lastLoad
}

func resolveAuthUserID(r *http.Request) (string, bool) {
	if db.Pool == nil {
		return "", false
	}
	token := extractBearerOrCookie(r)
	if token == "" {
		return "", false
	}
	tokenSvc, err := auth.NewTokenService(os.Getenv("JWT_SECRET"))
	if err != nil {
		return "", false
	}
	id, err := auth.ResolveBearer(r.Context(), db.New(db.Pool), tokenSvc, token)
	if err != nil {
		return "", false
	}
	return id.String(), true
}

// validAuthTokenPresent reports whether the request carries a credential that
// ResolveBearer accepts. Invalid Bearer tokens do not count.
func validAuthTokenPresent(r *http.Request) bool {
	_, ok := resolveAuthUserID(r)
	return ok
}

func extractBearerOrCookie(r *http.Request) string {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	if c, err := r.Cookie("gratia_access_token"); err == nil {
		return strings.TrimSpace(c.Value)
	}
	return ""
}
