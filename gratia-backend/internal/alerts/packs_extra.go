package alerts

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"gratia/internal/db"
)

// MaybeKnowledgeErrorAlert fires when a collection transitions to status=error.
func MaybeKnowledgeErrorAlert(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, status string) {
	if q == nil || status != "error" || knowledgeID == uuid.Nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleKnowledgeError) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/discover/knowledge?q=" + knowledgeID.String()
	svc.Fire(ctx, FireInput{
		Kind:         KindKnowledgeError,
		Severity:     SeverityWarning,
		ResourceType: "knowledge",
		ResourceID:   knowledgeID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s:active", KindKnowledgeError, knowledgeID.String()),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"knowledge_id": knowledgeID.String(),
			"status":       status,
			"link":         link,
		},
		Subject: "[GratiaMesh] Knowledge error: " + knowledgeID.String(),
		Body:    "A knowledge collection reached error status.\nCollection: " + knowledgeID.String() + "\n\nOpen: " + link + "\n",
	})
}

// MaybeKnowledgeTikaDown fires when Tika is unavailable during ingest.
func MaybeKnowledgeTikaDown(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, detail string) {
	if q == nil || knowledgeID == uuid.Nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleKnowledgeTikaDown) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/discover/knowledge?q=" + knowledgeID.String()
	window := time.Now().UTC().Format("2006010215")
	svc.Fire(ctx, FireInput{
		Kind:         KindKnowledgeTikaDown,
		Severity:     SeverityCritical,
		ResourceType: "knowledge",
		ResourceID:   knowledgeID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s:%s", KindKnowledgeTikaDown, knowledgeID.String(), window),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"knowledge_id": knowledgeID.String(),
			"detail":       detail,
			"link":         link,
		},
		Subject: "[GratiaMesh] Tika down during ingest: " + knowledgeID.String(),
		Body:    "Apache Tika is unavailable; extraction paused.\nCollection: " + knowledgeID.String() + "\nDetail: " + detail + "\n\nOpen: " + link + "\n",
	})
}

// MaybeKnowledgeGraphMutationFailed fires when a graph mutation fails permanently.
func MaybeKnowledgeGraphMutationFailed(ctx context.Context, q *db.Queries, mutationID, knowledgeID uuid.UUID, errMsg string) {
	if q == nil || mutationID == uuid.Nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleKnowledgeGraphMutFail) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/discover/knowledge?q=" + knowledgeID.String()
	svc.Fire(ctx, FireInput{
		Kind:         KindKnowledgeGraphMutFail,
		Severity:     SeverityWarning,
		ResourceType: "knowledge",
		ResourceID:   knowledgeID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s", KindKnowledgeGraphMutFail, mutationID.String()),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"mutation_id":  mutationID.String(),
			"knowledge_id": knowledgeID.String(),
			"error":        errMsg,
			"link":         link,
		},
		Subject: "[GratiaMesh] Knowledge graph mutation failed: " + mutationID.String(),
		Body:    "A knowledge graph mutation failed.\nMutation: " + mutationID.String() + "\nCollection: " + knowledgeID.String() + "\nError: " + errMsg + "\n\nOpen: " + link + "\n",
	})
}

// MaybeDiscoveryFindingPII fires when a PII finding is upserted.
func MaybeDiscoveryFindingPII(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, fingerprint, findingType string) {
	if q == nil || knowledgeID == uuid.Nil || findingType != "pii" {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleDiscoveryFindingPII) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/discover/knowledge?q=" + knowledgeID.String()
	dedupe := fingerprint
	if dedupe == "" {
		dedupe = knowledgeID.String() + ":" + time.Now().UTC().Format("20060102")
	}
	svc.Fire(ctx, FireInput{
		Kind:         KindDiscoveryFindingPII,
		Severity:     SeverityCritical,
		ResourceType: "knowledge",
		ResourceID:   knowledgeID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s", KindDiscoveryFindingPII, dedupe),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"knowledge_id": knowledgeID.String(),
			"fingerprint":  fingerprint,
			"finding_type": findingType,
			"link":         link,
		},
		Subject: "[GratiaMesh] PII finding detected: " + knowledgeID.String(),
		Body:    "Discovery found a PII candidate.\nCollection: " + knowledgeID.String() + "\nFingerprint: " + fingerprint + "\n\nOpen: " + link + "\n",
	})
}

