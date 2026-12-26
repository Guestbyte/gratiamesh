package dataproducts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)


// ErrPreconditionFailed is returned when If-Match does not match the current record ETag.
var ErrPreconditionFailed = errors.New("precondition_failed")

// ErrRecordDeleted is returned when PATCH targets a soft-deleted record.
var ErrRecordDeleted = errors.New("record_deleted")

// UpsertOpts configures strict validation, ETag optimistic locking, and soft-delete handling.
type UpsertOpts struct {
	IfMatch      string
	NoResurrect  bool
	StrictSchema bool
}

// RecordETag computes a strong ETag from the record's id and updated_at timestamp.
func RecordETag(row map[string]any) string {
	id, _ := row["id"].(string)
	updated, _ := row["updated_at"].(string)
	if id == "" && updated == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(id + "|" + updated))
	return fmt.Sprintf("\"%s\"", hex.EncodeToString(sum[:12]))
}

// ETagMatches reports whether an If-Match header value matches the current strong ETag.
func ETagMatches(ifMatch, current string) bool {
	ifMatch = strings.TrimSpace(ifMatch)
	if ifMatch == "" {
		return true
	}
	if ifMatch == "*" {
		return current != ""
	}
	for _, part := range strings.Split(ifMatch, ",") {
		p := strings.TrimSpace(part)
		if p == current {
			return true
		}
	}
	return false
}

// RecordStore reads/writes typed rows in gratia_records.<relation>.
type RecordStore struct {
	Pool     *pgxpool.Pool
	Relation string
	Schema   AttributeSchema
	Scope    *RecordScope
}

func (s RecordStore) table() (string, error) {
	rel, err := quoteIdent(s.Relation)
	if err != nil {
		return "", err
	}
	return "gratia_records." + rel, nil
}

func (s RecordStore) userColNames() []string {
	out := make([]string, 0, len(s.Schema.Fields))
	for _, f := range UserFieldsExcludingSystem(s.Schema) {
		out = append(out, strings.ToLower(f.Name))
	}
	return out
}

// ExternalKeyFromValues builds upsert key per plan: natural_key hash or document:index.
// Empty string when natural_key is set but all parts are blank (caller should skip).
func ExternalKeyFromValues(schema AttributeSchema, values map[string]any, documentID string, index int) string {
	return ExternalKeyFromValuesNormalized(schema, values, documentID, index, KeyNormalizeNone)
}

// ExternalKeyFromValuesNormalized builds the upsert key applying keyNormalize to each natural_key part.
func ExternalKeyFromValuesNormalized(schema AttributeSchema, values map[string]any, documentID string, index int, keyNormalize string) string {
	if len(schema.NaturalKey) > 0 {
		parts := make([]string, 0, len(schema.NaturalKey))
		anySet := false
		for _, k := range schema.NaturalKey {
			v := values[strings.ToLower(k)]
			if !isEmptyValue(v) {
				anySet = true
			}
			parts = append(parts, NormalizeNaturalKey(v, keyNormalize))
		}
		if !anySet {
			return ""
		}
		sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
		return "nk_" + hex.EncodeToString(sum[:16])
	}
	if documentID != "" {
		return fmt.Sprintf("%s:%d", documentID, index)
	}
	return uuid.NewString()
}

// ListRecords returns rows (excludes soft-deleted unless includeDeleted).
func (s RecordStore) ListRecords(ctx context.Context, limit, offset int, includeDeleted bool, filters map[string]string) ([]map[string]any, error) {
	res, err := s.ListRecordsKeyset(ctx, ListRecordsOpts{
		Limit:          limit,
		Offset:         offset,
		IncludeDeleted: includeDeleted,
		Filters:        filters,
	})
	if err != nil {
		return nil, err
	}
	return res.Items, nil
}

// GetRecord by id or external_key.
func (s RecordStore) GetRecord(ctx context.Context, idOrKey string, includeDeleted bool) (map[string]any, error) {
	row, err := s.getRecordInternal(ctx, idOrKey, includeDeleted, true)
	if err != nil {
		return nil, err
	}
	return s.Scope.MaskRecord(row), nil
}

type rowQueryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (s RecordStore) getRecordInternal(ctx context.Context, idOrKey string, includeDeleted, applyRLS bool) (map[string]any, error) {
	return s.getRecordInternalQ(ctx, s.Pool, idOrKey, includeDeleted, applyRLS, false)
}

func (s RecordStore) getRecordInternalQ(ctx context.Context, q rowQueryer, idOrKey string, includeDeleted, applyRLS, forUpdate bool) (map[string]any, error) {
	tbl, err := s.table()
	if err != nil {
		return nil, err
	}
	userCols := s.userColNames()
	selectCols := []string{"id", "external_key", "document_id", "source", "source_missing", "override_fields", "deleted_at", "created_at", "updated_at", "created_by"}
	selectCols = append(selectCols, userCols...)
	where := "(id::text = $1 OR external_key = $1)"
	if !includeDeleted {
		where += " AND deleted_at IS NULL"
	}
	args := []any{idOrKey}
	if applyRLS {
		if rlsSQL, rlsArgs := s.Scope.WhereSQL(2); rlsSQL != "" {
			where += " AND " + rlsSQL
			args = append(args, rlsArgs...)
		}
	}
	sql := fmt.Sprintf("SELECT %s FROM %s WHERE %s LIMIT 1", joinQuoted(selectCols), tbl, where)
	if forUpdate {
		sql += " FOR UPDATE"
	}
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list, err := scanRecordMaps(rows, selectCols)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, pgx.ErrNoRows
	}
	return list[0], nil
}

// UpsertRecord inserts or updates. writer=api|agent|ingest.
// Ingest skips columns listed in existing override_fields.
func (s RecordStore) UpsertRecord(ctx context.Context, externalKey string, values map[string]any, writer string, documentID *uuid.UUID, createdBy *uuid.UUID) (map[string]any, error) {
	return s.UpsertRecordWithOpts(ctx, externalKey, values, writer, documentID, createdBy, UpsertOpts{})
}

