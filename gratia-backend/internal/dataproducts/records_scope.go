package dataproducts

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/rbac"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrRowForbidden is returned when an RLS policy rejects a write outside the caller's scope.
var ErrRowForbidden = errors.New("row access forbidden by RLS policy")

// ErrMaskedColumnQuery is returned when a query filters, groups, or aggregates on a masked PII column.
var ErrMaskedColumnQuery = errors.New("cannot filter, group, or aggregate by masked PII column")

// ErrMaskedColumnWrite is returned when a caller tries to write a column masked by PII policy.
var ErrMaskedColumnWrite = errors.New("masked_column_write_forbidden")

// RowRule is one declarative RLS rule from gratia.data_product_row_rules.
type RowRule struct {
	ID            uuid.UUID  `json:"id,omitempty"`
	DataProductID uuid.UUID  `json:"data_product_id,omitempty"`
	SubjectType   string     `json:"subject_type"`
	SubjectID     *uuid.UUID `json:"subject_id,omitempty"`
	ColumnName    string     `json:"column_name"`
	Operator      string     `json:"operator"`
	Value         *string    `json:"value,omitempty"`
	ValueRef      *string    `json:"value_ref,omitempty"`
}

// ResolvedRule is a compiled, validated RLS predicate for one column.
type ResolvedRule struct {
	Column   string
	Operator string // eq | neq | in
	Values   []string
}

// RecordScope enforces V2 row-level security and PII column masking on a RecordStore.
// A nil RecordScope means unrestricted (ingestion, materialization, or bypassed/unconfigured).
type RecordScope struct {
	HasRowRules  bool
	DenyAll      bool
	Rules        []ResolvedRule
	AppliedRules []RowRule
	MaskedCols   map[string]string // lowercase column_name -> mask | redact | block
}

// UserIdentity holds the caller attributes used to compile RLS and PII rules.
type UserIdentity struct {
	UserID   uuid.UUID
	Email    string
	GroupIDs map[uuid.UUID]bool
	Groups   []string // both group UUIDs and group names for $user.groups
}

// PIIEntry represents a merged/effective PII rule for a column.
type PIIEntry struct {
	ColumnName   string      `json:"column_name"`
	PIIType      string      `json:"pii_type"`
	Handling     string      `json:"handling"`
	UnmaskGroups []uuid.UUID `json:"unmask_groups"`
	Source       string      `json:"source,omitempty"`
}

func piiRank(h string) int {
	switch strings.ToLower(strings.TrimSpace(h)) {
	case "block":
		return 3
	case "redact":
		return 2
	case "mask":
		return 1
	default:
		return 0
	}
}

// ValidPIIHandling reports whether h is a valid pii_registry handling value.
func ValidPIIHandling(h string) bool {
	switch strings.ToLower(strings.TrimSpace(h)) {
	case "allow", "mask", "redact", "block":
		return true
	default:
		return false
	}
}

