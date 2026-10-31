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
	enabled   bool
	perMinute int
}

// DynamicRateLimiter reads gratia.app_settings and reloads the underlying
// token-bucket limiter whenever the DB config changes.
// It skips rate-limiting for health/docs paths and valid authenticated requests.
type DynamicRateLimiter struct {
	inner    *RateLimiter
	cfg      dynamicRateConfig
	mu       sync.RWMutex
	lastLoad time.Time
}

// NewDynamicRateLimiter seeds the limiter from DB app_settings.
// Falls back to enabled=true / perMinute=250 if DB is unreachable.
func NewDynamicRateLimiter(ctx context.Context) *DynamicRateLimiter {
	cfg := loadRateConfig(ctx)
	return &DynamicRateLimiter{
		inner:    NewRateLimiter(cfg.perMinute, time.Minute),
		cfg:      cfg,
		lastLoad: time.Now(),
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
				changed := d.cfg.enabled != cfg.enabled || d.cfg.perMinute != cfg.perMinute
				if changed {
					d.inner = NewRateLimiter(cfg.perMinute, time.Minute)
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
	fallback := dynamicRateConfig{enabled: true, perMinute: 250}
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
	cfg := dynamicRateConfig{
		enabled:   row.RateLimitEnabled,
		perMinute: perMin,
	}
	if rateLimitDisabledByEnv() {
		cfg.enabled = false
	}
	return cfg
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
		// 1. Bypass health / docs / static assets.
		for _, prefix := range bypassPaths {
			if strings.HasPrefix(r.URL.Path, prefix) {
				next.ServeHTTP(w, r)
				return
			}
		}

		// 2. Bypass only valid authenticated requests.
		if validAuthTokenPresent(r) {
			next.ServeHTTP(w, r)
			return
		}

		// 3. If disabled, passthrough.
		d.mu.RLock()
		enabled := d.cfg.enabled
		limiter := d.inner
		d.mu.RUnlock()

		if !enabled {
			next.ServeHTTP(w, r)
			return
		}

		// 4. Enforce with Retry-After header on 429.
		key := limiter.key(r)
		now := time.Now()

		if !limiter.allow(key, now) {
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

func validAuthTokenPresent(r *http.Request) bool {
	if db.Pool == nil {
		return false
	}
	token := extractBearerOrCookie(r)
	if token == "" {
		return false
	}
	tokenSvc, err := auth.NewTokenService(os.Getenv("JWT_SECRET"))
	if err != nil {
		return false
	}
	queries := db.New(db.Pool)
	_, err = auth.ResolveBearer(r.Context(), queries, tokenSvc, token)
	return err == nil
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