// UpsertRecordWithOpts runs a transactional upsert with PII masked-column write protection,
// optional strict attribute_schema validation, optional ETag If-Match locking, and RLS enforcement.
func (s RecordStore) UpsertRecordWithOpts(ctx context.Context, externalKey string, values map[string]any, writer string, documentID *uuid.UUID, createdBy *uuid.UUID, opts UpsertOpts) (map[string]any, error) {
	tbl, err := s.table()
	if err != nil {
		return nil, err
	}
	if externalKey == "" {
		return nil, invalidValue("external_key required")
	}
	if s.Pool == nil {
		return nil, fmt.Errorf("record store: nil pool")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin upsert tx: %w", err)
	}
	defer tx.Rollback(ctx)

	existing, err := s.getRecordInternalQ(ctx, tx, externalKey, true, false, true)
	if err != nil && err != pgx.ErrNoRows {
		return nil, err
	}
	if opts.NoResurrect && existing != nil && existing["deleted_at"] != nil {
		return nil, ErrRecordDeleted
	}
	if opts.IfMatch != "" {
		if existing == nil || !ETagMatches(opts.IfMatch, RecordETag(existing)) {
			return nil, ErrPreconditionFailed
		}
	}

	writeVals := values
	if opts.StrictSchema {
		writeVals, err = ValidateRecordValues(s.Schema, values, existing == nil)
		if err != nil {
			return nil, err
		}
	}

	if s.Scope != nil && s.Scope.HasRowRules {
		if existing != nil && !s.Scope.MatchesRow(existing, externalKey) {
			return nil, ErrRowForbidden
		}
		merged := map[string]any{}
		for k, v := range existing {
			merged[k] = v
		}
		for k, v := range writeVals {
			merged[k] = v
		}
		if !s.Scope.MatchesRow(merged, externalKey) {
			return nil, ErrRowForbidden
		}
	}
	// Block writes touching any column masked by PII policy (prevents masked round-trip overwrite).
	for k := range writeVals {
		kn := strings.ToLower(strings.TrimSpace(k))
		if s.Scope.IsMasked(kn) {
			return nil, fmt.Errorf("%w: %s", ErrMaskedColumnWrite, kn)
		}
	}

	userCols := s.userColNames()
	overrides := map[string]struct{}{}
	if existing != nil {
		if arr, ok := existing["override_fields"].([]string); ok {
			for _, o := range arr {
				overrides[o] = struct{}{}
			}
		} else if arr, ok := existing["override_fields"].([]any); ok {
			for _, o := range arr {
				if str, ok := o.(string); ok {
					overrides[str] = struct{}{}
				}
			}
		}
	}

	var id string
	if existing == nil {
		cols := []string{"external_key", "source", "created_by", "document_id"}
		args := []any{externalKey, writer, createdBy, documentID}
		for _, c := range userCols {
			cols = append(cols, c)
			args = append(args, writeVals[c])
		}
		placeholders := make([]string, len(args))
		for i := range args {
			placeholders[i] = fmt.Sprintf("$%d", i+1)
		}
		sql := fmt.Sprintf(
			"INSERT INTO %s (%s) VALUES (%s) RETURNING id::text",
			tbl, joinQuoted(cols), strings.Join(placeholders, ","),
		)
		if err := tx.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			return nil, fmt.Errorf("insert record: %w", err)
		}
	} else {
		setParts := []string{"updated_at = now()", "source = $1"}
		args := []any{writer}
		argN := 2
		newOverrides := overrides
		if writer == "api" || writer == "agent" {
			newOverrides = map[string]struct{}{}
			for k := range overrides {
				newOverrides[k] = struct{}{}
			}
			for _, c := range userCols {
				if _, has := writeVals[c]; has {
					newOverrides[c] = struct{}{}
				}
			}
		}
		for _, c := range userCols {
			v, has := writeVals[c]
			if !has {
				continue
			}
			if writer == "ingest" {
				if _, locked := overrides[c]; locked {
					continue
				}
				// Fill-empty: never wipe a cell with blank/null from extract.
				if isEmptyValue(v) {
					continue
				}
			}
			qi, _ := quoteIdent(c)
			setParts = append(setParts, fmt.Sprintf("%s = $%d", qi, argN))
			args = append(args, v)
			argN++
		}
		if documentID != nil && writer == "ingest" {
			setParts = append(setParts, fmt.Sprintf("document_id = $%d", argN))
			args = append(args, *documentID)
			argN++
			setParts = append(setParts, "source_missing = false")
		}
		ov := make([]string, 0, len(newOverrides))
		for k := range newOverrides {
			ov = append(ov, k)
		}
		setParts = append(setParts, fmt.Sprintf("override_fields = $%d", argN))
		args = append(args, ov)
		argN++
		if !opts.NoResurrect {
			setParts = append(setParts, "deleted_at = NULL")
		}
		args = append(args, externalKey)
		sql := fmt.Sprintf("UPDATE %s SET %s WHERE external_key = $%d RETURNING id::text", tbl, strings.Join(setParts, ", "), argN)
		if err := tx.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			return nil, fmt.Errorf("update record: %w", err)
		}
	}

	row, err := s.getRecordInternalQ(ctx, tx, id, true, true, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit upsert tx: %w", err)
	}
	return s.Scope.MaskRecord(row), nil
}

// IngestOpts configures RecordStore.UpsertRecordIngest for multi-KB links.
type IngestOpts struct {
	AllowedFields map[string]struct{} // nil = all user fields allowed
	EnrichOnly    bool                // true = never insert new rows or resurrect soft-deleted rows
	DryRun        bool                // true = compute action without writing to DB
}