// CompileRecordScope builds a RecordScope purely from rules, PII entries, schema, and caller identity.
func CompileRecordScope(schema AttributeSchema, rowRules []RowRule, piiEntries []PIIEntry, user *UserIdentity) *RecordScope {
	allowedCols := map[string]bool{"external_key": true}
	for _, f := range UserFieldsExcludingSystem(schema) {
		allowedCols[strings.ToLower(f.Name)] = true
	}

	// Merge PII from attribute_schema + pii_registry (strictest handling wins).
	handlingByCol := map[string]string{}
	unmaskByCol := map[string]map[uuid.UUID]bool{}
	for _, f := range UserFieldsExcludingSystem(schema) {
		h := strings.ToLower(strings.TrimSpace(f.PIIHandling))
		if piiRank(h) > 0 {
			handlingByCol[strings.ToLower(f.Name)] = h
		}
	}
	for _, e := range piiEntries {
		col := strings.ToLower(strings.TrimSpace(e.ColumnName))
		if col == "" {
			continue
		}
		h := strings.ToLower(strings.TrimSpace(e.Handling))
		if piiRank(h) > piiRank(handlingByCol[col]) {
			handlingByCol[col] = h
		}
		if len(e.UnmaskGroups) > 0 {
			if unmaskByCol[col] == nil {
				unmaskByCol[col] = map[uuid.UUID]bool{}
			}
			for _, gid := range e.UnmaskGroups {
				unmaskByCol[col][gid] = true
			}
		}
	}

	maskedCols := map[string]string{}
	for col, h := range handlingByCol {
		if piiRank(h) == 0 {
			continue
		}
		unmasked := false
		if user != nil && len(unmaskByCol[col]) > 0 {
			for gid := range user.GroupIDs {
				if unmaskByCol[col][gid] {
					unmasked = true
					break
				}
			}
		}
		if !unmasked {
			maskedCols[col] = h
		}
	}

	if len(rowRules) == 0 && len(maskedCols) == 0 {
		return nil
	}

	scope := &RecordScope{
		HasRowRules: len(rowRules) > 0,
		MaskedCols:  maskedCols,
	}
	if !scope.HasRowRules {
		return scope
	}
	if user == nil || user.UserID == uuid.Nil {
		scope.DenyAll = true
		return scope
	}

	for _, r := range rowRules {
		switch r.SubjectType {
		case "any":
		case "user":
			if r.SubjectID == nil || *r.SubjectID != user.UserID {
				continue
			}
		case "group":
			if r.SubjectID == nil || !user.GroupIDs[*r.SubjectID] {
				continue
			}
		default:
			continue
		}

		col := strings.ToLower(strings.TrimSpace(r.ColumnName))
		if !isPGIdent(col) || !allowedCols[col] {
			continue
		}
		op := strings.ToLower(strings.TrimSpace(r.Operator))
		if op != "eq" && op != "neq" && op != "in" {
			continue
		}

		var vals []string
		if r.ValueRef != nil && strings.TrimSpace(*r.ValueRef) != "" {
			switch strings.TrimSpace(*r.ValueRef) {
			case "$user.email":
				if user.Email == "" {
					continue
				}
				vals = []string{user.Email}
			case "$user.id":
				vals = []string{user.UserID.String()}
			case "$user.groups":
				vals = append([]string(nil), user.Groups...)
				if op == "eq" {
					op = "in"
				}
			default:
				continue
			}
		} else if r.Value != nil {
			if op == "in" {
				for _, part := range strings.Split(*r.Value, ",") {
					if p := strings.TrimSpace(part); p != "" {
						vals = append(vals, p)
					}
				}
			} else {
				vals = []string{*r.Value}
			}
		} else {
			continue
		}

		scope.Rules = append(scope.Rules, ResolvedRule{
			Column:   col,
			Operator: op,
			Values:   vals,
		})
		scope.AppliedRules = append(scope.AppliedRules, r)
	}

	if len(scope.Rules) == 0 {
		scope.DenyAll = true
	}
	return scope
}

// BuildRecordScope loads RLS and PII rules for dp and compiles the scope for the caller in ctx.
// Returns nil when the caller bypasses (rbac.manage or dp owner) or when no V2 rules apply.
func BuildRecordScope(ctx context.Context, pool *pgxpool.Pool, q *db.Queries, dp db.GratiaDataProduct, schema AttributeSchema) (*RecordScope, error) {
	if pool == nil {
		return nil, nil
	}
	var uid uuid.UUID
	if raw, err := auth.CurrentUserID(ctx); err == nil {
		if parsed, perr := uuid.Parse(raw); perr == nil {
			uid = parsed
		}
	}
	if uid != uuid.Nil {
		if dp.OwnerUserID.Valid && dp.OwnerUserID.UUID == uid {
			return nil, nil
		}
		if q != nil {
			if ok, err := rbac.Shared(q).HasPermission(ctx, uid, "rbac.manage"); err == nil && ok {
				return nil, nil
			}
		}
	}

	rowRules, err := LoadRowRules(ctx, pool, dp.ID)
	if err != nil {
		return nil, err
	}
	var knowledgeID *uuid.UUID
	if dp.KnowledgeID.Valid {
		k := dp.KnowledgeID.UUID
		knowledgeID = &k
	}
	piiEntries, err := LoadPIIEntries(ctx, pool, dp.ID, knowledgeID)
	if err != nil {
		return nil, err
	}

	hasSchemaPII := false
	for _, f := range UserFieldsExcludingSystem(schema) {
		if piiRank(f.PIIHandling) > 0 {
			hasSchemaPII = true
			break
		}
	}
	if len(rowRules) == 0 && len(piiEntries) == 0 && !hasSchemaPII {
		return nil, nil
	}

	var ident *UserIdentity
	if uid != uuid.Nil && q != nil {
		ident = &UserIdentity{
			UserID:   uid,
			GroupIDs: map[uuid.UUID]bool{},
		}
		if u, uerr := q.GetUserByID(ctx, uid); uerr == nil {
			ident.Email = u.Email
		}
		if groups, gerr := q.ListGroupsForUser(ctx, uid); gerr == nil {
			for _, g := range groups {
				ident.GroupIDs[g.ID] = true
				ident.Groups = append(ident.Groups, g.ID.String())
				if g.Name != "" {
					ident.Groups = append(ident.Groups, g.Name)
				}
			}
		}
	}

	return CompileRecordScope(schema, rowRules, piiEntries, ident), nil
}

