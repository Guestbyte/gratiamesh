package alerts

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"gratia/internal/db"
)

// MaybeDiscoveryFindingDataProduct fires when a data-product candidate is upserted.
func MaybeDiscoveryFindingDataProduct(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, fingerprint, findingType string) {
	if q == nil || knowledgeID == uuid.Nil || findingType != "data_product_candidate" {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleDiscoveryFindingDataProd) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/discover/knowledge?q=" + knowledgeID.String()
	dedupe := fingerprint
	if dedupe == "" {
		dedupe = knowledgeID.String() + ":" + time.Now().UTC().Format("20060102")
	}
	svc.Fire(ctx, FireInput{
		Kind:         KindDiscoveryFindingDataProd,
		Severity:     SeverityInfo,
		ResourceType: "knowledge",
		ResourceID:   knowledgeID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s", KindDiscoveryFindingDataProd, dedupe),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"knowledge_id": knowledgeID.String(),
			"fingerprint":  fingerprint,
			"finding_type": findingType,
			"link":         link,
		},
		Subject: "[GratiaMesh] Data product candidate: " + knowledgeID.String(),
		Body:    "Discovery found a data product candidate.\nCollection: " + knowledgeID.String() + "\nFingerprint: " + fingerprint + "\n\nOpen: " + link + "\n",
	})
}

// MaybeAutoscalingScaled fires when replicas actually change (skips dry-run).
func MaybeAutoscalingScaled(ctx context.Context, q *db.Queries, eventID int64, targetType, targetName string, previous, desired int32, reason string) {
	if q == nil || eventID == 0 || previous == desired {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleAutoscalingScaled) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/operate/autoscaling"
	window := time.Now().UTC().Format("2006010215")
	svc.Fire(ctx, FireInput{
		Kind:         KindAutoscalingScaled,
		Severity:     SeverityInfo,
		ResourceType: "autoscaling",
		ResourceID:   fmt.Sprintf("%s:%s", targetType, targetName),
		DedupeKey:    fmt.Sprintf("%s:%s:%s:%s", KindAutoscalingScaled, targetType, targetName, window),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"event_id":    eventID,
			"target_type": targetType,
			"target_name": targetName,
			"previous":    previous,
			"desired":     desired,
			"reason":      reason,
			"link":        link,
		},
		Subject: fmt.Sprintf("[GratiaMesh] Autoscaled %s/%s %d→%d", targetType, targetName, previous, desired),
		Body: fmt.Sprintf("Autoscaler changed replicas.\nTarget: %s/%s\n%s → %d\nReason: %s\n\nOpen: %s\n",
			targetType, targetName, fmt.Sprintf("%d", previous), desired, reason, link),
	})
}

// MaybeDLQSpike records a DLQ counter and fires a digest when the window threshold is crossed.
func MaybeDLQSpike(ctx context.Context, q *db.Queries, jobKind string) {
	if q == nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleDLQSpike) {
		return
	}
	svc := Service{Q: q}
	svc.recordCounter(ctx, KindDLQFailed, "platform", "dlq", map[string]any{
		"job_kind": jobKind,
	})
	windowMin, threshold := RuleParams(raw, RuleDLQSpike)
	dur := WindowDuration(windowMin)
	since := time.Now().UTC().Add(-dur)
	n, err := svc.countKindSince(ctx, KindDLQFailed, since)
	if err != nil || n < int64(threshold) {
		return
	}
	window := time.Now().UTC().Format("2006010215")
	link := PublicBaseURL() + "/admin/operate/jobs?status=failed"
	svc.Fire(ctx, FireInput{
		Kind:         KindDLQSpike,
		Severity:     SeverityWarning,
		ResourceType: "platform",
		ResourceID:   "dlq",
		DedupeKey:    fmt.Sprintf("%s:%s", KindDLQSpike, window),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"failures":   n,
			"window_min": windowMin,
			"threshold":  threshold,
			"last_kind":  jobKind,
			"link":       link,
		},
		Subject: fmt.Sprintf("[GratiaMesh] DLQ spike: %d failures in %d min", n, windowMin),
		Body: fmt.Sprintf("%d jobs exhausted into the DLQ in the last %d minutes (threshold %d).\nLast kind: %s\n\nOpen: %s\n",
			n, windowMin, threshold, jobKind, link),
	})
}

// MaybeJobsReaperReclaimed fires when a reaper batch reclaims enough stale jobs.
func MaybeJobsReaperReclaimed(ctx context.Context, q *db.Queries, reclaimed int64, source string) {
	if q == nil || reclaimed <= 0 {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleJobsReaperReclaimed) {
		return
	}
	_, threshold := RuleParams(raw, RuleJobsReaperReclaimed)
	if threshold < 1 {
		threshold = 3
	}
	if reclaimed < int64(threshold) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/operate/jobs"
	window := time.Now().UTC().Format("2006010215")
	svc.Fire(ctx, FireInput{
		Kind:         KindJobsReaperReclaimed,
		Severity:     SeverityWarning,
		ResourceType: "platform",
		ResourceID:   "jobs",
		DedupeKey:    fmt.Sprintf("%s:%s", KindJobsReaperReclaimed, window),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"reclaimed": reclaimed,
			"threshold": threshold,
			"source":    source,
			"link":      link,
		},
		Subject: fmt.Sprintf("[GratiaMesh] Job reaper reclaimed %d stale jobs", reclaimed),
		Body: fmt.Sprintf("The job reaper reclaimed %d stale/orphaned running jobs (threshold %d).\nSource: %s\n\nOpen: %s\n",
			reclaimed, threshold, source, link),
	})
}

// MaybeMCPInvokeError records an MCP invoke failure and fires a burst digest.
func MaybeMCPInvokeError(ctx context.Context, q *db.Queries, serverName, toolName, errCode string) {
	if q == nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleMCPInvokeErrorBurst) {
		return
	}
	svc := Service{Q: q}
	svc.recordCounter(ctx, KindMCPInvokeError, "mcp", serverName, map[string]any{
		"server":     serverName,
		"tool":       toolName,
		"error_code": errCode,
	})
	windowMin, threshold := RuleParams(raw, RuleMCPInvokeErrorBurst)
	dur := WindowDuration(windowMin)
	since := time.Now().UTC().Add(-dur)
	n, err := svc.countKindSince(ctx, KindMCPInvokeError, since)
	if err != nil || n < int64(threshold) {
		return
	}
	window := time.Now().UTC().Format("2006010215")
	link := PublicBaseURL() + "/admin/operate/alerts"
	svc.Fire(ctx, FireInput{
		Kind:         KindMCPInvokeErrorBurst,
		Severity:     SeverityWarning,
		ResourceType: "platform",
		ResourceID:   "mcp",
		DedupeKey:    fmt.Sprintf("%s:%s", KindMCPInvokeErrorBurst, window),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"errors":      n,
			"window_min":  windowMin,
			"threshold":   threshold,
			"last_server": serverName,
			"last_tool":   toolName,
			"last_code":   errCode,
			"link":        link,
		},
		Subject: fmt.Sprintf("[GratiaMesh] %d MCP invoke errors in %d min", n, windowMin),
		Body: fmt.Sprintf("%d MCP tool invoke errors in the last %d minutes (threshold %d).\nLast: %s/%s (%s)\n\nOpen: %s\n",
			n, windowMin, threshold, serverName, toolName, errCode, link),
	})
}
