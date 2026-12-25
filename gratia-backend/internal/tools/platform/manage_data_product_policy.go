package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/dataproducts"
	"gratia/internal/db"

	"github.com/google/uuid"
)

func init() {
	register("data_products.pii.get", actionGetDPPii)
	register("data_products.pii.set", actionSetDPPii)
	register("data_products.rls.get", actionGetDPRls)
	register("data_products.rls.set", actionSetDPRls)
}

type dpPolicyParams struct {
	ID            string                      `json:"id"`
	DataProductID string                      `json:"data_product_id"`
	Entries       *[]dataproducts.PIIEntryDTO `json:"entries"`
	Rules         *[]dataproducts.RowRuleDTO  `json:"rules"`
	Merge         bool                        `json:"merge"`
	Confirm       bool                        `json:"confirm"`
}

func parseDPPolicyArgs(args json.RawMessage) (dpPolicyParams, uuid.UUID, error) {
	var p dpPolicyParams
	if err := json.Unmarshal(emptyArgs(args), &p); err != nil {
		return p, uuid.Nil, err
	}
	s := strings.TrimSpace(p.ID)
	if s == "" {
		s = strings.TrimSpace(p.DataProductID)
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return p, uuid.Nil, fmt.Errorf("id (data product UUID) required")
	}
	return p, id, nil
}

func dpPolicyResult(id uuid.UUID, key string, v any) (string, error) {
	out, err := json.Marshal(map[string]any{"data_product_id": id.String(), key: v})
	return string(out), err
}

func actionGetDPPii(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	_, id, err := parseDPPolicyArgs(args)
	if err != nil {
		return "", err
	}
	entries, err := dataproducts.GetDPMergedPII(ctx, db.Pool, queries, id)
	if err != nil {
		return "", err
	}
	return dpPolicyResult(id, "entries", entries)
}

func actionGetDPRls(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	_, id, err := parseDPPolicyArgs(args)
	if err != nil {
		return "", err
	}
	rules, err := dataproducts.GetDPRowRules(ctx, db.Pool, queries, id)
	if err != nil {
		return "", err
	}
	return dpPolicyResult(id, "rules", rules)
}

func actionSetDPPii(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	p, id, err := parseDPPolicyArgs(args)
	if err != nil {
		return "", err
	}
	if err := requireConfirm(p.Confirm, "data_products.pii.set"); err != nil {
		return "", err
	}
	if p.Entries == nil {
		return "", fmt.Errorf("entries required (use [] to clear)")
	}
	entries, err := dataproducts.SetDPRegistryPII(ctx, db.Pool, queries, id, *p.Entries, p.Merge)
	if err != nil {
		return "", err
	}
	return dpPolicyResult(id, "entries", entries)
}

func actionSetDPRls(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	p, id, err := parseDPPolicyArgs(args)
	if err != nil {
		return "", err
	}
	if err := requireConfirm(p.Confirm, "data_products.rls.set"); err != nil {
		return "", err
	}
	if p.Rules == nil {
		return "", fmt.Errorf("rules required (use [] to clear)")
	}
	rules, err := dataproducts.ReplaceDPRowRules(ctx, db.Pool, queries, id, *p.Rules)
	if err != nil {
		return "", err
	}
	return dpPolicyResult(id, "rules", rules)
}
