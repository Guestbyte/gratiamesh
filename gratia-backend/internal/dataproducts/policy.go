package dataproducts

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/resourceacl"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Shared Data Product PII / RLS (row rules) policy management used by the HTTP
// handlers and the platform assistant tools, so both apply the same validation,
// transaction and error semantics.

var (
	ErrPolicyDPNotFound = errors.New("data product not found")
	ErrPolicyRestricted = errors.New("resource restricted")
)

// PolicyValidationError is a caller input error (HTTP 400).
type PolicyValidationError struct{ Msg string }

func (e *PolicyValidationError) Error() string { return e.Msg }

func invalidPolicy(format string, args ...any) error {
	return &PolicyValidationError{Msg: fmt.Sprintf(format, args...)}
}

type RowRuleDTO struct {
	ID          string  `json:"id,omitempty"`
	SubjectType string  `json:"subject_type"`
	SubjectID   string  `json:"subject_id,omitempty"`
	Email       string  `json:"email,omitempty"`
	Group       string  `json:"group,omitempty"`
	ColumnName  string  `json:"column_name"`
	Operator    string  `json:"operator"`
	Value       *string `json:"value,omitempty"`
	ValueRef    *string `json:"value_ref,omitempty"`
}

type PIIEntryDTO struct {
	ColumnName       string   `json:"column_name"`
	PIIType          string   `json:"pii_type"`
	Handling         string   `json:"handling"`
	UnmaskGroups     []string `json:"unmask_groups"`
	UnmaskGroupNames []string `json:"unmask_group_names,omitempty"`
	Source           string   `json:"source,omitempty"`
}

// LoadPolicyDP loads a data product and enforces the resource ACL visibility
// check the HTTP endpoints apply (requireDPReadAccess).
func LoadPolicyDP(ctx context.Context, q *db.Queries, id uuid.UUID) (db.GratiaDataProduct, error) {
	dp, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		return dp, ErrPolicyDPNotFound
	}
	owner := uuid.Nil
	if dp.OwnerUserID.Valid {
		owner = dp.OwnerUserID.UUID
	}
	ok, err := resourceacl.Visible(ctx, q, resourceacl.TypeDataProduct, dp.ID, owner)
	if err != nil {
		return dp, err
	}
	if !ok {
		return dp, ErrPolicyRestricted
	}
	return dp, nil
}

func resolveUserRef(ctx context.Context, q *db.Queries, idStr, email string) (uuid.UUID, error) {
	if s := strings.TrimSpace(idStr); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			return id, nil
		}
		if email == "" {
			email = s
		}
	}
	if email = strings.TrimSpace(email); email != "" {
		u, err := q.GetUserByEmail(ctx, email)
		if err != nil {
			return uuid.Nil, fmt.Errorf("unknown user %q", email)
		}
		return u.ID, nil
	}
	return uuid.Nil, fmt.Errorf("subject_id or email required for user rule")
}

func ResolveGroupRef(ctx context.Context, q *db.Queries, idStr, name string) (uuid.UUID, error) {
	if s := strings.TrimSpace(idStr); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			return id, nil
		}
		if name == "" {
			name = s
		}
	}
	if name = strings.TrimSpace(name); name != "" {
		g, err := q.GetUserGroupByName(ctx, name)
		if err != nil {
			return uuid.Nil, fmt.Errorf("unknown group %q", name)
		}
		return g.ID, nil
	}
	return uuid.Nil, fmt.Errorf("subject_id or group name required for group rule")
}

func loadGroupNameMap(ctx context.Context, q *db.Queries) map[uuid.UUID]string {
	out := map[uuid.UUID]string{}
	if groups, err := q.ListUserGroups(ctx); err == nil {
		for _, g := range groups {
			out[g.ID] = g.Name
		}
	}
	return out
}

