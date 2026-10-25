package alerts

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/eval"
)

// MaybeEvalRunAlert fires A-EVAL alerts after a completed eval run (never fails the run).
func MaybeEvalRunAlert(ctx context.Context, q *db.Queries, suite db.GratiaEvalSuite, run db.GratiaEvalRun, triggeredBy string) {
	if q == nil {
		return
	}
	notify := ParseNotifySpec(suite.Notify)
	if !notify.Enabled {
		return
	}
	if notify.ScheduleOnly && !strings.EqualFold(strings.TrimSpace(triggeredBy), "schedule") {
		return
	}

	warn := eval.SoftGateFromRun(suite.Name, suite.Thresholds, run.Summary, run.Comparison, suite.ID.String(), run.ID.String())
	if warn == nil {
		return
	}

	kinds := []string{}
	if notify.OnThreshold && warn.PassRateMin > 0 && warn.PassRate < warn.PassRateMin {
		kinds = append(kinds, KindEvalThresholdFailed)
	}
	if notify.OnRegression && warn.Regression {
		kinds = append(kinds, KindEvalRegression)
	}
	if len(kinds) == 0 {
		return
	}

	base := PublicBaseURL()
	link := fmt.Sprintf("%s/admin/operate/eval-runs?run_id=%s", base, run.ID.String())
	passRate := warn.PassRate
	delta := ""
	if len(run.Comparison) > 0 {
		var comp map[string]any
		if json.Unmarshal(run.Comparison, &comp) == nil {
			if d, ok := comp["delta_pp"].(float64); ok {
				delta = fmt.Sprintf("%.1f pp", d)
			}
		}
	}

	svc := Service{Q: q}
	rcpt := RecipientsFromNotify(notify)
	for _, kind := range kinds {
		subj := fmt.Sprintf("[GratiaMesh] Eval %s: %s", suite.Name, kind)
		body := fmt.Sprintf(
			"Suite: %s\nRun: %s\nKind: %s\nPass rate: %.3f (min %.3f)\nRegression: %v\nDelta: %s\n\nOpen: %s\n",
			suite.Name, run.ID.String(), kind, passRate, warn.PassRateMin, warn.Regression, delta, link,
		)
		svc.Fire(ctx, FireInput{
			Kind:         kind,
			Severity:     SeverityWarning,
			ResourceType: "eval_run",
			ResourceID:   run.ID.String(),
			DedupeKey:    fmt.Sprintf("%s:%s", kind, run.ID.String()),
			Recipients:   rcpt,
			Payload: map[string]any{
				"suite_id":      suite.ID.String(),
				"suite_name":    suite.Name,
				"run_id":        run.ID.String(),
				"pass_rate":     passRate,
				"pass_rate_min": warn.PassRateMin,
				"regression":    warn.Regression,
				"link":          link,
				"triggered_by":  triggeredBy,
			},
			Subject: subj,
			Body:    body,
		})
	}
}
