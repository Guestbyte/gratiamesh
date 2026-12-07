package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/knowledgesvc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func init() {
	register("data_products.list", actionListDataProducts)
	register("data_products.get", actionGetDataProduct)
	register("data_products.certify", actionCertifyDataProduct)
	register("data_products.reject", actionRejectDataProduct)
	register("data_products.pending.accept", actionAcceptPendingField)
	register("data_products.pending.reject", actionRejectPendingField)
	register("knowledge.di.run", actionKnowledgeDIRun)
}

func actionListDataProducts(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Status      string `json:"status"`
		KnowledgeID string `json:"knowledge_id"`
		HasPending  *bool  `json:"has_pending"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	p := db.ListDataProductsFilteredParams{}
	if s := strings.TrimSpace(params.Status); s != "" {
		p.Status = pgtype.Text{String: s, Valid: true}
	}
	if s := strings.TrimSpace(params.KnowledgeID); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			return "", fmt.Errorf("knowledge_id must be a UUID")
		}
		p.KnowledgeID = uuid.NullUUID{UUID: id, Valid: true}
	}
	if params.HasPending != nil && *params.HasPending {
		p.HasPending = pgtype.Bool{Bool: true, Valid: true}
	}
	rows, err := queries.ListDataProductsFiltered(ctx, p)
	if err != nil {
		return "", err
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, dpSummary(row))
	}
	out, _ := json.Marshal(map[string]any{"count": len(items), "items": items})
	return string(out), nil
}

func actionGetDataProduct(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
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
	row, err := queries.GetDataProductByID(ctx, id)
	if err != nil {
		return "", fmt.Errorf("data product not found")
	}
	out, _ := json.Marshal(dpSummary(row))
	return string(out), nil
}

func actionCertifyDataProduct(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID      string `json:"id"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "data_products.certify"); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.ID))
	if err != nil {
		return "", fmt.Errorf("id required")
	}
	dp, err := queries.GetDataProductByID(ctx, id)
	if err != nil {
		return "", fmt.Errorf("data product not found")
	}
	if !dataproducts.StatusIsCertifiable(dp.Status) {
		return "", fmt.Errorf("data product status cannot be certified")
	}
	attrSchema, _ := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
	qrules := dataproducts.ParseQualityRules(dp.QualityRules)
	var anchors any
	if len(dp.Anchors) > 0 {
		_ = json.Unmarshal(dp.Anchors, &anchors)
	}
	glossCount, _ := queries.CountProductionGlossaryByDataProduct(ctx, uuid.NullUUID{UUID: dp.ID, Valid: true})
	gate := dataproducts.CertifyGate(dataproducts.CertifyInput{
		Kind:                dp.Kind,
		Formula:             pgTextOrEmpty(dp.Formula),
		Grain:               pgTextOrEmpty(dp.Grain),
		OwnerFunction:       pgTextOrEmpty(dp.OwnerFunction),
		QualityRules:        qrules,
		RequireQualityRules: true,
		RequireOntologyShape: true,
		Anchors:             anchors,
		EntityLabel:         dp.Kind,
		RecordsEnabled:      dp.RecordsEnabled,
		AttributeSchema:     attrSchema,
		RequireAttrSchema:   dp.RecordsEnabled,
		HasGlossaryLink:     glossCount > 0,
	})
	status := "in_review"
	if gate.Passed {
		status = "production"
	}
	up, err := queries.UpdateDataProductCertify(ctx, db.UpdateDataProductCertifyParams{
		ID:               dp.ID,
		Status:           status,
		ValidationStatus: dp.ValidationStatus,
		OwnerFunction:    dp.OwnerFunction,
	})
	if err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "data_product.certify", ResourceType: "data_product",
		ResourceID: dp.ID.String(), ResourceName: dp.Name,
		Summary: "assistant certify " + map[bool]string{true: "passed", false: "failed"}[gate.Passed],
		Detail:  map[string]any{"passed": gate.Passed, "status": status},
	})
	out, _ := json.Marshal(map[string]any{"data_product": dpSummary(up), "gate": gate})
	return string(out), nil
}