func EnrichRowRules(ctx context.Context, q *db.Queries, rules []RowRule) []RowRuleDTO {
	groupNames := loadGroupNameMap(ctx, q)
	out := make([]RowRuleDTO, 0, len(rules))
	for _, r := range rules {
		dto := RowRuleDTO{
			ID:          r.ID.String(),
			SubjectType: r.SubjectType,
			ColumnName:  r.ColumnName,
			Operator:    r.Operator,
			Value:       r.Value,
			ValueRef:    r.ValueRef,
		}
		if r.SubjectID != nil {
			dto.SubjectID = r.SubjectID.String()
			switch r.SubjectType {
			case "user":
				if u, err := q.GetUserByID(ctx, *r.SubjectID); err == nil {
					dto.Email = u.Email
				}
			case "group":
				dto.Group = groupNames[*r.SubjectID]
			}
		}
		out = append(out, dto)
	}
	return out
}

// GetDPRowRules returns the RLS row rules of a data product.
func GetDPRowRules(ctx context.Context, pool *pgxpool.Pool, q *db.Queries, id uuid.UUID) ([]RowRuleDTO, error) {
	dp, err := LoadPolicyDP(ctx, q, id)
	if err != nil {
		return nil, err
	}
	rules, err := LoadRowRules(ctx, pool, dp.ID)
	if err != nil {
		return nil, err
	}
	return EnrichRowRules(ctx, q, rules), nil
}

type insertRule struct {
	subjectType string
	subjectID   *uuid.UUID
	col         string
	op          string
	val         *string
	valRef      *string
}

func validateRowRules(ctx context.Context, q *db.Queries, dp db.GratiaDataProduct, rules []RowRuleDTO) ([]insertRule, error) {
	schema, _ := ParseAttributeSchema(dp.AttributeSchema)
	allowedCols := map[string]bool{"external_key": true}
	for _, f := range UserFieldsExcludingSystem(schema) {
		allowedCols[strings.ToLower(f.Name)] = true
	}
	validated := make([]insertRule, 0, len(rules))
	for i, rr := range rules {
		st := strings.ToLower(strings.TrimSpace(rr.SubjectType))
		var sid *uuid.UUID
		switch st {
		case "any":
			if strings.TrimSpace(rr.SubjectID) != "" {
				return nil, invalidPolicy("rule %d: subject_id must be empty for subject_type=any", i)
			}
		case "user":
			u, err := resolveUserRef(ctx, q, rr.SubjectID, rr.Email)
			if err != nil {
				return nil, invalidPolicy("rule %d: %v", i, err)
			}
			sid = &u
		case "group":
			g, err := ResolveGroupRef(ctx, q, rr.SubjectID, rr.Group)
			if err != nil {
				return nil, invalidPolicy("rule %d: %v", i, err)
			}
			sid = &g
		default:
			return nil, invalidPolicy("rule %d: invalid subject_type %q", i, rr.SubjectType)
		}
		col := strings.ToLower(strings.TrimSpace(rr.ColumnName))
		if col == "" || !allowedCols[col] {
			return nil, invalidPolicy("rule %d: unknown column_name %q", i, rr.ColumnName)
		}
		op := strings.ToLower(strings.TrimSpace(rr.Operator))
		if op != "eq" && op != "neq" && op != "in" {
			return nil, invalidPolicy("rule %d: invalid operator %q", i, rr.Operator)
		}
		hasVal := rr.Value != nil
		hasRef := rr.ValueRef != nil && strings.TrimSpace(*rr.ValueRef) != ""
		if hasVal == hasRef {
			return nil, invalidPolicy("rule %d: specify exactly one of value or value_ref", i)
		}
		var val, valRef *string
		if hasRef {
			ref := strings.TrimSpace(*rr.ValueRef)
			if ref != "$user.email" && ref != "$user.id" && ref != "$user.groups" {
				return nil, invalidPolicy("rule %d: invalid value_ref %q", i, ref)
			}
			valRef = &ref
		} else {
			v := *rr.Value
			val = &v
		}
		validated = append(validated, insertRule{subjectType: st, subjectID: sid, col: col, op: op, val: val, valRef: valRef})
	}
	return validated, nil
}

