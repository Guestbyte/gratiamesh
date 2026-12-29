package dataproducts

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

func isPGIdent(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" || len(n) > 63 {
		return false
	}
	for i, r := range n {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_'
		if i == 0 && (r < 'a' || r > 'z') {
			return false
		}
		if !ok {
			return false
		}
	}
	return true
}

func quoteIdent(name string) (string, error) {
	n := strings.ToLower(strings.TrimSpace(name))
	if !isPGIdent(n) {
		return "", fmt.Errorf("invalid identifier %q", name)
	}
	return `"` + n + `"`, nil
}

func quoteConstraint(name string) string {
	n := strings.ToLower(name)
	var b strings.Builder
	for _, r := range n {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := b.String()
	if len(out) > 60 {
		out = out[:60]
	}
	if out == "" {
		out = "c"
	}
	return `"` + out + `"`
}

// CreateRecordsTable creates gratia_records.<rel> for a certified DP.
func CreateRecordsTable(ctx context.Context, pool *pgxpool.Pool, relation string, schema AttributeSchema) error {
	if pool == nil {
		return fmt.Errorf("ddl: nil pool")
	}
	rel, err := quoteIdent(relation)
	if err != nil {
		return err
	}
	cols := []string{
		"id UUID PRIMARY KEY DEFAULT gen_random_uuid()",
		"external_key TEXT NOT NULL",
		"document_id UUID",
		"source TEXT NOT NULL DEFAULT 'api'",
		"source_missing BOOLEAN NOT NULL DEFAULT false",
		"override_fields TEXT[] NOT NULL DEFAULT '{}'",
		"deleted_at TIMESTAMPTZ",
		"created_at TIMESTAMPTZ NOT NULL DEFAULT now()",
		"updated_at TIMESTAMPTZ NOT NULL DEFAULT now()",
		"created_by UUID",
	}
	for _, f := range UserFieldsExcludingSystem(schema) {
		_, pgType, err := NormalizeType(f.Type)
		if err != nil {
			return err
		}
		cname, err := quoteIdent(strings.ToLower(f.Name))
		if err != nil {
			return err
		}
		cols = append(cols, fmt.Sprintf("%s %s", cname, pgType))
	}
	sql := fmt.Sprintf(
		"CREATE TABLE IF NOT EXISTS gratia_records.%s (%s, CONSTRAINT %s UNIQUE (external_key))",
		rel, strings.Join(cols, ", "), quoteConstraint(relation+"_external_key_key"),
	)
	if _, err := pool.Exec(ctx, sql); err != nil {
		return fmt.Errorf("create records table: %w", err)
	}
	idxSQL, err := BuildRecordsIndexSQL(relation, schema)
	if err != nil {
		return err
	}
	for _, q := range idxSQL {
		if _, err := pool.Exec(ctx, q); err != nil {
			// pg_trgm may be unavailable in restricted Postgres environments; skip only gin_trgm_ops errors.
			if strings.Contains(q, "gin_trgm_ops") && strings.Contains(err.Error(), "gin_trgm_ops") {
				continue
			}
			return fmt.Errorf("create index: %w", err)
		}
	}
	return nil
}

// BuildRecordsIndexSQL returns the CREATE INDEX DDL statements for a DP records table.
func BuildRecordsIndexSQL(relation string, schema AttributeSchema) ([]string, error) {
	rel, err := quoteIdent(relation)
	if err != nil {
		return nil, err
	}
	idxSQL := []string{
		fmt.Sprintf("CREATE INDEX IF NOT EXISTS %s ON gratia_records.%s (document_id) WHERE document_id IS NOT NULL", quoteConstraint(relation+"_document_id_idx"), rel),
		fmt.Sprintf("CREATE INDEX IF NOT EXISTS %s ON gratia_records.%s (updated_at)", quoteConstraint(relation+"_updated_at_idx"), rel),
		fmt.Sprintf("CREATE INDEX IF NOT EXISTS %s ON gratia_records.%s (updated_at DESC, id DESC) WHERE deleted_at IS NULL", quoteConstraint(relation+"_alive_updated_id_idx"), rel),
		fmt.Sprintf("CREATE INDEX IF NOT EXISTS %s ON gratia_records.%s (external_key) WHERE deleted_at IS NULL", quoteConstraint(relation+"_alive_ek_idx"), rel),
	}
	for _, f := range UserFieldsExcludingSystem(schema) {
		lname := strings.ToLower(f.Name)
		cname, err := quoteIdent(lname)
		if err != nil {
			return nil, err
		}
		canon, _, _ := NormalizeType(f.Type)
		idx := strings.ToLower(strings.TrimSpace(f.Index))
		if f.Unique {
			idxSQL = append(idxSQL, fmt.Sprintf(
				"CREATE UNIQUE INDEX IF NOT EXISTS %s ON gratia_records.%s (%s) WHERE deleted_at IS NULL",
				quoteConstraint(relation+"_"+lname+"_uniq_idx"), rel, cname,
			))
		} else if idx == "btree" {
			idxSQL = append(idxSQL, fmt.Sprintf(
				"CREATE INDEX IF NOT EXISTS %s ON gratia_records.%s (%s) WHERE deleted_at IS NULL",
				quoteConstraint(relation+"_"+lname+"_idx"), rel, cname,
			))
		}
		if idx == "gin" && canon == "jsonb" {
			idxSQL = append(idxSQL, fmt.Sprintf(
				"CREATE INDEX IF NOT EXISTS %s ON gratia_records.%s USING GIN (%s jsonb_path_ops) WHERE deleted_at IS NULL",
				quoteConstraint(relation+"_"+lname+"_gin_idx"), rel, cname,
			))
		}
		if idx == "trgm" && canon == "text" {
			idxSQL = append(idxSQL, fmt.Sprintf(
				"CREATE INDEX IF NOT EXISTS %s ON gratia_records.%s USING GIN (%s gin_trgm_ops) WHERE deleted_at IS NULL",
				quoteConstraint(relation+"_"+lname+"_trgm_idx"), rel, cname,
			))
		}
	}
	return idxSQL, nil
}

// EnsureRowRuleIndexes ensures partial B-tree indexes exist for columns referenced by RLS row rules.
func EnsureRowRuleIndexes(ctx context.Context, pool *pgxpool.Pool, relation string, cols []string) error {
	if pool == nil || strings.TrimSpace(relation) == "" {
		return nil
	}
	if i := strings.LastIndex(relation, "."); i >= 0 {
		relation = relation[i+1:]
	}
	rel, err := quoteIdent(relation)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, c := range cols {
		lc := strings.ToLower(strings.TrimSpace(c))
		if lc == "" || seen[lc] || lc == "external_key" {
			continue
		}
		seen[lc] = true
		cname, err := quoteIdent(lc)
		if err != nil {
			continue
		}
		q := fmt.Sprintf(
			"CREATE INDEX IF NOT EXISTS %s ON gratia_records.%s (%s) WHERE deleted_at IS NULL",
			quoteConstraint(relation+"_"+lc+"_rls_idx"), rel, cname,
		)
		if _, err := pool.Exec(ctx, q); err != nil {
			return fmt.Errorf("create rls index on %s: %w", lc, err)
		}
	}
	return nil
}

// AddColumn ALTER ADD for schema evolution.
func AddColumn(ctx context.Context, pool *pgxpool.Pool, relation, fieldName, fieldType string) error {
	rel, err := quoteIdent(relation)
	if err != nil {
		return err
	}
	cname, err := quoteIdent(strings.ToLower(fieldName))
	if err != nil {
		return err
	}
	_, pgType, err := NormalizeType(fieldType)
	if err != nil {
		return err
	}
	sql := fmt.Sprintf("ALTER TABLE gratia_records.%s ADD COLUMN IF NOT EXISTS %s %s", rel, cname, pgType)
	if _, err := pool.Exec(ctx, sql); err != nil {
		return fmt.Errorf("add column: %w", err)
	}
	return nil
}

// RenameColumn renames a user column on gratia_records.<relation>.
func RenameColumn(ctx context.Context, pool *pgxpool.Pool, relation, oldName, newName string) error {
	if pool == nil {
		return fmt.Errorf("ddl: nil pool")
	}
	rel, err := quoteIdent(relation)
	if err != nil {
		return err
	}
	oldL, newL := strings.ToLower(strings.TrimSpace(oldName)), strings.ToLower(strings.TrimSpace(newName))
	if _, sys := reservedSystemCols[oldL]; sys {
		return fmt.Errorf("cannot rename system column %q", oldName)
	}
	if _, sys := reservedSystemCols[newL]; sys {
		return fmt.Errorf("cannot rename to reserved system column %q", newName)
	}
	oldC, err := quoteIdent(oldL)
	if err != nil {
		return err
	}
	newC, err := quoteIdent(newL)
	if err != nil {
		return err
	}
	sql := fmt.Sprintf("ALTER TABLE gratia_records.%s RENAME COLUMN %s TO %s", rel, oldC, newC)
	if _, err := pool.Exec(ctx, sql); err != nil {
		return fmt.Errorf("rename column: %w", err)
	}
	return nil
}

// ChangeColumnType validates that every existing non-null value in active rows converts
// losslessly to newType, then alters the column type inside the same transaction.
func ChangeColumnType(ctx context.Context, pool *pgxpool.Pool, relation, fieldName, newType string) error {
	if pool == nil {
		return fmt.Errorf("ddl: nil pool")
	}
	rel, err := quoteIdent(relation)
	if err != nil {
		return err
	}
	colL := strings.ToLower(strings.TrimSpace(fieldName))
	if _, sys := reservedSystemCols[colL]; sys {
		return fmt.Errorf("cannot change type of system column %q", fieldName)
	}
	cname, err := quoteIdent(colL)
	if err != nil {
		return err
	}
	canon, pgType, err := NormalizeType(newType)
	if err != nil {
		return err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin type change tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Validate every existing non-null value on active rows before altering.
	rows, err := tx.Query(ctx, fmt.Sprintf("SELECT %s::text FROM gratia_records.%s WHERE deleted_at IS NULL AND %s IS NOT NULL", cname, rel, cname))
	if err != nil {
		return fmt.Errorf("scan column values: %w", err)
	}
	targetField := AttributeField{Name: colL, Type: canon}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			rows.Close()
			return fmt.Errorf("scan value: %w", err)
		}
		if _, err := CoerceFieldValue(targetField, raw); err != nil {
			rows.Close()
			return fmt.Errorf("cannot convert column %q to %s without data loss (value %q: %v)", colL, canon, raw, err)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate column values: %w", err)
	}
	rows.Close()

	var usingExpr string
	switch canon {
	case "text":
		usingExpr = fmt.Sprintf("%s::text", cname)
	case "jsonb":
		usingExpr = fmt.Sprintf("CASE WHEN %s IS NULL THEN NULL ELSE to_jsonb(%s) END", cname, cname)
	default:
		usingExpr = fmt.Sprintf("NULLIF(BTRIM(%s::text), '')::%s", cname, pgType)
	}
	alterSQL := fmt.Sprintf("ALTER TABLE gratia_records.%s ALTER COLUMN %s TYPE %s USING %s", rel, cname, pgType, usingExpr)
	if _, err := tx.Exec(ctx, alterSQL); err != nil {
		return fmt.Errorf("alter column type: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit type change: %w", err)
	}
	return nil
}

// DropColumn ALTER DROP — destructive.
func DropColumn(ctx context.Context, pool *pgxpool.Pool, relation, fieldName string) error {
	rel, err := quoteIdent(relation)
	if err != nil {
		return err
	}
	cname, err := quoteIdent(strings.ToLower(fieldName))
	if err != nil {
		return err
	}
	if _, sys := reservedSystemCols[strings.ToLower(fieldName)]; sys {
		return fmt.Errorf("cannot drop system column %q", fieldName)
	}
	sql := fmt.Sprintf("ALTER TABLE gratia_records.%s DROP COLUMN IF EXISTS %s", rel, cname)
	if _, err := pool.Exec(ctx, sql); err != nil {
		return fmt.Errorf("drop column: %w", err)
	}
	return nil
}

// RelationExists reports whether gratia_records.<relation> exists.
func RelationExists(ctx context.Context, pool *pgxpool.Pool, relation string) (bool, error) {
	var ok bool
	err := pool.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'gratia_records' AND table_name = $1)", relation).Scan(&ok)
	return ok, err
}
