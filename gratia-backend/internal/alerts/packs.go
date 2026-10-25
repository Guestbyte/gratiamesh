package alerts

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"gratia/internal/db"
)

// Pack thresholds (PLAN_ALERTS §6). Conservative defaults; no settings knob yet.
const (
	// LoginFailedWindow is the sliding window for counting login failures.
	LoginFailedWindow = 10 * time.Minute
	// LoginFailedBurstThreshold is the number of failures in the window that
	// triggers `auth.login.failed_burst` (no 1 mail per attempt).
	LoginFailedBurstThreshold = 5

	// RbacDeniedWindow counts denials before digesting.
	RbacDeniedWindow    = 30 * time.Minute
	RbacDeniedThreshold = 10
)

// ChannelInternal marks a firing that was recorded for internal counting /
// audit but never delivered (nothing to a human).
const ChannelInternal = "internal"

// InternalFiring records a fires a non-deliverable bookkeeping firing used to
// count occurrences for burst/digest packs (login failures, RBAC denials).
// It never sends mail and never appears as a delivery attempt.
func (s Service) recordCounter(ctx context.Context, kind, resourceType, resourceID string, payload map[string]any) {
	if s.Q == nil {
		return
	}
	now := time.Now().UTC()
	_, _ = s.Q.InsertAlertFiring(ctx, db.InsertAlertFiringParams{
		Kind:         kind,
		Severity:     SeverityInfo,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		DedupeKey:    fmt.Sprintf("%s:%s:%d", kind, resourceID, now.UnixNano()),
		Status:       StatusSkipped,
		SkipReason:   "internal_counter",
		Channel:      ChannelInternal,
		Recipients:   []byte("[]"),
		Payload:      mustJSON(payload),
	})
}

// countKindSince counts firings of a kind in a window (used by burst/digest).
func (s Service) countKindSince(ctx context.Context, kind string, since time.Time) (int64, error) {
	if s.Q == nil {
		return 0, nil
	}
	return s.Q.CountAlertFiringsByKindSince(ctx, db.CountAlertFiringsByKindSinceParams{
		Kind:      kind,
		CreatedAt: pgtype.Timestamptz{Time: since, Valid: true},
	})
}

// CountLoginFailures returns the number of recorded login-failure counters in
// the sliding window.
func (s Service) CountLoginFailures(ctx context.Context, since time.Time) (int64, error) {
	return s.countKindSince(ctx, KindLoginFailed, since)
}

// CountRbacDenials returns the number of recorded RBAC-denial counters in the
// sliding window.
func (s Service) CountRbacDenials(ctx context.Context, since time.Time) (int64, error) {
	return s.countKindSince(ctx, KindRbacDenied, since)
}

// rulesRaw loads the stored alert_rules JSONB once per call (cached per
// invocation) so packs can toggle/tune without re-fetching app_settings.
func rulesRaw(ctx context.Context, q *db.Queries) []byte {
	if q == nil {
		return nil
	}
	settings, err := q.GetAppSettings(ctx)
	if err != nil {
		return nil
	}
	return settings.AlertRules
}

// enabled checks whether a fixed rule is on (default true for all rules).
func enabled(raw []byte, kind string) bool {
	return RuleEnabled(raw, kind)
}

// MaybeLoginFailed records a login-failure counter and, when the window
// threshold is crossed, fires a human `auth.login.failed_burst` digest
// (Fase 5 — Pack Security).
func MaybeLoginFailed(ctx context.Context, q *db.Queries, outcome, userID string) {
	if q == nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleLoginFailedBurst) {
		return
	}
	svc := Service{Q: q}
	svc.recordCounter(ctx, KindLoginFailed, "platform", "auth", map[string]any{
		"outcome": outcome,
		"user_id": userID,
	})
	windowMin, threshold := RuleParams(raw, RuleLoginFailedBurst)
	dur := WindowDuration(windowMin)
	since := time.Now().UTC().Add(-dur)
	n, err := svc.CountLoginFailures(ctx, since)
	if err != nil || n < int64(threshold) {
		return
	}
	// Dedupe per burst so we don't re-notify every subsequent failure.
	window := time.Now().UTC().Format("2006010215")
	svc.Fire(ctx, FireInput{
		Kind:         KindLoginFailedBurst,
		Severity:     SeverityFromString("critical"),
		ResourceType: "platform",
		ResourceID:   "auth",
		DedupeKey:    fmt.Sprintf("%s:%s", KindLoginFailedBurst, window),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"attempts":     n,
			"window_min":   windowMin,
			"threshold":    threshold,
			"last_outcome": outcome,
			"link":         PublicBaseURL() + "/admin/operate/alerts",
		},
		Subject: fmt.Sprintf("[GratiaMesh] %d failed logins in %d min", n, windowMin),
		Body: fmt.Sprintf("%d failed login attempts in the last %d minutes (threshold %d).\n\nOpen alerts: %s\n",
			n, windowMin, threshold, PublicBaseURL()+"/admin/operate/alerts"),
	})
}