// ReplaceDPRowRules validates and atomically replaces the RLS row rules of a
// data product, records the audit event and returns the stored rules.
func ReplaceDPRowRules(ctx context.Context, pool *pgxpool.Pool, q *db.Queries, id uuid.UUID, rules []RowRuleDTO) ([]RowRuleDTO, error) {
	dp, err := LoadPolicyDP(ctx, q, id)
	if err != nil {
		return nil, err
	}
	validated, err := validateRowRules(ctx, q, dp, rules)
	if err != nil {
		return nil, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM gratia.data_product_row_rules WHERE data_product_id = $1`, dp.ID); err != nil {
		return nil, err
	}
	for _, r := range validated {
		if _, err := tx.Exec(ctx, `
			INSERT INTO gratia.data_product_row_rules (data_product_id, subject_type, subject_id, column_name, operator, value, value_ref)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, dp.ID, r.subjectType, r.subjectID, r.col, r.op, r.val, r.valRef); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	if dp.RecordsRelation.Valid && dp.RecordsRelation.String != "" && len(validated) > 0 {
		rlsCols := make([]string, 0, len(validated))
		for _, r := range validated {
			rlsCols = append(rlsCols, r.col)
		}
		_ = EnsureRowRuleIndexes(ctx, pool, dp.RecordsRelation.String, rlsCols)
	}
	audit.Record(ctx, q, audit.Event{
		Action: "data_product.row_rules.update", ResourceType: "data_product",
		ResourceID: dp.ID.String(), Summary: "updated RLS row rules",
		Detail: map[string]any{"count": len(validated)},
	})
	stored, _ := LoadRowRules(ctx, pool, dp.ID)
	return EnrichRowRules(ctx, q, stored), nil
}

func mergedPIIEntriesDTO(ctx context.Context, pool *pgxpool.Pool, q *db.Queries, dp db.GratiaDataProduct) ([]PIIEntryDTO, error) {
	var knowledgeID *uuid.UUID
	if dp.KnowledgeID.Valid {
		k := dp.KnowledgeID.UUID
		knowledgeID = &k
	}
	reg, err := LoadPIIEntries(ctx, pool, dp.ID, knowledgeID)
	if err != nil {
		return nil, err
	}
	schema, _ := ParseAttributeSchema(dp.AttributeSchema)
	groupNames := loadGroupNameMap(ctx, q)

	byCol := map[string]*PIIEntryDTO{}
	order := []string{}
	for _, f := range UserFieldsExcludingSystem(schema) {
		h := strings.ToLower(strings.TrimSpace(f.PIIHandling))
		if h == "" || h == "allow" {
			continue
		}
		col := strings.ToLower(f.Name)
		byCol[col] = &PIIEntryDTO{ColumnName: col, PIIType: "schema", Handling: h, UnmaskGroups: []string{}, Source: "attribute_schema"}
		order = append(order, col)
	}
	for _, e := range reg {
		col := strings.ToLower(strings.TrimSpace(e.ColumnName))
		if col == "" {
			continue
		}
		dto, exists := byCol[col]
		if !exists {
			dto = &PIIEntryDTO{ColumnName: col, PIIType: e.PIIType, Handling: e.Handling, UnmaskGroups: []string{}, Source: "pii_registry"}
			byCol[col] = dto
			order = append(order, col)
		} else {
			dto.PIIType = e.PIIType
			dto.Handling = e.Handling
			dto.Source = "pii_registry"
		}
		seen := map[string]bool{}
		for _, s := range dto.UnmaskGroups {
			seen[s] = true
		}
		for _, gid := range e.UnmaskGroups {
			s := gid.String()
			if seen[s] {
				continue
			}
			seen[s] = true
			dto.UnmaskGroups = append(dto.UnmaskGroups, s)
			if name := groupNames[gid]; name != "" {
				dto.UnmaskGroupNames = append(dto.UnmaskGroupNames, name)
			}
		}
	}
	out := make([]PIIEntryDTO, 0, len(order))
	for _, col := range order {
		out = append(out, *byCol[col])
	}
	return out, nil
}

