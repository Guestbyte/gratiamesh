package dataproducts

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

var recordSelectCols = []string{"id", "external_key", "document_id", "source", "source_missing", "override_fields", "deleted_at", "created_at", "updated_at", "created_by"}

var recordMetaCols = map[string]bool{
	"document_id": true, "source": true, "source_missing": true, "override_fields": true,
	"deleted_at": true, "created_at": true, "updated_at": true, "created_by": true,
}

// recordWhere builds WHERE for filters (equality on ::text) and search (ILIKE over user columns).
// ponytail: unknown filter columns are ignored unless strict (legacy HTTP list behavior).
func (s RecordStore) recordWhere(filters map[string]string, search string, includeDeleted, strict bool) (string, []any, error) {
	userCols := s.userColNames()
	known := map[string]bool{"external_key": true, "source": true, "document_id": true}
	for _, c := range userCols {
		known[c] = true
	}
	var args []any
	var where []string
	if !includeDeleted {
		where = append(where, "deleted_at IS NULL")
	}
	for k, v := range filters {
		kn := strings.ToLower(strings.TrimSpace(k))
		if !known[kn] || !isPGIdent(kn) {
			if strict {
				return "", nil, fmt.Errorf("unknown filter column %q (use list_certified_objects to see columns)", k)
			}
			continue
		}
		if s.Scope.IsMasked(kn) {
			return "", nil, fmt.Errorf("%w: %s", ErrMaskedColumnQuery, kn)
		}
		qi, _ := quoteIdent(kn)
		args = append(args, v)
		where = append(where, fmt.Sprintf("%s::text = $%d", qi, len(args)))
	}
	if search = strings.TrimSpace(search); search != "" {
		esc := strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(search)
		var ors []string
		argIdx := len(args) + 1
		for _, c := range append([]string{"external_key"}, userCols...) {
			if s.Scope.IsMasked(c) {
				continue
			}
			qi, err := quoteIdent(c)
			if err != nil {
				continue
			}
			ors = append(ors, fmt.Sprintf("%s::text ILIKE $%d", qi, argIdx))
		}
		if len(ors) == 0 {
			where = append(where, "FALSE")
		} else {
			args = append(args, "%"+esc+"%")
			where = append(where, "("+strings.Join(ors, " OR ")+")")
		}
	}
	if rlsSQL, rlsArgs := s.Scope.WhereSQL(len(args) + 1); rlsSQL != "" {
		where = append(where, rlsSQL)
		args = append(args, rlsArgs...)
	}
	if len(where) == 0 {
		return "", args, nil
	}
	return " WHERE " + strings.Join(where, " AND "), args, nil
}

// ListRecordsPage lists non-deleted rows with strict filters, search, offset and the real total.
func (s RecordStore) ListRecordsPage(ctx context.Context, limit, offset int, filters map[string]string, search string) ([]map[string]any, int64, error) {
	tbl, err := s.table()
	if err != nil {
		return nil, 0, err
	}
	if offset < 0 {
		offset = 0
	}
	where, args, err := s.recordWhere(filters, search, false, true)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := s.Pool.QueryRow(ctx, "SELECT count(*) FROM "+tbl+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count records: %w", err)
	}
	cols := append(append([]string{}, recordSelectCols...), s.userColNames()...)
	sql := fmt.Sprintf("SELECT %s FROM %s%s ORDER BY updated_at DESC LIMIT $%d OFFSET $%d", joinQuoted(cols), tbl, where, len(args)+1, len(args)+2)
	rows, err := s.Pool.Query(ctx, sql, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list records: %w", err)
	}
	defer rows.Close()
	out, err := scanRecordMaps(rows, cols)
	if err != nil {
		return nil, 0, err
	}
	return s.Scope.MaskRecords(out), total, nil
}

// CompactRecord keeps id, external_key and business columns (or only the requested fields).
func CompactRecord(row map[string]any, fields []string, includeMetadata bool) (map[string]any, error) {
	out := map[string]any{}
	for _, k := range []string{"id", "external_key"} {
		if v, ok := row[k]; ok {
			out[k] = v
		}
	}
	if len(fields) == 0 {
		for k, v := range row {
			if !recordMetaCols[k] {
				out[k] = v
			}
		}
	}
	for _, f := range fields {
		fn := strings.ToLower(strings.TrimSpace(f))
		v, ok := row[fn]
		if !ok {
			return nil, fmt.Errorf("unknown field %q", f)
		}
		out[fn] = v
	}
	if includeMetadata {
		for k := range recordMetaCols {
			if v, ok := row[k]; ok {
				out[k] = v
			}
		}
	}
	return out, nil
}