func actionRejectDataProduct(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID      string `json:"id"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "data_products.reject"); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.ID))
	if err != nil {
		return "", fmt.Errorf("id required")
	}
	dp, err := queries.GetDataProductByID(ctx, id)
	if err != nil {
		return "", fmt.Errorf("data product not found")
	}
	if dataproducts.IsProductionStatus(dp.Status) {
		return "", fmt.Errorf("production data products cannot be rejected")
	}
	up, err := queries.UpdateDataProductStatus(ctx, db.UpdateDataProductStatusParams{ID: id, Status: "rejected"})
	if err != nil {
		return "", err
	}
	if dp.ProductKey.Valid && dp.KnowledgeID.Valid {
		_ = queries.UpsertKnowledgeDIRejectedKey(ctx, db.UpsertKnowledgeDIRejectedKeyParams{
			KnowledgeID: dp.KnowledgeID.UUID,
			ProductKey:  dp.ProductKey.String,
		})
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "data_product.reject", ResourceType: "data_product",
		ResourceID: id.String(), ResourceName: dp.Name,
		Summary: "assistant rejected data product",
	})
	out, _ := json.Marshal(dpSummary(up))
	return string(out), nil
}

func actionAcceptPendingField(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID      string `json:"id"`
		Field   string `json:"field"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "data_products.pending.accept"); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.ID))
	if err != nil {
		return "", fmt.Errorf("id required")
	}
	field := strings.TrimSpace(params.Field)
	if field == "" {
		return "", fmt.Errorf("field required")
	}
	dp, err := queries.GetDataProductByID(ctx, id)
	if err != nil {
		return "", fmt.Errorf("data product not found")
	}
	schema, err := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
	if err != nil {
		return "", err
	}
	next, remaining, added, err := dataproducts.AcceptPendingField(schema, dataproducts.ParsePendingFields(dp.PendingFields), field)
	if err != nil {
		return "", err
	}
	if added != nil {
		if dataproducts.IsProductionStatus(dp.Status) && dp.RecordsRelation.Valid {
			rel := dp.RecordsRelation.String
			if i := strings.LastIndex(rel, "."); i >= 0 {
				rel = rel[i+1:]
			}
			if err := dataproducts.AddColumn(ctx, db.Pool, rel, added.Name, added.Type); err != nil {
				return "", fmt.Errorf("alter records table: %w", err)
			}
		}
		schemaRaw, merr := dataproducts.MarshalAttributeSchema(next)
		if merr != nil {
			return "", merr
		}
		if _, err := queries.UpdateDataProductAttributeSchema(ctx, db.UpdateDataProductAttributeSchemaParams{
			ID:              id,
			AttributeSchema: schemaRaw,
			Version:         pgtype.Text{String: dp.Version, Valid: true},
		}); err != nil {
			return "", err
		}
	}
	pendingRaw, err := json.Marshal(remaining)
	if err != nil {
		return "", err
	}
	up, err := queries.UpdateDataProductPendingFields(ctx, db.UpdateDataProductPendingFieldsParams{
		ID: id, PendingFields: pendingRaw,
	})
	if err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "data_product.pending_field.accept", ResourceType: "data_product",
		ResourceID: id.String(), ResourceName: dp.Name,
		Summary: "assistant accepted pending column",
		Detail:  map[string]any{"field": field},
	})
	out, _ := json.Marshal(dpSummary(up))
	return string(out), nil
}

func actionRejectPendingField(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID      string `json:"id"`
		Field   string `json:"field"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "data_products.pending.reject"); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.ID))
	if err != nil {
		return "", fmt.Errorf("id required")
	}
	field := strings.TrimSpace(params.Field)
	if field == "" {
		return "", fmt.Errorf("field required")
	}
	dp, err := queries.GetDataProductByID(ctx, id)
	if err != nil {
		return "", fmt.Errorf("data product not found")
	}
	remaining, err := dataproducts.RejectPendingField(dataproducts.ParsePendingFields(dp.PendingFields), field)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(remaining)
	if err != nil {
		return "", err
	}
	up, err := queries.UpdateDataProductPendingFields(ctx, db.UpdateDataProductPendingFieldsParams{
		ID: id, PendingFields: raw,
	})
	if err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "data_product.pending_field.reject", ResourceType: "data_product",
		ResourceID: id.String(), ResourceName: dp.Name,
		Summary: "assistant rejected pending column",
		Detail:  map[string]any{"field": field},
	})
	out, _ := json.Marshal(dpSummary(up))
	return string(out), nil
}

func actionKnowledgeDIRun(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		KnowledgeID string `json:"knowledge_id"`
		Mode        string `json:"mode"`
		Confirm     bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "knowledge.di.run"); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.KnowledgeID))
	if err != nil {
		return "", fmt.Errorf("knowledge_id required")
	}
	k, err := queries.GetKnowledgeByID(ctx, id)
	if err != nil {
		return "", fmt.Errorf("knowledge not found")
	}
	mode := strings.TrimSpace(params.Mode)
	if mode == "" {
		mode = "full"
	}
	profile := k.DiscoveryProfile
	if k.DiEnabled {
		profile = "deep"
	}
	if err := knowledgesvc.EnqueueDiscoverKnowledgeMode(ctx, queries, id, profile, "assistant", mode); err != nil {
		return "", err
	}
	out, _ := json.Marshal(map[string]any{
		"queued": true, "knowledge_id": id.String(), "mode": mode, "di_enabled": k.DiEnabled, "di_probed": k.DiLLMProbed,
	})
	return string(out), nil
}

func dpSummary(row db.GratiaDataProduct) map[string]any {
	m := map[string]any{
		"id":               row.ID.String(),
		"name":             row.Name,
		"display_name":     row.DisplayName,
		"kind":             row.Kind,
		"status":           row.Status,
		"records_enabled":  row.RecordsEnabled,
		"pending_fields":   json.RawMessage(row.PendingFields),
		"attribute_schema": json.RawMessage(row.AttributeSchema),
		"validation_status": row.ValidationStatus,
		"consumption_policy": row.ConsumptionPolicy,
		"fail_closed": row.FailClosed,
	}
	if row.ProductKey.Valid {
		m["product_key"] = row.ProductKey.String
	}
	if row.KnowledgeID.Valid {
		m["knowledge_id"] = row.KnowledgeID.UUID.String()
	}
	if row.RecordsRelation.Valid {
		m["records_relation"] = row.RecordsRelation.String
	}
	return m
}

func pgTextOrEmpty(t pgtype.Text) string {
	if t.Valid {
		return t.String
	}
	return ""
}