// MaybeRbacDenied records a denial counter and fires a digest when the window
// threshold is crossed (Fase 5 — Pack Security).
func MaybeRbacDenied(ctx context.Context, q *db.Queries, userID, permission, path, method, tool string) {
	if q == nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleRbacDeniedDigest) {
		return
	}
	svc := Service{Q: q}
	svc.recordCounter(ctx, KindRbacDenied, "platform", "rbac", map[string]any{
		"user_id":    userID,
		"permission": permission,
		"path":       path,
		"method":     method,
		"tool":       tool,
	})
	windowMin, threshold := RuleParams(raw, RuleRbacDeniedDigest)
	dur := WindowDuration(windowMin)
	since := time.Now().UTC().Add(-dur)
	n, err := svc.CountRbacDenials(ctx, since)
	if err != nil || n < int64(threshold) {
		return
	}
	window := time.Now().UTC().Format("2006010215")
	svc.Fire(ctx, FireInput{
		Kind:         KindRbacDeniedDigest,
		Severity:     SeverityFromString("warning"),
		ResourceType: "platform",
		ResourceID:   "rbac",
		DedupeKey:    fmt.Sprintf("%s:%s", KindRbacDeniedDigest, window),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"denials":         n,
			"window_min":      windowMin,
			"threshold":       threshold,
			"last_permission": permission,
			"last_path":       path,
			"link":            PublicBaseURL() + "/admin/operate/alerts",
		},
		Subject: fmt.Sprintf("[GratiaMesh] %d RBAC denials in %d min", n, windowMin),
		Body: fmt.Sprintf("%d sensitive RBAC denials in the last %d minutes (threshold %d).\nLast: %s %s (%s)\n\nOpen: %s\n",
			n, windowMin, threshold, method, path, permission, PublicBaseURL()+"/admin/operate/alerts"),
	})
}

// MaybeKnowledgeReindexAlert fires `knowledge.reindex.failed` when an index
// run terminates in a failed state (Fase 4 — Pack Knowledge).
func MaybeKnowledgeReindexAlert(ctx context.Context, q *db.Queries, row db.GratiaKnowledgeIndexRun) {
	if q == nil || row.Status != "failed" || row.KnowledgeID == uuid.Nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleKnowledgeReindexFailed) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/discover/knowledge?q=" + row.KnowledgeID.String()
	errText := ""
	if row.ErrorText.Valid {
		errText = row.ErrorText.String
	}
	svc.Fire(ctx, FireInput{
		Kind:         KindKnowledgeReindexFailed,
		Severity:     SeverityWarning,
		ResourceType: "knowledge",
		ResourceID:   row.KnowledgeID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s", KindKnowledgeReindexFailed, row.ID.String()),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"knowledge_id": row.KnowledgeID.String(),
			"index_run_id": row.ID.String(),
			"trigger":      row.Trigger,
			"error":        errText,
			"link":         link,
		},
		Subject: "[GratiaMesh] Knowledge reindex failed: " + row.KnowledgeID.String(),
		Body: "Knowledge reindex failed.\n" +
			"Collection: " + row.KnowledgeID.String() + "\n" +
			"Index run: " + row.ID.String() + "\n" +
			"Trigger: " + row.Trigger + "\n" +
			"Error: " + errText + "\n\n" +
			"Open: " + link + "\n",
	})
}

// MaybeKnowledgeDegradedAlert fires `knowledge.degraded` when a collection
// transitions to the degraded status (dedupe active until recovery).
func MaybeKnowledgeDegradedAlert(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, status string) {
	if q == nil || status != "degraded" || knowledgeID == uuid.Nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleKnowledgeDegraded) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/discover/knowledge?q=" + knowledgeID.String()
	svc.Fire(ctx, FireInput{
		Kind:         KindKnowledgeDegraded,
		Severity:     SeverityWarning,
		ResourceType: "knowledge",
		ResourceID:   knowledgeID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s:active", KindKnowledgeDegraded, knowledgeID.String()),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"knowledge_id": knowledgeID.String(),
			"status":       status,
			"link":         link,
		},
		Subject: "[GratiaMesh] Knowledge degraded: " + knowledgeID.String(),
		Body:    "A knowledge collection is degraded.\nCollection: " + knowledgeID.String() + "\n\nOpen: " + link + "\n",
	})
}

// MaybeAPIKeyRotated fires an audit-friendly notification when a user API key
// is regenerated (Fase 5 — Pack Security).
func MaybeAPIKeyRotated(ctx context.Context, q *db.Queries, userID uuid.UUID) {
	if q == nil || userID == uuid.Nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleAPIKeyRotated) {
		return
	}
	svc := Service{Q: q}
	svc.Fire(ctx, FireInput{
		Kind:         KindAPIKeyRotated,
		Severity:     SeverityInfo,
		ResourceType: "user",
		ResourceID:   userID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s:%d", KindAPIKeyRotated, userID.String(), time.Now().UTC().Unix()),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"user_id": userID.String(),
			"link":    PublicBaseURL() + "/admin/manage/users",
		},
		Subject: "[GratiaMesh] API key rotated for " + userID.String(),
		Body:    "A user API key was regenerated.\nUser: " + userID.String() + "\n\nOpen: " + PublicBaseURL() + "/admin/manage/users\n",
	})
}

