package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/knowledgesvc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func init() {
	register("data_retrievers.list", actionListDataRetrievers)
	register("data_retrievers.get", actionGetDataRetriever)
	register("data_retrievers.create", actionCreateDataRetriever)
	register("data_retrievers.update", actionUpdateDataRetriever)
	register("data_retrievers.delete", actionDeleteDataRetriever)
	register("data_retrievers.sync", actionSyncDataRetriever)
}

func dataRetrieverSummary(r db.GratiaDataRetriever) map[string]interface{} {
	out := map[string]interface{}{
		"id":           r.ID.String(),
		"name":         r.Name,
		"type":         r.Type,
		"datasourceId": r.DatasourceID.String(),
		"knowledgeId":  r.KnowledgeID.String(),
		"enabled":      r.Enabled,
		"incremental":  r.Incremental,
	}
	if r.SQLQuery.Valid {
		out["sqlQuery"] = r.SQLQuery.String
	}
	if r.CronExpression.Valid {
		out["cronExpression"] = r.CronExpression.String
	}
	if r.LastSyncStatus.Valid {
		out["lastSyncStatus"] = r.LastSyncStatus.String
	}
	if r.LastErrorMessage.Valid && r.LastErrorMessage.String != "" {
		out["lastErrorMessage"] = r.LastErrorMessage.String
	}
	return out
}