// UpsertRecordIngest performs an ingest-scoped upsert enforcing target_fields, enrich_only,
// fill-empty, and override_fields. Returns "inserted" | "updated" | "skipped_no_match" | "unchanged".
func (s RecordStore) UpsertRecordIngest(ctx context.Context, externalKey string, values map[string]any, documentID *uuid.UUID, opts IngestOpts) (string, error) {
	tbl, err := s.table()
	if err != nil {
		return "", err
	}
	if externalKey == "" {
		return "", fmt.Errorf("external_key required")
	}
	existing, err := s.getRecordInternal(ctx, externalKey, true, false)
	if err != nil && err != pgx.ErrNoRows {
		return "", err
	}
	userCols := s.userColNames()

	if existing == nil {
		if opts.EnrichOnly {
			return "skipped_no_match", nil
		}
		if opts.DryRun {
			return "inserted", nil
		}
		cols := []string{"external_key", "source", "created_by", "document_id"}
		args := []any{externalKey, "ingest", nil, documentID}
		for _, c := range userCols {
			if opts.AllowedFields != nil {
				if _, ok := opts.AllowedFields[c]; !ok {
					continue
				}
			}
			cols = append(cols, c)
			args = append(args, values[c])
		}
		placeholders := make([]string, len(args))
		for i := range args {
			placeholders[i] = fmt.Sprintf("$%d", i+1)
		}
		sql := fmt.Sprintf(`INSERT INTO %s (%s) VALUES (%s)`, tbl, joinQuoted(cols), strings.Join(placeholders, ","))
		if _, err := s.Pool.Exec(ctx, sql, args...); err != nil {
			return "", fmt.Errorf("insert record: %w", err)
		}
		return "inserted", nil
	}

	if opts.EnrichOnly && existing["deleted_at"] != nil {
		return "skipped_no_match", nil
	}

	overrides := map[string]struct{}{}
	if arr, ok := existing["override_fields"].([]string); ok {
		for _, o := range arr {
			overrides[o] = struct{}{}
		}
	} else if arr, ok := existing["override_fields"].([]any); ok {
		for _, o := range arr {
			if str, ok := o.(string); ok {
				overrides[str] = struct{}{}
			}
		}
	}

	setParts := []string{`updated_at = now()`, `source = 'ingest'`}
	args := []any{}
	argN := 1
	wroteCol := false
	for _, c := range userCols {
		if opts.AllowedFields != nil {
			if _, ok := opts.AllowedFields[c]; !ok {
				continue
			}
		}
		v, has := values[c]
		if !has || isEmptyValue(v) {
			continue
		}
		if _, locked := overrides[c]; locked {
			continue
		}
		qi, _ := quoteIdent(c)
		setParts = append(setParts, fmt.Sprintf("%s = $%d", qi, argN))
		args = append(args, v)
		argN++
		wroteCol = true
	}
	reactivate := existing["deleted_at"] != nil && !opts.EnrichOnly
	if !wroteCol && !reactivate {
		return "unchanged", nil
	}
	if opts.DryRun {
		return "updated", nil
	}
	if documentID != nil {
		setParts = append(setParts, fmt.Sprintf("document_id = $%d", argN))
		args = append(args, *documentID)
		argN++
		setParts = append(setParts, "source_missing = false")
	}
	if reactivate {
		setParts = append(setParts, "deleted_at = NULL")
	}
	args = append(args, externalKey)
	sql := fmt.Sprintf(`UPDATE %s SET %s WHERE external_key = $%d`, tbl, strings.Join(setParts, ", "), argN)
	if _, err := s.Pool.Exec(ctx, sql, args...); err != nil {
		return "", fmt.Errorf("update record: %w", err)
	}
	return "updated", nil
}

