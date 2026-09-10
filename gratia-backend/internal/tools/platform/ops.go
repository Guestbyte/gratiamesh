package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/knowledgesvc"

	"github.com/google/uuid"
)

func init() {
	register("knowledge.reindex", actionReindexKnowledge)
	register("jobs.retry", actionRetryJob)
	register("jobs.cancel", actionCancelJob)
	register("audit.search", actionAuditSearch)
}

func actionReindexKnowledge(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "knowledge.reindex"); err != nil {
		return "", err
	}
	k, err := resolveKnowledge(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	if err := knowledgesvc.EnqueueKnowledgeReindex(ctx, queries, k.ID, "platform_assistant"); err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action:       "reindex",
		ResourceType: "knowledge",
		ResourceID:   k.ID.String(),
		ResourceName: k.Name,
		Summary:      "queued ReindexKnowledgeJob",
	})
	return encodeJSON(map[string]interface{}{
		"queued":      true,
		"knowledgeId": k.ID.String(),
		"name":        k.Name,
		"jobKind":     "ReindexKnowledgeJob",
	})
}

func actionRetryJob(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "jobs.retry"); err != nil {
		return "", err
	}
	id, err := parseJobID(params.ID)
	if err != nil {
		return "", err
	}
	n, err := queries.RequeueBackgroundJob(ctx, id)
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", fmt.Errorf("job cannot be requeued in its current state")
	}
	job, _ := queries.GetBackgroundJobByID(ctx, id)
	audit.Record(ctx, queries, audit.Event{
		Action:       "retry",
		ResourceType: "job",
		ResourceID:   strconv.FormatInt(id, 10),
		ResourceName: job.Kind,
		Summary:      "job requeued",
	})
	return encodeJSON(map[string]interface{}{
		"requeued": true,
		"jobId":    id,
		"kind":     job.Kind,
		"status":   job.Status,
	})
}

func actionCancelJob(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "jobs.cancel"); err != nil {
		return "", err
	}
	id, err := parseJobID(params.ID)
	if err != nil {
		return "", err
	}
	n, err := queries.CancelBackgroundJob(ctx, id)
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", fmt.Errorf("job cannot be cancelled in its current state")
	}
	job, _ := queries.GetBackgroundJobByID(ctx, id)
	audit.Record(ctx, queries, audit.Event{
		Action:       "cancel",
		ResourceType: "job",
		ResourceID:   strconv.FormatInt(id, 10),
		ResourceName: job.Kind,
		Summary:      "job cancelled",
	})
	return encodeJSON(map[string]interface{}{
		"cancelled": true,
		"jobId":     id,
		"kind":      job.Kind,
		"status":    job.Status,
	})
}

func actionAuditSearch(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Limit        int    `json:"limit"`
		ResourceType string `json:"resource_type"`
		ResourceID   string `json:"resource_id"`
		Action       string `json:"action"`
		ActorEmail   string `json:"actor_email"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	rows, err := queries.ListAuditEvents(ctx, db.ListAuditEventsParams{
		ResourceType: textOrNull(params.ResourceType),
		ResourceID:   textOrNull(params.ResourceID),
		Action:       textOrNull(params.Action),
		ActorEmail:   textOrNull(params.ActorEmail),
		RowLimit:     clampLimit(params.Limit),
	})
	if err != nil {
		return "", err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		item := map[string]interface{}{
			"id":           r.ID.String(),
			"action":       r.Action,
			"resourceType": r.ResourceType,
		}
		if r.ActorEmail.Valid {
			item["actorEmail"] = r.ActorEmail.String
		}
		if r.ActorUserID.Valid {
			item["actorUserId"] = r.ActorUserID.UUID.String()
		}
		if r.ResourceID.Valid {
			item["resourceId"] = r.ResourceID.String
		}
		if r.ResourceName.Valid {
			item["resourceName"] = r.ResourceName.String
		}
		if r.Summary.Valid {
			item["summary"] = r.Summary.String
		}
		if r.CreatedAt.Valid {
			item["createdAt"] = r.CreatedAt.Time.UTC().Format(timeRFC3339)
		}
		items = append(items, item)
	}
	return encodeJSON(map[string]interface{}{"count": len(items), "events": items})
}

func parseJobID(raw string) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("id is required")
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid job id")
	}
	return id, nil
}

func resolveKnowledge(ctx context.Context, queries *db.Queries, idStr, name string) (db.GratiaKnowledge, error) {
	if strings.TrimSpace(idStr) != "" {
		id, err := parseUUID(idStr)
		if err != nil {
			return db.GratiaKnowledge{}, err
		}
		k, err := queries.GetKnowledgeByID(ctx, id)
		if err != nil {
			return db.GratiaKnowledge{}, fmt.Errorf("knowledge not found")
		}
		return k, nil
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return db.GratiaKnowledge{}, fmt.Errorf("provide id or name")
	}
	rows, err := queries.ListKnowledge(ctx, db.ListKnowledgeParams{Limit: maxListLimit, Offset: 0})
	if err != nil {
		return db.GratiaKnowledge{}, err
	}
	for _, row := range rows {
		if row.Name == name {
			return row, nil
		}
	}
	return db.GratiaKnowledge{}, fmt.Errorf("knowledge not found")
}

func parseUUID(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid id")
	}
	return id, nil
}
