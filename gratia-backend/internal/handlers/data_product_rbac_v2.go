package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type rowRuleDTO struct {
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

// GetDataProductRowRules GET /api/v1/data-products/{id}/row-rules
func GetDataProductRowRules(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	dp, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !requireDPReadAccess(w, r, q, dp) {
		return
	}
	rules, err := dataproducts.LoadRowRules(ctx, db.Pool, dp.ID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/dp-row-rules-get", err)
		return
	}
	items := enrichRowRules(ctx, q, rules)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data_product_id": dp.ID.String(), "rules": items})
}

// PutDataProductRowRules PUT /api/v1/data-products/{id}/row-rules
func PutDataProductRowRules(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	dp, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !requireDPReadAccess(w, r, q, dp) {
		return
	}
	var req struct {
		Rules []rowRuleDTO `json:"rules"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	schema, _ := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
	allowedCols := map[string]bool{"external_key": true}
	for _, f := range dataproducts.UserFieldsExcludingSystem(schema) {
		allowedCols[strings.ToLower(f.Name)] = true
	}

	type insertRule struct {
		subjectType string
		subjectID   *uuid.UUID
		col         string
		op          string
		val         *string
		valRef      *string
	}
	validated := make([]insertRule, 0, len(req.Rules))
	for i, rr := range req.Rules {
		st := strings.ToLower(strings.TrimSpace(rr.SubjectType))
		var sid *uuid.UUID
		switch st {
		case "any":
			if strings.TrimSpace(rr.SubjectID) != "" {
				httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("rule %d: subject_id must be empty for subject_type=any", i))
				return
			}
		case "user":
			u, err := resolveUserRef(ctx, q, rr.SubjectID, rr.Email)
			if err != nil {
				httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("rule %d: %v", i, err))
				return
			}
			sid = &u
		case "group":
			g, err := resolveGroupRef(ctx, q, rr.SubjectID, rr.Group)
			if err != nil {
				httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("rule %d: %v", i, err))
				return
			}
			sid = &g
		default:
			httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("rule %d: invalid subject_type %q", i, rr.SubjectType))
			return
		}
		col := strings.ToLower(strings.TrimSpace(rr.ColumnName))
		if col == "" || !allowedCols[col] {
			httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("rule %d: unknown column_name %q", i, rr.ColumnName))
			return
		}
		op := strings.ToLower(strings.TrimSpace(rr.Operator))
		if op != "eq" && op != "neq" && op != "in" {
			httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("rule %d: invalid operator %q", i, rr.Operator))
			return
		}
		hasVal := rr.Value != nil
		hasRef := rr.ValueRef != nil && strings.TrimSpace(*rr.ValueRef) != ""
		if hasVal == hasRef {
			httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("rule %d: specify exactly one of value or value_ref", i))
			return
		}
		var val, valRef *string
		if hasRef {
			ref := strings.TrimSpace(*rr.ValueRef)
			if ref != "$user.email" && ref != "$user.id" && ref != "$user.groups" {
				httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("rule %d: invalid value_ref %q", i, ref))
				return
			}
			valRef = &ref
		} else {
			v := *rr.Value
			val = &v
		}
		validated = append(validated, insertRule{subjectType: st, subjectID: sid, col: col, op: op, val: val, valRef: valRef})
	}

	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/dp-row-rules-put", err)
		return
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM gratia.data_product_row_rules WHERE data_product_id = $1`, dp.ID); err != nil {
		httpx.WriteInternalError(w, "handlers/dp-row-rules-put", err)
		return
	}
	for _, r := range validated {
		if _, err := tx.Exec(ctx, `
			INSERT INTO gratia.data_product_row_rules (data_product_id, subject_type, subject_id, column_name, operator, value, value_ref)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, dp.ID, r.subjectType, r.subjectID, r.col, r.op, r.val, r.valRef); err != nil {
			httpx.WriteInternalError(w, "handlers/dp-row-rules-put", err)
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.WriteInternalError(w, "handlers/dp-row-rules-put", err)
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action: "data_product.row_rules.update", ResourceType: "data_product",
		ResourceID: dp.ID.String(), Summary: "updated RLS row rules",
		Detail: map[string]any{"count": len(validated)},
	})
	rules, _ := dataproducts.LoadRowRules(ctx, db.Pool, dp.ID)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data_product_id": dp.ID.String(), "rules": enrichRowRules(ctx, q, rules)})
}

type piiEntryDTO struct {
	ColumnName       string   `json:"column_name"`
	PIIType          string   `json:"pii_type"`
	Handling         string   `json:"handling"`
	UnmaskGroups     []string `json:"unmask_groups"`
	UnmaskGroupNames []string `json:"unmask_group_names,omitempty"`
	Source           string   `json:"source,omitempty"`
}

// GetDataProductPII GET /api/v1/data-products/{id}/pii
func GetDataProductPII(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	dp, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !requireDPReadAccess(w, r, q, dp) {
		return
	}
	entries, err := mergedPIIEntriesDTO(ctx, q, dp)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/dp-pii-get", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data_product_id": dp.ID.String(), "entries": entries})
}

// PutDataProductPII PUT /api/v1/data-products/{id}/pii
func PutDataProductPII(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	dp, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !requireDPReadAccess(w, r, q, dp) {
		return
	}
	var req struct {
		Entries []piiEntryDTO `json:"entries"`
		Merge   bool          `json:"merge,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}

	type validatedPII struct {
		col          string
		piiType      string
		handling     string
		unmaskGroups []uuid.UUID
	}
	items := make([]validatedPII, 0, len(req.Entries))
	for i, e := range req.Entries {
		col := strings.ToLower(strings.TrimSpace(e.ColumnName))
		if col == "" {
			httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("entry %d: column_name required", i))
			return
		}
		handling := strings.ToLower(strings.TrimSpace(e.Handling))
		if !dataproducts.ValidPIIHandling(handling) {
			httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("entry %d: invalid handling %q", i, e.Handling))
			return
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
			gid, gerr := resolveGroupRef(ctx, q, rawG, rawG)
			if gerr != nil {
				httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("entry %d: %v", i, gerr))
				return
			}
			groups = append(groups, gid)
		}
		items = append(items, validatedPII{col: col, piiType: pt, handling: handling, unmaskGroups: groups})
	}

	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/dp-pii-put", err)
		return
	}
	defer tx.Rollback(ctx)
	if !req.Merge {
		if _, err := tx.Exec(ctx, `DELETE FROM gratia.pii_registry WHERE data_product_id = $1`, dp.ID); err != nil {
			httpx.WriteInternalError(w, "handlers/dp-pii-put", err)
			return
		}
	}
	for _, it := range items {
		if req.Merge {
			if _, err := tx.Exec(ctx, `DELETE FROM gratia.pii_registry WHERE data_product_id = $1 AND lower(column_name) = $2`, dp.ID, it.col); err != nil {
				httpx.WriteInternalError(w, "handlers/dp-pii-put", err)
				return
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO gratia.pii_registry (data_product_id, column_name, pii_type, detected_by, confidence, handling, unmask_groups)
			VALUES ($1, $2, $3, 'manual', 1.0, $4, $5)
		`, dp.ID, it.col, it.piiType, it.handling, it.unmaskGroups); err != nil {
			httpx.WriteInternalError(w, "handlers/dp-pii-put", err)
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.WriteInternalError(w, "handlers/dp-pii-put", err)
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action: "data_product.pii.update", ResourceType: "data_product",
		ResourceID: dp.ID.String(), Summary: "updated PII registry policy",
		Detail: map[string]any{"count": len(items), "merge": req.Merge},
	})
	entries, _ := mergedPIIEntriesDTO(ctx, q, dp)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data_product_id": dp.ID.String(), "entries": entries})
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

func resolveGroupRef(ctx context.Context, q *db.Queries, idStr, name string) (uuid.UUID, error) {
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

func enrichRowRules(ctx context.Context, q *db.Queries, rules []dataproducts.RowRule) []rowRuleDTO {
	groupNames := loadGroupNameMap(ctx, q)
	out := make([]rowRuleDTO, 0, len(rules))
	for _, r := range rules {
		dto := rowRuleDTO{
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

func mergedPIIEntriesDTO(ctx context.Context, q *db.Queries, dp db.GratiaDataProduct) ([]piiEntryDTO, error) {
	var knowledgeID *uuid.UUID
	if dp.KnowledgeID.Valid {
		k := dp.KnowledgeID.UUID
		knowledgeID = &k
	}
	reg, err := dataproducts.LoadPIIEntries(ctx, db.Pool, dp.ID, knowledgeID)
	if err != nil {
		return nil, err
	}
	schema, _ := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
	groupNames := loadGroupNameMap(ctx, q)

	byCol := map[string]*piiEntryDTO{}
	order := []string{}
	for _, f := range dataproducts.UserFieldsExcludingSystem(schema) {
		h := strings.ToLower(strings.TrimSpace(f.PIIHandling))
		if h == "" || h == "allow" {
			continue
		}
		col := strings.ToLower(f.Name)
		byCol[col] = &piiEntryDTO{ColumnName: col, PIIType: "schema", Handling: h, UnmaskGroups: []string{}, Source: "attribute_schema"}
		order = append(order, col)
	}
	for _, e := range reg {
		col := strings.ToLower(strings.TrimSpace(e.ColumnName))
		if col == "" {
			continue
		}
		dto, exists := byCol[col]
		if !exists {
			dto = &piiEntryDTO{ColumnName: col, PIIType: e.PIIType, Handling: e.Handling, UnmaskGroups: []string{}, Source: "pii_registry"}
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
	out := make([]piiEntryDTO, 0, len(order))
	for _, col := range order {
		out = append(out, *byCol[col])
	}
	return out, nil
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