// CountIncompleteRows returns the number of alive rows missing any required user field.
func (s RecordStore) CountIncompleteRows(ctx context.Context) (int64, error) {
	tbl, err := s.table()
	if err != nil {
		return 0, err
	}
	var checks []string
	for _, f := range UserFieldsExcludingSystem(s.Schema) {
		if !f.Required {
			continue
		}
		qi, qerr := quoteIdent(strings.ToLower(f.Name))
		if qerr != nil {
			continue
		}
		canon, _, _ := NormalizeType(f.Type)
		if canon == "text" {
			checks = append(checks, fmt.Sprintf("(%s IS NULL OR btrim(%s) = '')", qi, qi))
		} else {
			checks = append(checks, fmt.Sprintf("%s IS NULL", qi))
		}
	}
	if len(checks) == 0 {
		return 0, nil
	}
	var n int64
	sql := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE deleted_at IS NULL AND (%s)`, tbl, strings.Join(checks, " OR "))
	if err := s.Pool.QueryRow(ctx, sql).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}
// SoftDelete sets deleted_at.
func (s RecordStore) SoftDelete(ctx context.Context, idOrKey string) error {
	tbl, err := s.table()
	if err != nil {
		return err
	}
	where := "(id::text = $1 OR external_key = $1) AND deleted_at IS NULL"
	args := []any{idOrKey}
	if rlsSQL, rlsArgs := s.Scope.WhereSQL(2); rlsSQL != "" {
		where += " AND " + rlsSQL
		args = append(args, rlsArgs...)
	}
	tag, err := s.Pool.Exec(ctx,
		fmt.Sprintf(`UPDATE %s SET deleted_at = now(), updated_at = now() WHERE %s`, tbl, where),
		args...,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// ClearOverrides removes override locks (optionally for specific fields).
func (s RecordStore) ClearOverrides(ctx context.Context, idOrKey string, fields []string) error {
	row, err := s.GetRecord(ctx, idOrKey, true)
	if err != nil {
		return err
	}
	tbl, err := s.table()
	if err != nil {
		return err
	}
	var next []string
	if len(fields) == 0 {
		next = []string{}
	} else {
		remove := map[string]struct{}{}
		for _, f := range fields {
			remove[strings.ToLower(f)] = struct{}{}
		}
		cur, _ := row["override_fields"].([]string)
		if cur == nil {
			if arr, ok := row["override_fields"].([]any); ok {
				for _, o := range arr {
					if str, ok := o.(string); ok {
						cur = append(cur, str)
					}
				}
			}
		}
		for _, o := range cur {
			if _, drop := remove[o]; !drop {
				next = append(next, o)
			}
		}
	}
	where := "(id::text = $2 OR external_key = $2)"
	args := []any{next, idOrKey}
	if rlsSQL, rlsArgs := s.Scope.WhereSQL(3); rlsSQL != "" {
		where += " AND " + rlsSQL
		args = append(args, rlsArgs...)
	}
	tag, err := s.Pool.Exec(ctx,
		fmt.Sprintf("UPDATE %s SET override_fields = $1, updated_at = now() WHERE %s", tbl, where),
		args...,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// MarkSourceMissing for document delete soft-orphan.
func (s RecordStore) MarkSourceMissing(ctx context.Context, documentID uuid.UUID) (int64, error) {
	tbl, err := s.table()
	if err != nil {
		return 0, err
	}
	tag, err := s.Pool.Exec(ctx,
		fmt.Sprintf(`UPDATE %s SET source_missing = true, updated_at = now() WHERE document_id = $1 AND deleted_at IS NULL`, tbl),
		documentID,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func joinQuoted(cols []string) string {
	parts := make([]string, len(cols))
	for i, c := range cols {
		qi, err := quoteIdent(c)
		if err != nil {
			parts[i] = c
			continue
		}
		parts[i] = qi
	}
	return strings.Join(parts, ", ")
}

func scanRecordMaps(rows pgx.Rows, cols []string) ([]map[string]any, error) {
	out := []map[string]any{}
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		m := map[string]any{}
		for i, c := range cols {
			if i >= len(vals) {
				break
			}
			m[c] = normalizeValue(vals[i])
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func isEmptyValue(v any) bool {
	if v == nil {
		return true
	}
	switch t := v.(type) {
	case string:
		s := strings.TrimSpace(t)
		return s == "" || s == "-" || s == "—" || s == "null"
	case []byte:
		return len(t) == 0
	case float64:
		return false
	default:
		return false
	}
}

func normalizeValue(v any) any {
	switch t := v.(type) {
	case time.Time:
		return t.UTC().Format(time.RFC3339Nano)
	case [16]byte:
		id, err := uuid.FromBytes(t[:])
		if err == nil {
			return id.String()
		}
		return t
	case uuid.UUID:
		return t.String()
	case []byte:
		var js any
		if json.Unmarshal(t, &js) == nil {
			return js
		}
		return string(t)
	default:
		return v
	}
}
