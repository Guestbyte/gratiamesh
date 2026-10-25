package configbundle

import (
	"context"
	"encoding/json"
	"fmt"
	"gratia/internal/db"
)

func applyDataRetrievers(ctx context.Context, q *db.Queries, defs []DataRetrieverDef) error {
	for _, d := range defs {
		ds, ok, err := resolveDatasource(ctx, q, d.Datasource, d.Datasource)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("data_retriever %s: datasource %q not found", d.Name, d.Datasource)
		}
		kb, kok, err := resolveKnowledge(ctx, q, d.Knowledge, d.Knowledge)
		if err != nil {
			return err
		}
		if !kok {
			return fmt.Errorf("data_retriever %s: knowledge %q not found", d.Name, d.Knowledge)
		}
		cols, _ := json.Marshal(d.ContentColumns)
		if d.ContentColumns == nil {
			cols = []byte("[]")
		}
		existing, found, err := firstDataRetrieverByName(ctx, q, d.Name)
		if err != nil {
			return err
		}
		if !found {
			_, err = q.CreateDataRetriever(ctx, db.CreateDataRetrieverParams{
				Name: d.Name, Type: d.Type, DatasourceID: ds.ID, KnowledgeID: kb.ID,
				ContentColumns: cols, Incremental: d.Incremental, Enabled: d.Enabled,
				SQLQuery: textOrNull(d.SQLQuery), IncrementalSQLQuery: textOrNull(d.IncrementalSQLQuery),
				FolderPath: textOrNull(d.FolderPath), FilePattern: textOrNull(d.FilePattern),
				Recursive: d.Recursive, CronExpression: textOrNull(d.CronExpression),
			})
			if err != nil {
				return fmt.Errorf("create data_retriever %s: %w", d.Name, err)
			}
			continue
		}
		_, err = q.UpdateDataRetriever(ctx, db.UpdateDataRetrieverParams{
			ID: existing.ID, Name: d.Name, Type: d.Type, DatasourceID: ds.ID, KnowledgeID: kb.ID,
			ContentColumns: cols, Incremental: d.Incremental, Enabled: d.Enabled,
			SQLQuery: textOrNull(d.SQLQuery), IncrementalSQLQuery: textOrNull(d.IncrementalSQLQuery),
			FolderPath: textOrNull(d.FolderPath), FilePattern: textOrNull(d.FilePattern),
			Recursive: d.Recursive, CronExpression: textOrNull(d.CronExpression),
		})
		if err != nil {
			return fmt.Errorf("update data_retriever %s: %w", d.Name, err)
		}
	}
	return nil
}

func firstDataRetrieverByName(ctx context.Context, q *db.Queries, name string) (db.GratiaDataRetriever, bool, error) {
	rows, err := q.ListDataRetrievers(ctx)
	if err != nil {
		return db.GratiaDataRetriever{}, false, err
	}
	for _, r := range rows {
		if r.Name == name {
			return r, true, nil
		}
	}
	return db.GratiaDataRetriever{}, false, nil
}
