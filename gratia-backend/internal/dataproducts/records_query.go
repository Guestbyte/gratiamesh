package dataproducts

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const readStatementTimeoutMS = "10000"

var recordSelectCols = []string{"id", "external_key", "document_id", "source", "source_missing", "override_fields", "deleted_at", "created_at", "updated_at", "created_by"}

var recordMetaCols = map[string]bool{
	"document_id": true, "source": true, "source_missing": true, "override_fields": true,
	"deleted_at": true, "created_at": true, "updated_at": true, "created_by": true,
}

// ListRecordsOpts configures ListRecordsKeyset (keyset cursor or legacy offset).
type ListRecordsOpts struct {
	Limit          int
	Offset         int
	Cursor         string
	Sort           string // "updated_desc" (default) | "updated_asc"
	Filters        map[string]string
	Search         string
	IncludeDeleted bool
	IncludeTotal   bool
	StrictFilters  bool
}

// ListRecordsPageResult is the paginated record list result.
type ListRecordsPageResult struct {
	Items      []map[string]any
	NextCursor string
	HasMore    bool
	Total      *int64
}

// EncodeRecordCursor encodes (updated_at, id) into an opaque base64url keyset cursor.
func EncodeRecordCursor(updatedAt time.Time, id string) string {
	raw := fmt.Sprintf("%d|%s", updatedAt.UTC().UnixNano(), id)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// DecodeRecordCursor decodes a keyset cursor produced by EncodeRecordCursor.
func DecodeRecordCursor(cursor string) (time.Time, uuid.UUID, error) {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(cursor))
	if err != nil {
		return time.Time{}, uuid.Nil, invalidValue("invalid cursor")
	}
	parts := strings.SplitN(string(b), "|", 2)
	if len(parts) != 2 {
		return time.Time{}, uuid.Nil, invalidValue("invalid cursor")
	}
	var nanos int64
	if _, err := fmt.Sscanf(parts[0], "%d", &nanos); err != nil {
		return time.Time{}, uuid.Nil, invalidValue("invalid cursor timestamp")
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return time.Time{}, uuid.Nil, invalidValue("invalid cursor id")
	}
	return time.Unix(0, nanos).UTC(), id, nil
}

func (s RecordStore) fieldMap() map[string]AttributeField {
	m := make(map[string]AttributeField, len(s.Schema.Fields))
	for _, f := range UserFieldsExcludingSystem(s.Schema) {
		m[strings.ToLower(f.Name)] = f
	}
	return m
}

// parseFilterOp splits an optional range suffix (__gt, __gte, __lt, __lte) from a filter key.
func parseFilterOp(key string) (col, op string) {
	k := strings.ToLower(strings.TrimSpace(key))
	for _, sfx := range []struct {
		s  string
		op string
	}{
		{"__gte", ">="},
		{"__lte", "<="},
		{"__gt", ">"},
		{"__lt", "<"},
	} {
		if strings.HasSuffix(k, sfx.s) {
			return strings.TrimSuffix(k, sfx.s), sfx.op
		}
	}
	return k, "="
}

// recordWhere builds typed WHERE predicates (no ::text cast on equality/range filters so B-tree indexes work)
// and ILIKE search over non-masked user columns.
func (s RecordStore) recordWhere(filters map[string]string, search string, includeDeleted, strict bool) (string, []any, error) {
	userCols := s.userColNames()
	fields := s.fieldMap()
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
		kn, op := parseFilterOp(k)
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
		var val any = v
		if kn == "document_id" {
			u, err := uuid.Parse(strings.TrimSpace(v))
			if err != nil {
				return "", nil, invalidValue("filter %q expects uuid", k)
			}
			val = u
		} else if f, ok := fields[kn]; ok {
			coerced, err := CoerceFilterValue(f, v)
			if err != nil {
				return "", nil, err
			}
			val = coerced
		}
		args = append(args, val)
		where = append(where, fmt.Sprintf("%s %s $%d", qi, op, len(args)))
	}
	if search = strings.TrimSpace(search); search != "" {
		esc := strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(search)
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

func (s RecordStore) runReadTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout = '"+readStatementTimeoutMS+"'"); err != nil {
		return err
	}
	return fn(tx)
}

