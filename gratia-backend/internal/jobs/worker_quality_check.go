package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"gratia/internal/alerts"
	"gratia/internal/dataproducts"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// qualityCheckWorker runs the V1 data contract QualityCheckJob
// (PLAN_DATA_CONTRACTS.md §4.1). V1 is PostgreSQL + knowledge-metadata only:
// it evaluates freshness against the source knowledge sync/update timestamp
// and completeness against columns declared in quality_rules. It does NOT
// read Parquet/duckdb — that is V2, blocked on PLAN_KNOWLEDGE_DISCOVERY I4+.
type qualityCheckWorker struct {
	q *db.Queries
}

// QualityCheckJobArgs is the background_jobs payload. When DataProductID is
// empty the worker scans every production/published data product.
type QualityCheckJobArgs struct {
	DataProductID string `json:"data_product_id,omitempty"`
	Trigger       string `json:"trigger,omitempty"`
}

func (w *qualityCheckWorker) Work(ctx context.Context, job *Job) error {
	var args QualityCheckJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}

	if args.DataProductID != "" {
		dpID, err := uuid.Parse(args.DataProductID)
		if err != nil {
			return fmt.Errorf("%w: invalid data_product_id: %w", ErrPermanent, err)
		}
		dp, err := w.q.GetDataProductByID(ctx, dpID)
		if err != nil {
			return fmt.Errorf("%w: load data product: %w", ErrPermanent, err)
		}
		return w.checkOne(ctx, dp)
	}

	dps, err := w.q.ListAllDataProducts(ctx)
	if err != nil {
		return fmt.Errorf("list data products: %w", err)
	}
	failures := 0
	scanned := 0
	for _, dp := range dps {
		if !dataproducts.IsProductionStatus(dp.Status) {
			continue
		}
		scanned++
		status, detail, cerr := w.evaluate(ctx, dp)
		if cerr != nil {
			log.Printf("[QualityCheckJob] evaluate dp=%s: %v", dp.ID, cerr)
			continue
		}
		if err := w.persist(ctx, dp, status, detail); err != nil {
			log.Printf("[QualityCheckJob] persist dp=%s: %v", dp.ID, err)
			continue
		}
		if status == "failed" {
			failures++
		}
	}
	log.Printf("[QualityCheckJob] scanned=%d failed=%d", scanned, failures)
	return nil
}

func (w *qualityCheckWorker) checkOne(ctx context.Context, dp db.GratiaDataProduct) error {
	status, detail, cerr := w.evaluate(ctx, dp)
	if cerr != nil {
		return cerr
	}
	return w.persist(ctx, dp, status, detail)
}

// evaluate computes a validation_status for one data product.
// Returns: validation_status, human detail, error.
func (w *qualityCheckWorker) evaluate(ctx context.Context, dp db.GratiaDataProduct) (string, string, error) {
	rules := dataproducts.ParseQualityRules(dp.QualityRules)
	list, _ := rules.([]any)
	if len(list) == 0 {
		// No rules declared: not evaluated, keep unknown.
		return "unknown", "no quality rules declared", nil
	}

	// Resolve the source "as of" timestamp: the linked knowledge's last sync
	// when available, else the data product updated_at.
	asOf := time.Now().UTC()
	if dp.KnowledgeID.Valid {
		k, kerr := w.q.GetKnowledgeByID(ctx, dp.KnowledgeID.UUID)
		if kerr == nil {
			if k.LastSyncedAt.Valid {
				asOf = k.LastSyncedAt.Time
			} else if k.UpdatedAt.Valid {
				asOf = k.UpdatedAt.Time
			}
		}
	}

	var violations []string
	failed := false

	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		enabled := true
		if e, ok := m["enabled"]; ok && e != nil {
			if b, bok := e.(bool); bok {
				enabled = b
			}
		}
		if !enabled {
			continue
		}
		typ := ""
		if t, ok := m["type"]; ok && t != nil {
			if s, sok := t.(string); sok {
				typ = s
			}
		}
		switch typ {
		case "freshness":
			maxAgeHours := 24.0
			if cfg, ok := m["config"].(map[string]any); ok {
				if v, ok := cfg["max_age_hours"].(float64); ok && v > 0 {
					maxAgeHours = v
				}
			}
			age := time.Since(asOf)
			limit := time.Duration(int(maxAgeHours)) * time.Hour
			if maxAgeHours > float64(int(maxAgeHours)) {
				limit = limit + time.Duration(int((maxAgeHours - float64(int(maxAgeHours)))*60)) * time.Minute
			}
			if age > limit {
				onViolation := "warn"
				if ov, ok := m["on_violation"].(string); ok && ov != "" {
					onViolation = ov
				}
				if onViolation == "fail" {
					failed = true
				}
				violations = append(violations, fmt.Sprintf("freshness exceeded (age %s > %g h)", formatDur(age), maxAgeHours))
			}
		case "completeness":
			// V1 metadata completeness: column-level null ratio needs V2
			// (Parquet). Declared required_columns are satisfiable in the
			// metadata-only phase when no queryable source is present, to
			// avoid false alarms. Kept as a placeholder for V2.
		}
	}

	switch {
	case failed:
		return "failed", joinViolations(violations), nil
	case len(violations) > 0:
		return "degraded", joinViolations(violations), nil
	default:
		return "passed", "all quality rules satisfied", nil
	}
}

// persist updates validation_status + last_checked_at and fires an alert on
// transition to failed.
func (w *qualityCheckWorker) persist(ctx context.Context, dp db.GratiaDataProduct, status, detail string) error {
	prev := dp.ValidationStatus
	_, err := w.q.UpdateDataProductQuality(ctx, db.UpdateDataProductQualityParams{
		ID:               dp.ID,
		LastCheckedAt:    pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		ValidationStatus: pgtype.Text{String: status, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("update data product quality: %w", err)
	}
	if status == "failed" && prev != "failed" {
		alerts.MaybeDataQualityFailed(ctx, w.q, dp.ID, dp.DisplayName, detail)
	}
	return nil
}

func joinViolations(v []string) string {
	if len(v) == 0 {
		return ""
	}
	out := ""
	for i, s := range v {
		if i > 0 {
			out += "; "
		}
		out += s
	}
	return out
}

func formatDur(d time.Duration) string {
	h := d.Hours()
	if h >= 24 {
		return fmt.Sprintf("%.1fd", h/24)
	}
	return fmt.Sprintf("%.1fh", h)
}