// MaybeAgentRunFailed fires `agent_run.failed` (Fase 6 — Pack Reliability).
func MaybeAgentRunFailed(ctx context.Context, q *db.Queries, runID, agentID uuid.UUID, errMsg, triggerKind string) {
	if q == nil || runID == uuid.Nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleAgentRunFailed) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/operate/jobs"
	svc.Fire(ctx, FireInput{
		Kind:         KindAgentRunFailed,
		Severity:     SeverityWarning,
		ResourceType: "agent_run",
		ResourceID:   runID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s", KindAgentRunFailed, runID.String()),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"run_id":       runID.String(),
			"agent_id":     agentID.String(),
			"error":        errMsg,
			"trigger_kind": triggerKind,
			"link":         link,
		},
		Subject: "[GratiaMesh] Agent run failed: " + runID.String(),
		Body:    "An agent run failed.\nRun: " + runID.String() + "\nAgent: " + agentID.String() + "\nError: " + errMsg + "\n\nOpen: " + link + "\n",
	})
}

// MaybeBackgroundJobFailed fires `background_job.failed` (Fase 6).
func MaybeBackgroundJobFailed(ctx context.Context, q *db.Queries, jobID int64, kind, errMsg string, attempts int) {
	if q == nil || jobID == 0 {
		return
	}
	MaybeDLQSpike(ctx, q, kind)
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleBackgroundJobFailed) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/operate/jobs?status=failed"
	svc.Fire(ctx, FireInput{
		Kind:         KindBackgroundJobFailed,
		Severity:     SeverityWarning,
		ResourceType: "background_job",
		ResourceID:   fmt.Sprintf("%d", jobID),
		DedupeKey:    fmt.Sprintf("%s:%d:%s", KindBackgroundJobFailed, jobID, kind),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"job_id":   jobID,
			"kind":     kind,
			"error":    errMsg,
			"attempts": attempts,
			"link":     link,
		},
		Subject: fmt.Sprintf("[GratiaMesh] Background job failed: %s #%d", kind, jobID),
		Body:    fmt.Sprintf("A background job was exhausted into the DLQ.\nKind: %s\nJob: %d\nError: %s\nAttempts: %d\n\nOpen: %s\n", kind, jobID, errMsg, attempts, link),
	})
}

// MaybeSandboxDeployFailed fires `sandbox.deploy.failed` (Fase 6).
func MaybeSandboxDeployFailed(ctx context.Context, q *db.Queries, sandboxID uuid.UUID, name, errMsg string) {
	if q == nil || sandboxID == uuid.Nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleSandboxDeployFailed) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/build/sandboxes"
	svc.Fire(ctx, FireInput{
		Kind:         KindSandboxDeployFailed,
		Severity:     SeverityWarning,
		ResourceType: "sandbox",
		ResourceID:   sandboxID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s", KindSandboxDeployFailed, sandboxID.String()),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"sandbox_id": sandboxID.String(),
			"name":       name,
			"error":      errMsg,
			"link":       link,
		},
		Subject: "[GratiaMesh] Sandbox deploy failed: " + name,
		Body:    "A sandbox deploy failed.\nSandbox: " + name + " (" + sandboxID.String() + ")\nError: " + errMsg + "\n\nOpen: " + link + "\n",
	})
}

// MaybeWebhookExhausted fires `webhook.outbound.exhausted` when an outbound
// delivery is dead (meta-alerta integraciones; Fase 6).
func MaybeWebhookExhausted(ctx context.Context, q *db.Queries, deliveryID uuid.UUID, eventType, errMsg string, attempts int32, httpStatus int) {
	if q == nil || deliveryID == uuid.Nil || eventType == "" {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleWebhookExhausted) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/operate/webhooks"
	svc.Fire(ctx, FireInput{
		Kind:         KindWebhookExhausted,
		Severity:     SeverityWarning,
		ResourceType: "webhook_delivery",
		ResourceID:   deliveryID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s", KindWebhookExhausted, deliveryID.String()),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"delivery_id": deliveryID.String(),
			"event_type":  eventType,
			"error":       errMsg,
			"attempts":    attempts,
			"http_status": httpStatus,
			"link":        link,
		},
		Subject: "[GratiaMesh] Outbound webhook delivery exhausted: " + eventType,
		Body:    fmt.Sprintf("An outbound webhook delivery is dead.\nEvent: %s\nDelivery: %s\nError: %s\nAttempts: %d\n\nOpen: %s\n", eventType, deliveryID.String(), errMsg, attempts, link),
	})
}

// defaultRecipients resolves the instance default hybrid recipients.
func defaultRecipients(ctx context.Context, q *db.Queries) Recipients {
	settings, err := q.GetAppSettings(ctx)
	if err != nil {
		return Recipients{Roles: []string{"admin"}}
	}
	return ParseRecipients(settings.AlertDefaultRecipients)
}

func mustJSON(v map[string]any) []byte {
	b, _ := json.Marshal(v)
	if b == nil {
		return []byte("{}")
	}
	return b
}