// GetRecordByKey is GetRecord plus, when the schema has a single-column natural_key,
// a case-insensitive match on that column.
func (s RecordStore) GetRecordByKey(ctx context.Context, idOrKey string, includeDeleted bool) (map[string]any, error) {
	row, err := s.GetRecord(ctx, idOrKey, includeDeleted)
	if err != pgx.ErrNoRows || len(s.Schema.NaturalKey) != 1 {
		return row, err
	}
	nk := strings.ToLower(strings.TrimSpace(s.Schema.NaturalKey[0]))
	if !isPGIdent(nk) || !containsStr(s.userColNames(), nk) || s.Scope.IsMasked(nk) {
		return nil, err
	}
	tbl, terr := s.table()
	if terr != nil {
		return nil, terr
	}
	qi, _ := quoteIdent(nk)
	where := fmt.Sprintf("lower(%s::text) = lower($1)", qi)
	if !includeDeleted {
		where += " AND deleted_at IS NULL"
	}
	args := []any{idOrKey}
	if rlsSQL, rlsArgs := s.Scope.WhereSQL(2); rlsSQL != "" {
		where += " AND " + rlsSQL
		args = append(args, rlsArgs...)
	}
	cols := append(append([]string{}, recordSelectCols...), s.userColNames()...)
	rows, qerr := s.Pool.Query(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE %s ORDER BY updated_at DESC LIMIT 1", joinQuoted(cols), tbl, where), args...)
	if qerr != nil {
		return nil, qerr
	}
	defer rows.Close()
	list, qerr := scanRecordMaps(rows, cols)
	if qerr != nil {
		return nil, qerr
	}
	if len(list) == 0 {
		return nil, pgx.ErrNoRows
	}
	return s.Scope.MaskRecord(list[0]), nil
}

func containsStr(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// numericText parses a numeric-looking text value (currency symbols, spaces and
// thousands separators stripped); non-numeric text becomes NULL instead of erroring.
const numericText = `CASE WHEN regexp_replace(%s::text, '[^0-9.-]', '', 'g') ~ '^-?[0-9]+(\.[0-9]+)?$' THEN regexp_replace(%s::text, '[^0-9.-]', '', 'g')::double precision END`

// AggregateRecords runs count|sum|avg|min|max, optionally grouped, over non-deleted rows.
// Without groupBy it returns one row {"value": v}; otherwise rows {"group": g, "value": v}.
func (s RecordStore) AggregateRecords(ctx context.Context, op, field, groupBy string, filters map[string]string, search string, limit int) ([]map[string]any, error) {
	tbl, err := s.table()
	if err != nil {
		return nil, err
	}
	op = strings.ToLower(strings.TrimSpace(op))
	if op == "" {
		op = "count"
	}
	switch op {
	case "count", "sum", "avg", "min", "max":
	default:
		return nil, fmt.Errorf("unsupported op %q (use count, sum, avg, min or max)", op)
	}
	userCols := s.userColNames()
	valueExpr := "count(*)"
	if op != "count" {
		fn := strings.ToLower(strings.TrimSpace(field))
		if !containsStr(userCols, fn) {
			return nil, fmt.Errorf("%s requires a valid field (use list_certified_objects to see columns)", op)
		}
		if s.Scope.IsMasked(fn) {
			return nil, fmt.Errorf("%w: %s", ErrMaskedColumnQuery, fn)
		}
		qi, _ := quoteIdent(fn)
		valueExpr = op + "(" + fmt.Sprintf(numericText, qi, qi) + ")"
		if op == "min" || op == "max" {
			for _, f := range s.Schema.Fields {
				if c, _, _ := NormalizeType(f.Type); strings.EqualFold(f.Name, fn) && (c == "date" || c == "timestamptz") {
					valueExpr = op + "(" + qi + ")"
				}
			}
		}
	}
	cols := []string{valueExpr + " AS value"}
	groupSQL := ""
	if groupBy = strings.ToLower(strings.TrimSpace(groupBy)); groupBy != "" {
		if !containsStr(userCols, groupBy) {
			return nil, fmt.Errorf("unknown group_by column %q", groupBy)
		}
		if s.Scope.IsMasked(groupBy) {
			return nil, fmt.Errorf("%w: %s", ErrMaskedColumnQuery, groupBy)
		}
		qi, _ := quoteIdent(groupBy)
		cols = append([]string{qi + `::text AS "group"`}, cols...)
		groupSQL = " GROUP BY " + qi
	}
	where, args, err := s.recordWhere(filters, search, false, true)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	args = append(args, limit)
	sql := fmt.Sprintf("SELECT %s FROM %s%s%s ORDER BY value DESC NULLS LAST LIMIT $%d", strings.Join(cols, ", "), tbl, where, groupSQL, len(args))
	rows, err := s.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("aggregate records: %w", err)
	}
	defer rows.Close()
	names := []string{"value"}
	if groupSQL != "" {
		names = []string{"group", "value"}
	}
	return scanRecordMaps(rows, names)
}