// MaybeDatasourceProbeFailed fires when a datasource probe returns not-OK.
func MaybeDatasourceProbeFailed(ctx context.Context, q *db.Queries, datasourceID uuid.UUID, name, kind, errMsg string) {
	if q == nil || datasourceID == uuid.Nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleDatasourceProbeFail) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/build/data-retrievers"
	svc.Fire(ctx, FireInput{
		Kind:         KindDatasourceProbeFail,
		Severity:     SeverityWarning,
		ResourceType: "datasource",
		ResourceID:   datasourceID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s:%s", KindDatasourceProbeFail, datasourceID.String(), time.Now().UTC().Format("2006010215")),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"datasource_id": datasourceID.String(),
			"name":          name,
			"kind":          kind,
			"error":         errMsg,
			"link":          link,
		},
		Subject: "[GratiaMesh] Datasource probe failed: " + name,
		Body:    "Datasource probe failed.\nID: " + datasourceID.String() + "\nName: " + name + "\nKind: " + kind + "\nError: " + errMsg + "\n\nOpen: " + link + "\n",
	})
}

// MaybeEvalRunFailed fires when an eval run finishes in a failed status.
func MaybeEvalRunFailed(ctx context.Context, q *db.Queries, runID, suiteID uuid.UUID, errMsg string) {
	if q == nil || runID == uuid.Nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleEvalRunFailed) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/operate/eval-runs"
	svc.Fire(ctx, FireInput{
		Kind:         KindEvalRunFailed,
		Severity:     SeverityWarning,
		ResourceType: "eval_run",
		ResourceID:   runID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s", KindEvalRunFailed, runID.String()),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"run_id":   runID.String(),
			"suite_id": suiteID.String(),
			"error":    errMsg,
			"link":     link,
		},
		Subject: "[GratiaMesh] Eval run failed: " + runID.String(),
		Body:    "An evaluation run failed.\nRun: " + runID.String() + "\nSuite: " + suiteID.String() + "\nError: " + errMsg + "\n\nOpen: " + link + "\n",
	})
}

// MaybeAgentGuardrailHit fires spend_cap / max_retries guardrail stops.
func MaybeAgentGuardrailHit(ctx context.Context, q *db.Queries, runID, agentID uuid.UUID, kind string) {
	if q == nil || agentID == uuid.Nil {
		return
	}
	var rule, alertKind, subject string
	switch kind {
	case "spend_cap":
		rule, alertKind, subject = RuleAgentSpendCapHit, KindAgentSpendCapHit, "spend cap"
	case "max_retries":
		rule, alertKind, subject = RuleAgentMaxRetriesHit, KindAgentMaxRetriesHit, "max retries"
	default:
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, rule) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/build/agents"
	dedupeID := runID.String()
	if runID == uuid.Nil {
		dedupeID = agentID.String() + ":" + time.Now().UTC().Format("200601021504")
	}
	svc.Fire(ctx, FireInput{
		Kind:         alertKind,
		Severity:     SeverityWarning,
		ResourceType: "agent",
		ResourceID:   agentID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s", alertKind, dedupeID),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"run_id":         runID.String(),
			"agent_id":       agentID.String(),
			"guardrail_kind": kind,
			"link":           link,
		},
		Subject: "[GratiaMesh] Agent " + subject + " hit: " + agentID.String(),
		Body:    "An agent run was stopped by guardrail (" + subject + ").\nAgent: " + agentID.String() + "\nRun: " + runID.String() + "\n\nOpen: " + link + "\n",
	})
}

// MaybeRbacUserRolesChanged fires when an admin replaces a user's roles.
func MaybeRbacUserRolesChanged(ctx context.Context, q *db.Queries, userID uuid.UUID, roles []string) {
	if q == nil || userID == uuid.Nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleRbacUserRoles) {
		return
	}
	svc := Service{Q: q}
	svc.Fire(ctx, FireInput{
		Kind:         KindRbacUserRoles,
		Severity:     SeverityWarning,
		ResourceType: "user",
		ResourceID:   userID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s:%d", KindRbacUserRoles, userID.String(), time.Now().UTC().Unix()),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"user_id": userID.String(),
			"roles":   roles,
			"link":    PublicBaseURL() + "/admin/manage/users",
		},
		Subject: "[GratiaMesh] User roles changed: " + userID.String(),
		Body:    "User RBAC roles were replaced.\nUser: " + userID.String() + "\nRoles: " + fmt.Sprint(roles) + "\n\nOpen: " + PublicBaseURL() + "/admin/manage/users\n",
	})
}

// MaybeRbacRolePermissionsChanged fires when a custom role permission matrix is replaced.
func MaybeRbacRolePermissionsChanged(ctx context.Context, q *db.Queries, roleID uuid.UUID, roleName string, perms []string) {
	if q == nil || roleID == uuid.Nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleRbacRolePerms) {
		return
	}
	svc := Service{Q: q}
	svc.Fire(ctx, FireInput{
		Kind:         KindRbacRolePerms,
		Severity:     SeverityWarning,
		ResourceType: "role",
		ResourceID:   roleID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s:%d", KindRbacRolePerms, roleID.String(), time.Now().UTC().Unix()),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"role_id":     roleID.String(),
			"role_name":   roleName,
			"permissions": perms,
			"link":        PublicBaseURL() + "/admin/manage/users",
		},
		Subject: "[GratiaMesh] Role permissions changed: " + roleName,
		Body:    "Role permissions were replaced.\nRole: " + roleName + " (" + roleID.String() + ")\n\nOpen: " + PublicBaseURL() + "/admin/manage/users\n",
	})
}

