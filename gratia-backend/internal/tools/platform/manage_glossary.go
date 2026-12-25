package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/dataproducts"
	"gratia/internal/db"

	"github.com/google/uuid"
)

func init() {
	register("glossary.list", actionListGlossary)
	register("glossary.get", actionGetGlossary)
	register("glossary.create", actionCreateGlossary)
	register("glossary.update", actionUpdateGlossary)
	register("glossary.publish", actionPublishGlossary)
	register("glossary.delete", actionDeleteGlossary)
}

func glossaryApprover(ctx context.Context) uuid.NullUUID {
	if us, err := auth.CurrentUserID(ctx); err == nil {
		if uid, perr := uuid.Parse(us); perr == nil {
			return uuid.NullUUID{UUID: uid, Valid: true}
		}
	}
	return uuid.NullUUID{}
}

func runListGlossary(ctx context.Context, store dataproducts.GlossaryStore, args json.RawMessage) (string, error) {
	var params struct {
		Status      string `json:"status"`
		KnowledgeID string `json:"knowledge_id"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	st := strings.TrimSpace(params.Status)
	if st == "" {
		st = "all"
	}
	rows, err := dataproducts.ListGlossary(ctx, store, dataproducts.GlossaryListFilter{
		Status:      st,
		KnowledgeID: params.KnowledgeID,
	})
	if err != nil {
		return "", err
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, dataproducts.GlossaryToMap(row))
	}
	out, _ := json.Marshal(map[string]any{"count": len(items), "items": items})
	return string(out), nil
}

func actionListGlossary(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	return runListGlossary(ctx, queries, args)
}

func runGetGlossary(ctx context.Context, store dataproducts.GlossaryStore, args json.RawMessage) (string, error) {
	var params struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.ID))
	if err != nil {
		return "", fmt.Errorf("id required")
	}
	row, err := dataproducts.GetGlossary(ctx, store, id)
	if err != nil {
		return "", err
	}
	out, _ := json.Marshal(dataproducts.GlossaryToMap(row))
	return string(out), nil
}

func actionGetGlossary(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	return runGetGlossary(ctx, queries, args)
}

func runCreateGlossary(ctx context.Context, store dataproducts.GlossaryStore, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Term          string   `json:"term"`
		Definition    string   `json:"definition"`
		Synonyms      []string `json:"synonyms"`
		Context       *string  `json:"context"`
		OwnerFunction *string  `json:"owner_function"`
		KnowledgeID   *string  `json:"knowledge_id"`
		DataProductID *string  `json:"data_product_id"`
		Status        string   `json:"status"`
		Confirm       bool     `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "glossary.create"); err != nil {
		return "", err
	}
	row, err := dataproducts.CreateGlossary(ctx, store, dataproducts.GlossaryCreateInput{
		Term:          params.Term,
		Definition:    params.Definition,
		Synonyms:      params.Synonyms,
		Context:       params.Context,
		OwnerFunction: params.OwnerFunction,
		KnowledgeID:   params.KnowledgeID,
		DataProductID: params.DataProductID,
		Status:        params.Status,
	}, glossaryApprover(ctx))
	if err != nil {
		return "", err
	}
	if queries != nil {
		audit.Record(ctx, queries, audit.Event{
			Action: "glossary.create", ResourceType: "glossary",
			ResourceID: row.ID.String(), Summary: "created glossary term " + row.Term,
		})
	}
	out, _ := json.Marshal(dataproducts.GlossaryToMap(row))
	return string(out), nil
}

func actionCreateGlossary(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	return runCreateGlossary(ctx, queries, queries, args)
}

func runUpdateGlossary(ctx context.Context, store dataproducts.GlossaryStore, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID            string    `json:"id"`
		Term          *string   `json:"term"`
		Definition    *string   `json:"definition"`
		Synonyms      *[]string `json:"synonyms"`
		Context       *string   `json:"context"`
		OwnerFunction *string   `json:"owner_function"`
		KnowledgeID   *string   `json:"knowledge_id"`
		DataProductID *string   `json:"data_product_id"`
		Status        *string   `json:"status"`
		Confirm       bool      `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "glossary.update"); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.ID))
	if err != nil {
		return "", fmt.Errorf("id required")
	}
	row, err := dataproducts.UpdateGlossary(ctx, store, id, dataproducts.GlossaryPatchInput{
		Term:          params.Term,
		Definition:    params.Definition,
		Synonyms:      params.Synonyms,
		Context:       params.Context,
		OwnerFunction: params.OwnerFunction,
		KnowledgeID:   params.KnowledgeID,
		DataProductID: params.DataProductID,
		Status:        params.Status,
	}, glossaryApprover(ctx))
	if err != nil {
		return "", err
	}
	if queries != nil {
		audit.Record(ctx, queries, audit.Event{
			Action: "glossary.update", ResourceType: "glossary",
			ResourceID: row.ID.String(), Summary: "updated glossary term " + row.Term,
		})
	}
	out, _ := json.Marshal(dataproducts.GlossaryToMap(row))
	return string(out), nil
}

func actionUpdateGlossary(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	return runUpdateGlossary(ctx, queries, queries, args)
}

func runPublishGlossary(ctx context.Context, store dataproducts.GlossaryStore, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID            string    `json:"id"`
		Definition    *string   `json:"definition"`
		Synonyms      *[]string `json:"synonyms"`
		OwnerFunction *string   `json:"owner_function"`
		Context       *string   `json:"context"`
		DataProductID *string   `json:"data_product_id"`
		Confirm       bool      `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "glossary.publish"); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.ID))
	if err != nil {
		return "", fmt.Errorf("id required")
	}
	prod := "production"
	row, err := dataproducts.UpdateGlossary(ctx, store, id, dataproducts.GlossaryPatchInput{
		Definition:    params.Definition,
		Synonyms:      params.Synonyms,
		OwnerFunction: params.OwnerFunction,
		Context:       params.Context,
		DataProductID: params.DataProductID,
		Status:        &prod,
	}, glossaryApprover(ctx))
	if err != nil {
		return "", err
	}
	if queries != nil {
		audit.Record(ctx, queries, audit.Event{
			Action: "glossary.publish", ResourceType: "glossary",
			ResourceID: row.ID.String(), Summary: "published glossary term " + row.Term,
		})
	}
	out, _ := json.Marshal(dataproducts.GlossaryToMap(row))
	return string(out), nil
}

func actionPublishGlossary(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	return runPublishGlossary(ctx, queries, queries, args)
}

func runDeleteGlossary(ctx context.Context, store dataproducts.GlossaryStore, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID      string `json:"id"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "glossary.delete"); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.ID))
	if err != nil {
		return "", fmt.Errorf("id required")
	}
	deleted, err := dataproducts.DeleteGlossary(ctx, store, id)
	if err != nil {
		return "", err
	}
	if queries != nil {
		audit.Record(ctx, queries, audit.Event{
			Action: "glossary.delete", ResourceType: "glossary",
			ResourceID: id.String(), Summary: "deleted glossary term " + deleted.Term,
		})
	}
	out, _ := json.Marshal(map[string]any{"deleted": true, "id": id.String(), "term": deleted.Term})
	return string(out), nil
}

func actionDeleteGlossary(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	return runDeleteGlossary(ctx, queries, queries, args)
}