// GetDPMergedPII returns the effective PII policy (attribute_schema + pii_registry).
func GetDPMergedPII(ctx context.Context, pool *pgxpool.Pool, q *db.Queries, id uuid.UUID) ([]PIIEntryDTO, error) {
	dp, err := LoadPolicyDP(ctx, q, id)
	if err != nil {
		return nil, err
	}
	return mergedPIIEntriesDTO(ctx, pool, q, dp)
}

type validatedPII struct {
	col          string
	piiType      string
	handling     string
	unmaskGroups []uuid.UUID
}

func validatePIIEntries(ctx context.Context, q *db.Queries, entries []PIIEntryDTO) ([]validatedPII, error) {
	items := make([]validatedPII, 0, len(entries))
	for i, e := range entries {
		col := strings.ToLower(strings.TrimSpace(e.ColumnName))
		if col == "" {
			return nil, invalidPolicy("entry %d: column_name required", i)
		}
		handling := strings.ToLower(strings.TrimSpace(e.Handling))
		if !ValidPIIHandling(handling) {
			return nil, invalidPolicy("entry %d: invalid handling %q", i, e.Handling)
		}
		pt := strings.TrimSpace(e.PIIType)
		if pt == "" {
			pt = "custom"
		}
		groups := make([]uuid.UUID, 0, len(e.UnmaskGroups))
		for _, rawG := range e.UnmaskGroups {
			rawG = strings.TrimSpace(rawG)
			if rawG == "" {
				continue
			}
			gid, gerr := ResolveGroupRef(ctx, q, rawG, rawG)
			if gerr != nil {
				return nil, invalidPolicy("entry %d: %v", i, gerr)
			}
			groups = append(groups, gid)
		}
		items = append(items, validatedPII{col: col, piiType: pt, handling: handling, unmaskGroups: groups})
	}
	return items, nil
}

// SetDPRegistryPII validates and writes pii_registry entries (replace all, or
// per-column when merge is true), records the audit event and returns the
// effective PII policy.
func SetDPRegistryPII(ctx context.Context, pool *pgxpool.Pool, q *db.Queries, id uuid.UUID, entries []PIIEntryDTO, merge bool) ([]PIIEntryDTO, error) {
	dp, err := LoadPolicyDP(ctx, q, id)
	if err != nil {
		return nil, err
	}
	items, err := validatePIIEntries(ctx, q, entries)
	if err != nil {
		return nil, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if !merge {
		if _, err := tx.Exec(ctx, `DELETE FROM gratia.pii_registry WHERE data_product_id = $1`, dp.ID); err != nil {
			return nil, err
		}
	}
	for _, it := range items {
		if merge {
			if _, err := tx.Exec(ctx, `DELETE FROM gratia.pii_registry WHERE data_product_id = $1 AND lower(column_name) = $2`, dp.ID, it.col); err != nil {
				return nil, err
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO gratia.pii_registry (data_product_id, column_name, pii_type, detected_by, confidence, handling, unmask_groups)
			VALUES ($1, $2, $3, 'manual', 1.0, $4, $5)
		`, dp.ID, it.col, it.piiType, it.handling, it.unmaskGroups); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	audit.Record(ctx, q, audit.Event{
		Action: "data_product.pii.update", ResourceType: "data_product",
		ResourceID: dp.ID.String(), Summary: "updated PII registry policy",
		Detail: map[string]any{"count": len(items), "merge": merge},
	})
	return mergedPIIEntriesDTO(ctx, pool, q, dp)
}