// MaybeUserCreated fires when an admin creates a user.
func MaybeUserCreated(ctx context.Context, q *db.Queries, userID uuid.UUID, email string) {
	if q == nil || userID == uuid.Nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleUserCreated) {
		return
	}
	svc := Service{Q: q}
	svc.Fire(ctx, FireInput{
		Kind:         KindUserCreated,
		Severity:     SeverityInfo,
		ResourceType: "user",
		ResourceID:   userID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s", KindUserCreated, userID.String()),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"user_id": userID.String(),
			"email":   email,
			"link":    PublicBaseURL() + "/admin/manage/users",
		},
		Subject: "[GratiaMesh] User created: " + email,
		Body:    "A new user was created.\nEmail: " + email + "\nID: " + userID.String() + "\n\nOpen: " + PublicBaseURL() + "/admin/manage/users\n",
	})
}

// MaybeWebhookInboundAuthFailed records auth-rejection counters and fires a burst digest.
func MaybeWebhookInboundAuthFailed(ctx context.Context, q *db.Queries, triggerID uuid.UUID, reason string) {
	if q == nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleWebhookAuthBurst) {
		return
	}
	svc := Service{Q: q}
	resID := "webhooks"
	if triggerID != uuid.Nil {
		resID = triggerID.String()
	}
	svc.recordCounter(ctx, KindWebhookAuthFail, "webhook_trigger", resID, map[string]any{
		"trigger_id": triggerID.String(),
		"reason":     reason,
	})
	windowMin, threshold := RuleParams(raw, RuleWebhookAuthBurst)
	dur := WindowDuration(windowMin)
	since := time.Now().UTC().Add(-dur)
	n, err := svc.countKindSince(ctx, KindWebhookAuthFail, since)
	if err != nil || n < int64(threshold) {
		return
	}
	window := time.Now().UTC().Format("2006010215")
	svc.Fire(ctx, FireInput{
		Kind:         KindWebhookAuthBurst,
		Severity:     SeverityCritical,
		ResourceType: "platform",
		ResourceID:   "webhooks",
		DedupeKey:    fmt.Sprintf("%s:%s", KindWebhookAuthBurst, window),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"attempts":     n,
			"window_min":   windowMin,
			"threshold":    threshold,
			"last_reason":  reason,
			"last_trigger": triggerID.String(),
			"link":         PublicBaseURL() + "/admin/operate/alerts",
		},
		Subject: fmt.Sprintf("[GratiaMesh] %d inbound webhook auth failures in %d min", n, windowMin),
		Body: fmt.Sprintf("%d inbound webhook auth failures in the last %d minutes (threshold %d).\nLast reason: %s\n\nOpen: %s\n",
			n, windowMin, threshold, reason, PublicBaseURL()+"/admin/operate/alerts"),
	})
}

// MaybeConfigImportFailed fires when a config import fails.
func MaybeConfigImportFailed(ctx context.Context, q *db.Queries, importID uuid.UUID, errMsg string) {
	if q == nil || importID == uuid.Nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleConfigImportFailed) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/manage/settings"
	svc.Fire(ctx, FireInput{
		Kind:         KindConfigImportFailed,
		Severity:     SeverityWarning,
		ResourceType: "config_import",
		ResourceID:   importID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s", KindConfigImportFailed, importID.String()),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"import_id": importID.String(),
			"error":     errMsg,
			"link":      link,
		},
		Subject: "[GratiaMesh] Config import failed: " + importID.String(),
		Body:    "Config import failed.\nImport: " + importID.String() + "\nError: " + errMsg + "\n\nOpen: " + link + "\n",
	})
}

// MaybeConfigExportFailed fires when a config export fails.
func MaybeConfigExportFailed(ctx context.Context, q *db.Queries, exportID uuid.UUID, errMsg string) {
	if q == nil || exportID == uuid.Nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleConfigExportFailed) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/manage/settings"
	svc.Fire(ctx, FireInput{
		Kind:         KindConfigExportFailed,
		Severity:     SeverityWarning,
		ResourceType: "config_export",
		ResourceID:   exportID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s", KindConfigExportFailed, exportID.String()),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"export_id": exportID.String(),
			"error":     errMsg,
			"link":      link,
		},
		Subject: "[GratiaMesh] Config export failed: " + exportID.String(),
		Body:    "Config export failed.\nExport: " + exportID.String() + "\nError: " + errMsg + "\n\nOpen: " + link + "\n",
	})
}