// LoadRowRules reads declarative RLS rules for a data product.
func LoadRowRules(ctx context.Context, pool *pgxpool.Pool, dpID uuid.UUID) ([]RowRule, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, data_product_id, subject_type, subject_id, column_name, operator, value, value_ref
		FROM gratia.data_product_row_rules
		WHERE data_product_id = $1
		ORDER BY created_at, id
	`, dpID)
	if err != nil {
		return nil, fmt.Errorf("load row rules: %w", err)
	}
	defer rows.Close()
	var out []RowRule
	for rows.Next() {
		var r RowRule
		if err := rows.Scan(&r.ID, &r.DataProductID, &r.SubjectType, &r.SubjectID, &r.ColumnName, &r.Operator, &r.Value, &r.ValueRef); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// LoadPIIEntries reads pii_registry rows for a data product (and optionally its linked knowledge).
func LoadPIIEntries(ctx context.Context, pool *pgxpool.Pool, dpID uuid.UUID, knowledgeID *uuid.UUID) ([]PIIEntry, error) {
	rows, err := pool.Query(ctx, `
		SELECT column_name, pii_type, handling, COALESCE(unmask_groups, '{}')
		FROM gratia.pii_registry
		WHERE data_product_id = $1 OR ($2::uuid IS NOT NULL AND knowledge_id = $2)
		ORDER BY column_name, created_at
	`, dpID, knowledgeID)
	if err != nil {
		return nil, fmt.Errorf("load pii registry: %w", err)
	}
	defer rows.Close()
	var out []PIIEntry
	for rows.Next() {
		var e PIIEntry
		if err := rows.Scan(&e.ColumnName, &e.PIIType, &e.Handling, &e.UnmaskGroups); err != nil {
			return nil, err
		}
		if e.UnmaskGroups == nil {
			e.UnmaskGroups = []uuid.UUID{}
		}
		e.Source = "pii_registry"
		out = append(out, e)
	}
	return out, rows.Err()
}

// WhereSQL compiles the RLS predicate with placeholders starting at $startArg.
// Returns ("", nil) when no RLS restriction applies.
func (s *RecordScope) WhereSQL(startArg int) (string, []any) {
	if s == nil || !s.HasRowRules {
		return "", nil
	}
	if s.DenyAll || len(s.Rules) == 0 {
		return "FALSE", nil
	}
	parts := make([]string, 0, len(s.Rules))
	args := make([]any, 0, len(s.Rules))
	argN := startArg
	for _, r := range s.Rules {
		qi, err := quoteIdent(r.Column)
		if err != nil {
			continue
		}
		switch r.Operator {
		case "eq":
			if len(r.Values) == 0 {
				parts = append(parts, "FALSE")
				continue
			}
			parts = append(parts, fmt.Sprintf("%s::text = $%d", qi, argN))
			args = append(args, r.Values[0])
			argN++
		case "neq":
			if len(r.Values) == 0 {
				parts = append(parts, "TRUE")
				continue
			}
			parts = append(parts, fmt.Sprintf("%s::text IS DISTINCT FROM $%d", qi, argN))
			args = append(args, r.Values[0])
			argN++
		case "in":
			if len(r.Values) == 0 {
				parts = append(parts, "FALSE")
				continue
			}
			parts = append(parts, fmt.Sprintf("%s::text = ANY($%d::text[])", qi, argN))
			args = append(args, r.Values)
			argN++
		}
	}
	if len(parts) == 0 {
		return "FALSE", nil
	}
	return "(" + strings.Join(parts, " OR ") + ")", args
}

// MatchesRow evaluates the compiled RLS rules in memory (used to guard writes).
func (s *RecordScope) MatchesRow(values map[string]any, externalKey string) bool {
	if s == nil || !s.HasRowRules {
		return true
	}
	if s.DenyAll || len(s.Rules) == 0 {
		return false
	}
	for _, r := range s.Rules {
		var raw any
		var exists bool
		if r.Column == "external_key" {
			raw, exists = externalKey, true
		} else {
			raw, exists = values[r.Column]
		}
		val, isNull := stringifyRowVal(raw, exists)
		switch r.Operator {
		case "eq":
			if !isNull && len(r.Values) > 0 && val == r.Values[0] {
				return true
			}
		case "neq":
			if len(r.Values) == 0 || isNull || val != r.Values[0] {
				return true
			}
		case "in":
			if !isNull && containsStr(r.Values, val) {
				return true
			}
		}
	}
	return false
}

func stringifyRowVal(v any, exists bool) (string, bool) {
	if !exists || v == nil {
		return "", true
	}
	switch t := v.(type) {
	case string:
		return t, false
	case time.Time:
		return t.UTC().Format(time.RFC3339Nano), false
	default:
		return fmt.Sprintf("%v", v), false
	}
}

// IsMasked reports whether col is restricted by PII policy for this caller.
func (s *RecordScope) IsMasked(col string) bool {
	if s == nil || len(s.MaskedCols) == 0 {
		return false
	}
	return s.MaskedCols[strings.ToLower(strings.TrimSpace(col))] != ""
}

// MaskRecord masks all restricted PII columns in row in place and returns it.
func (s *RecordScope) MaskRecord(row map[string]any) map[string]any {
	if s == nil || len(s.MaskedCols) == 0 || row == nil {
		return row
	}
	for col, handling := range s.MaskedCols {
		if v, ok := row[col]; ok && v != nil {
			row[col] = MaskValue(v, handling)
		}
	}
	return row
}

// MaskRecords masks all restricted PII columns across every row.
func (s *RecordScope) MaskRecords(rows []map[string]any) []map[string]any {
	if s == nil || len(s.MaskedCols) == 0 {
		return rows
	}
	for _, r := range rows {
		s.MaskRecord(r)
	}
	return rows
}

// MaskValue applies mask, redact, or block formatting to a non-nil value.
func MaskValue(v any, handling string) any {
	if v == nil {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(handling)) {
	case "redact", "block":
		return "[REDACTED]"
	case "mask":
		s := strings.TrimSpace(fmt.Sprintf("%v", v))
		if s == "" {
			return ""
		}
		if at := strings.IndexByte(s, '@'); at > 0 && at < len(s)-1 {
			local := []rune(s[:at])
			return string(local[0]) + "***@" + s[at+1:]
		}
		runes := []rune(s)
		if len(runes) <= 4 {
			return "***"
		}
		return "***" + string(runes[len(runes)-4:])
	default:
		return v
	}
}

var (
	// High-confidence structured PII patterns for unstructured document/RAG text when agent pii_policy=deny.
	reCodiceFiscale = regexp.MustCompile(`\b[A-Z]{6}\d{2}[A-Z]\d{2}[A-Z]\d{3}[A-Z]\b`)
	reUSSSN         = regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}\b`)
	reEmailPII      = regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`)
	reIBANPII       = regexp.MustCompile(`\b[A-Z]{2}\d{2}[A-Z0-9]{11,30}\b`)
)

// MaskTextPII masks high-confidence PII identifiers (Italian Codice Fiscale, SSN, email, IBAN)
// inside unstructured document chunks using the standard MaskValue(..., "mask") convention
// (last 4 characters visible, e.g. ***579X; emails as a***@domain).
func MaskTextPII(text string) string {
	if strings.TrimSpace(text) == "" {
		return text
	}
	maskMatch := func(m string) string {
		if s, ok := MaskValue(m, "mask").(string); ok {
			return s
		}
		return "***"
	}
	out := reCodiceFiscale.ReplaceAllStringFunc(text, maskMatch)
	out = reUSSSN.ReplaceAllStringFunc(out, maskMatch)
	out = reEmailPII.ReplaceAllStringFunc(out, maskMatch)
	out = reIBANPII.ReplaceAllStringFunc(out, maskMatch)
	return out
}

// ForceMaskPII ensures all PII columns declared in schema or gratia.pii_registry are masked
// in scope regardless of caller role (used when an agent has pii_policy=deny).
func ForceMaskPII(ctx context.Context, pool *pgxpool.Pool, dp db.GratiaDataProduct, schema AttributeSchema, scope *RecordScope) (*RecordScope, error) {
	handlingByCol := map[string]string{}
	for _, f := range UserFieldsExcludingSystem(schema) {
		if piiRank(f.PIIHandling) > 0 {
			handlingByCol[strings.ToLower(strings.TrimSpace(f.Name))] = strings.ToLower(strings.TrimSpace(f.PIIHandling))
		}
	}
	if pool != nil {
		var knowledgeID *uuid.UUID
		if dp.KnowledgeID.Valid {
			k := dp.KnowledgeID.UUID
			knowledgeID = &k
		}
		entries, err := LoadPIIEntries(ctx, pool, dp.ID, knowledgeID)
		if err != nil {
			return scope, err
		}
		for _, e := range entries {
			col := strings.ToLower(strings.TrimSpace(e.ColumnName))
			h := strings.ToLower(strings.TrimSpace(e.Handling))
			if col != "" && piiRank(h) > piiRank(handlingByCol[col]) {
				handlingByCol[col] = h
			}
		}
	}
	if len(handlingByCol) == 0 {
		return scope, nil
	}
	if scope == nil {
		scope = &RecordScope{MaskedCols: map[string]string{}}
	} else if scope.MaskedCols == nil {
		scope.MaskedCols = map[string]string{}
	}
	for col, h := range handlingByCol {
		if piiRank(h) > piiRank(scope.MaskedCols[col]) {
			scope.MaskedCols[col] = h
		}
	}
	return scope, nil
}