// ListRecordsKeyset lists records using keyset pagination (or legacy offset when Offset > 0 and Cursor == ""),
// enforcing a 10s statement_timeout and optional count(*).
func (s RecordStore) ListRecordsKeyset(ctx context.Context, opts ListRecordsOpts) (ListRecordsPageResult, error) {
	tbl, err := s.table()
	if err != nil {
		return ListRecordsPageResult{}, err
	}
	limit := opts.Limit
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	offset := opts.Offset
	if offset < 0 {
		offset = 0
	}
	asc := strings.EqualFold(strings.TrimSpace(opts.Sort), "updated_asc")
	where, args, err := s.recordWhere(opts.Filters, opts.Search, opts.IncludeDeleted, opts.StrictFilters)
	if err != nil {
		return ListRecordsPageResult{}, err
	}

	var curTime time.Time
	var curID uuid.UUID
	hasCursor := strings.TrimSpace(opts.Cursor) != ""
	if hasCursor {
		curTime, curID, err = DecodeRecordCursor(opts.Cursor)
		if err != nil {
			return ListRecordsPageResult{}, err
		}
	}

	var res ListRecordsPageResult
	err = s.runReadTx(ctx, func(tx pgx.Tx) error {
		if opts.IncludeTotal {
			var total int64
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+tbl+where, args...).Scan(&total); err != nil {
				return fmt.Errorf("count records: %w", err)
			}
			res.Total = &total
		}

		qWhere := where
		qArgs := append([]any(nil), args...)
		if hasCursor {
			cmp := "<"
			if asc {
				cmp = ">"
			}
			pred := fmt.Sprintf("(updated_at, id) %s ($%d, $%d)", cmp, len(qArgs)+1, len(qArgs)+2)
			qArgs = append(qArgs, curTime, curID)
			if qWhere == "" {
				qWhere = " WHERE " + pred
			} else {
				qWhere += " AND " + pred
			}
		}

		orderDir := "DESC"
		if asc {
			orderDir = "ASC"
		}
		cols := append(append([]string{}, recordSelectCols...), s.userColNames()...)
		var sql string
		if !hasCursor && offset > 0 {
			sql = fmt.Sprintf("SELECT %s FROM %s%s ORDER BY updated_at %s, id %s LIMIT $%d OFFSET $%d",
				joinQuoted(cols), tbl, qWhere, orderDir, orderDir, len(qArgs)+1, len(qArgs)+2)
			qArgs = append(qArgs, limit+1, offset)
		} else {
			sql = fmt.Sprintf("SELECT %s FROM %s%s ORDER BY updated_at %s, id %s LIMIT $%d",
				joinQuoted(cols), tbl, qWhere, orderDir, orderDir, len(qArgs)+1)
			qArgs = append(qArgs, limit+1)
		}

		rows, err := tx.Query(ctx, sql, qArgs...)
		if err != nil {
			return fmt.Errorf("list records: %w", err)
		}
		defer rows.Close()
		out, err := scanRecordMaps(rows, cols)
		if err != nil {
			return err
		}
		if len(out) > limit {
			res.HasMore = true
			out = out[:limit]
		}
		if res.HasMore && len(out) > 0 {
			last := out[len(out)-1]
			if tsStr, ok := last["updated_at"].(string); ok {
				if ts, perr := time.Parse(time.RFC3339Nano, tsStr); perr == nil {
					if idStr, ok := last["id"].(string); ok {
						res.NextCursor = EncodeRecordCursor(ts, idStr)
					}
				}
			}
		}
		res.Items = s.Scope.MaskRecords(out)
		return nil
	})
	return res, err
}

// ListRecordsPage lists non-deleted rows with strict filters, search, offset and the real total.
func (s RecordStore) ListRecordsPage(ctx context.Context, limit, offset int, filters map[string]string, search string) ([]map[string]any, int64, error) {
	res, err := s.ListRecordsKeyset(ctx, ListRecordsOpts{
		Limit:         limit,
		Offset:        offset,
		Filters:       filters,
		Search:        search,
		IncludeTotal:  true,
		StrictFilters: true,
	})
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if res.Total != nil {
		total = *res.Total
	}
	return res.Items, total, nil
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
const numericText = "CASE WHEN regexp_replace(%s::text, '[^0-9.-]', '', 'g') ~ '^-?[0-9]+(\\.[0-9]+)?$' THEN regexp_replace(%s::text, '[^0-9.-]', '', 'g')::double precision END"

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
		cols = append([]string{qi + "::text AS \"group\""}, cols...)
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
	var out []map[string]any
	err = s.runReadTx(ctx, func(tx pgx.Tx) error {
		rows, qerr := tx.Query(ctx, sql, args...)
		if qerr != nil {
			return fmt.Errorf("aggregate records: %w", qerr)
		}
		defer rows.Close()
		names := []string{"value"}
		if groupSQL != "" {
			names = []string{"group", "value"}
		}
		var serr error
		out, serr = scanRecordMaps(rows, names)
		return serr
	})
	return out, err
}