func actionListDataRetrievers(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		KnowledgeID   string `json:"knowledge_id"`
		KnowledgeName string `json:"knowledge_name"`
		Type          string `json:"type"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)

	var rows []db.GratiaDataRetriever
	var err error
	if kid := strings.TrimSpace(params.KnowledgeID); kid != "" {
		id, perr := uuid.Parse(kid)
		if perr != nil {
			return "", fmt.Errorf("invalid knowledge_id")
		}
		rows, err = queries.ListDataRetrieversByKnowledgeID(ctx, id)
	} else if kn := strings.TrimSpace(params.KnowledgeName); kn != "" {
		k, kerr := resolveKnowledge(ctx, queries, "", kn)
		if kerr != nil {
			return "", kerr
		}
		rows, err = queries.ListDataRetrieversByKnowledgeID(ctx, k.ID)
	} else {
		rows, err = queries.ListDataRetrievers(ctx)
	}
	if err != nil {
		return "", err
	}

	wantType := strings.ToLower(strings.TrimSpace(params.Type))
	items := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		if wantType != "" && strings.ToLower(r.Type) != wantType {
			continue
		}
		items = append(items, dataRetrieverSummary(r))
	}
	return encodeJSON(map[string]interface{}{"count": len(items), "data_retrievers": items})
}

func actionGetDataRetriever(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	r, err := resolveDataRetriever(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	return encodeJSON(dataRetrieverSummary(r))
}

func actionCreateDataRetriever(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		Name           string `json:"name"`
		Type           string `json:"type"`
		DatasourceID   string `json:"datasource_id"`
		DatasourceName string `json:"datasource_name"`
		KnowledgeID    string `json:"knowledge_id"`
		KnowledgeName  string `json:"knowledge_name"`
		SQLQuery       string `json:"sql_query"`
		CronExpression string `json:"cron_expression"`
		Enabled        *bool  `json:"enabled"`
		Confirm        bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "data_retrievers.create"); err != nil {
		return "", err
	}
	name := strings.TrimSpace(params.Name)
	if name == "" {
		return "", fmt.Errorf("name required")
	}
	typ := strings.ToLower(strings.TrimSpace(params.Type))
	if typ == "" {
		typ = "sql"
	}
	if typ != "sql" && typ != "file" {
		return "", fmt.Errorf("type must be sql or file")
	}
	ds, err := resolveDatasource(ctx, queries, params.DatasourceID, params.DatasourceName)
	if err != nil {
		return "", err
	}
	k, err := resolveKnowledge(ctx, queries, params.KnowledgeID, params.KnowledgeName)
	if err != nil {
		return "", err
	}
	enabled := true
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	created, err := queries.CreateDataRetriever(ctx, db.CreateDataRetrieverParams{
		Name:           name,
		Type:           typ,
		DatasourceID:   ds.ID,
		KnowledgeID:    k.ID,
		ContentColumns: []byte("[]"),
		Incremental:    false,
		Enabled:        enabled,
		SQLQuery:       textOrNull(params.SQLQuery),
		CronExpression: textOrNull(params.CronExpression),
		Recursive:      false,
	})
	if err != nil {
		return "", fmt.Errorf("create data_retriever: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "create", ResourceType: "data_retriever",
		ResourceID: created.ID.String(), ResourceName: created.Name,
		Summary: "created SQL ingest pipeline via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"created": true, "data_retriever": dataRetrieverSummary(created)})
}

func actionUpdateDataRetriever(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID             string  `json:"id"`
		Name           string  `json:"name"`
		NewName        *string `json:"new_name"`
		Type           *string `json:"type"`
		DatasourceID   string  `json:"datasource_id"`
		DatasourceName string  `json:"datasource_name"`
		KnowledgeID    string  `json:"knowledge_id"`
		KnowledgeName  string  `json:"knowledge_name"`
		SQLQuery       *string `json:"sql_query"`
		CronExpression *string `json:"cron_expression"`
		Enabled        *bool   `json:"enabled"`
		Confirm        bool    `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "data_retrievers.update"); err != nil {
		return "", err
	}
	existing, err := resolveDataRetriever(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	name := existing.Name
	if params.NewName != nil && strings.TrimSpace(*params.NewName) != "" {
		name = strings.TrimSpace(*params.NewName)
	}
	typ := existing.Type
	if params.Type != nil && strings.TrimSpace(*params.Type) != "" {
		typ = strings.ToLower(strings.TrimSpace(*params.Type))
	}
	dsID := existing.DatasourceID
	if params.DatasourceID != "" || params.DatasourceName != "" {
		ds, derr := resolveDatasource(ctx, queries, params.DatasourceID, params.DatasourceName)
		if derr != nil {
			return "", derr
		}
		dsID = ds.ID
	}
	knID := existing.KnowledgeID
	if params.KnowledgeID != "" || params.KnowledgeName != "" {
		k, kerr := resolveKnowledge(ctx, queries, params.KnowledgeID, params.KnowledgeName)
		if kerr != nil {
			return "", kerr
		}
		knID = k.ID
	}
	enabled := existing.Enabled
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	sqlQ := existing.SQLQuery
	if params.SQLQuery != nil {
		sqlQ = textOrNull(*params.SQLQuery)
	}
	cron := existing.CronExpression
	if params.CronExpression != nil {
		cron = textOrNull(*params.CronExpression)
	}
	cols := existing.ContentColumns
	if len(cols) == 0 {
		cols = []byte("[]")
	}
	updated, err := queries.UpdateDataRetriever(ctx, db.UpdateDataRetrieverParams{
		ID:                  existing.ID,
		Name:                name,
		Type:                typ,
		DatasourceID:        dsID,
		KnowledgeID:         knID,
		ContentColumns:      cols,
		Incremental:         existing.Incremental,
		Enabled:             enabled,
		SQLQuery:            sqlQ,
		IncrementalSQLQuery: existing.IncrementalSQLQuery,
		FolderPath:          existing.FolderPath,
		FilePattern:         existing.FilePattern,
		Recursive:           existing.Recursive,
		CronExpression:      cron,
	})
	if err != nil {
		return "", fmt.Errorf("update data_retriever: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "data_retriever",
		ResourceID: updated.ID.String(), ResourceName: updated.Name,
		Summary: "updated SQL ingest pipeline via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"updated": true, "data_retriever": dataRetrieverSummary(updated)})
}

func actionDeleteDataRetriever(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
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
	if err := requireConfirm(params.Confirm, "data_retrievers.delete"); err != nil {
		return "", err
	}
	existing, err := resolveDataRetriever(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	if err := queries.DeleteDataRetriever(ctx, existing.ID); err != nil {
		return "", fmt.Errorf("delete data_retriever: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "delete", ResourceType: "data_retriever",
		ResourceID: existing.ID.String(), ResourceName: existing.Name,
		Summary: "deleted SQL ingest pipeline via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"deleted": true, "id": existing.ID.String(), "name": existing.Name})
}

func actionSyncDataRetriever(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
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
	if err := requireConfirm(params.Confirm, "data_retrievers.sync"); err != nil {
		return "", err
	}
	existing, err := resolveDataRetriever(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	// ponytail: same POC as HTTP Sync — reindex linked knowledge (avoid jobs→platform import cycle)
	if err := knowledgesvc.EnqueueKnowledgeReindex(ctx, queries, existing.KnowledgeID, "data_retriever_sync"); err != nil {
		return "", err
	}
	_ = queries.UpdateDataRetrieverSyncState(ctx, db.UpdateDataRetrieverSyncStateParams{
		ID:               existing.ID,
		LastSyncStatus:   pgtype.Text{String: "pending", Valid: true},
		LastErrorMessage: pgtype.Text{Valid: false},
	})
	audit.Record(ctx, queries, audit.Event{
		Action: "sync", ResourceType: "data_retriever",
		ResourceID: existing.ID.String(), ResourceName: existing.Name,
		Summary: "queued knowledge reindex via SQL ingest sync",
	})
	return encodeJSON(map[string]interface{}{
		"enqueued":       true,
		"id":             existing.ID.String(),
		"knowledgeId":    existing.KnowledgeID.String(),
		"lastSyncStatus": "pending",
		"note":           "Sync currently enqueues knowledge reindex (SQL→docs wiring is incremental).",
	})
}

func resolveDataRetriever(ctx context.Context, queries *db.Queries, idStr, name string) (db.GratiaDataRetriever, error) {
	if id := strings.TrimSpace(idStr); id != "" {
		uid, err := uuid.Parse(id)
		if err != nil {
			return db.GratiaDataRetriever{}, fmt.Errorf("invalid data_retriever id")
		}
		r, err := queries.GetDataRetrieverByID(ctx, uid)
		if err != nil {
			return db.GratiaDataRetriever{}, fmt.Errorf("data_retriever not found")
		}
		return r, nil
	}
	n := strings.TrimSpace(name)
	if n == "" {
		return db.GratiaDataRetriever{}, fmt.Errorf("id or name required")
	}
	rows, err := queries.ListDataRetrievers(ctx)
	if err != nil {
		return db.GratiaDataRetriever{}, err
	}
	for _, r := range rows {
		if strings.EqualFold(r.Name, n) {
			return r, nil
		}
	}
	return db.GratiaDataRetriever{}, fmt.Errorf("data_retriever not found")
}
