package extraction

import (
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// OCR skip / budget reasons surfaced as warnings and Prometheus labels.
const (
	OCRSkipDisabled   = "disabled"
	OCRSkipGlob       = "skip_glob"
	OCRSkipDayBudget  = "day_budget"
	OCRSkipSyncBudget = "sync_budget"
	OCRSkipJobFlag    = "job_skip"
	OCRStatusOK       = "ok"
	OCRStatusError    = "error"
)

const (
	// Sync cap still protects one runaway SharePoint sync; day default is
	// unlimited (0) — FinOps belongs on the vision LLM quota, not a hidden 500/day.
	defaultOCRMaxImagesPerSync = 50
	defaultOCRMaxImagesPerDay  = 0
)

// PathMatchesSkipGlob reports whether path matches any shell-style pattern in globs.
func PathMatchesSkipGlob(path string, globs []string) bool {
	path = strings.TrimSpace(path)
	if path == "" || len(globs) == 0 {
		return false
	}
	norm := filepath.ToSlash(path)
	base := filepath.Base(norm)
	for _, g := range globs {
		g = strings.TrimSpace(g)
		if g == "" {
			continue
		}
		g = filepath.ToSlash(g)
		if ok, _ := filepath.Match(g, norm); ok {
			return true
		}
		if ok, _ := filepath.Match(g, base); ok {
			return true
		}
		if strings.HasPrefix(g, "**/") && strings.HasSuffix(g, "/**") {
			mid := strings.TrimSuffix(strings.TrimPrefix(g, "**/"), "/**")
			if mid != "" && strings.Contains(norm, "/"+mid+"/") {
				return true
			}
		}
	}
	return false
}

type dayBudget struct {
	mu   sync.Mutex
	day  string // YYYY-MM-DD UTC
	used int64
}

var globalOCRDayBudget dayBudget

// OCRDayBudgetUsed returns images counted today (UTC) in this process.
func OCRDayBudgetUsed() int64 {
	globalOCRDayBudget.mu.Lock()
	defer globalOCRDayBudget.mu.Unlock()
	globalOCRDayBudget.rollUTC()
	return globalOCRDayBudget.used
}

func (b *dayBudget) rollUTC() {
	today := time.Now().UTC().Format("2006-01-02")
	if b.day != today {
		b.day = today
		b.used = 0
	}
}

// TryConsumeOCRDayBudget reserves n images against this process's daily cap.
// Each worker process has its own counter, so N workers allow about N times
// max_images_per_day. max<=0 means unlimited. Returns false when this
// process would pass its cap.
func TryConsumeOCRDayBudget(n, max int) bool {
	if n <= 0 {
		return true
	}
	if max <= 0 {
		globalOCRDayBudget.mu.Lock()
		globalOCRDayBudget.rollUTC()
		globalOCRDayBudget.used += int64(n)
		globalOCRDayBudget.mu.Unlock()
		return true
	}
	globalOCRDayBudget.mu.Lock()
	defer globalOCRDayBudget.mu.Unlock()
	globalOCRDayBudget.rollUTC()
	if globalOCRDayBudget.used+int64(n) > int64(max) {
		return false
	}
	globalOCRDayBudget.used += int64(n)
	return true
}

// ResetOCRDayBudgetForTest clears the in-process day counter (tests only).
func ResetOCRDayBudgetForTest() {
	globalOCRDayBudget.mu.Lock()
	defer globalOCRDayBudget.mu.Unlock()
	globalOCRDayBudget.day = ""
	globalOCRDayBudget.used = 0
}

// SyncOCRCounter tracks OCR image attempts within one sync job args struct.
type SyncOCRCounter struct {
	Enqueued int
}

// ShouldSkipOCRForSyncKey returns true when this image path should not use vision OCR
// for the remainder of the sync (budget exhausted).
func ShouldSkipOCRForSyncKey(fileName string, counter *SyncOCRCounter, cfg OCRConfig) bool {
	if counter == nil {
		return false
	}
	cfg = DefaultOCRConfig(cfg)
	if cfg.MaxImagesPerSync <= 0 {
		return false
	}
	if !LooksLikeImageFile(fileName) {
		return false
	}
	return counter.Enqueued >= cfg.MaxImagesPerSync
}

// NoteSyncOCRImage increments the sync OCR counter when enqueueing an image for OCR.
func NoteSyncOCRImage(fileName string, counter *SyncOCRCounter) {
	if counter == nil || !LooksLikeImageFile(fileName) {
		return
	}
	counter.Enqueued++
}

// LooksLikeImageFile reports common image extensions for sync OCR budgeting.
func LooksLikeImageFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif":
		return true
	default:
		return false
	}
}
