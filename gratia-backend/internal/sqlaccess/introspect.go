package sqlaccess

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"gratia/internal/datasources"

	"github.com/jackc/pgx/v5/pgxpool"
)

type IntrospectedColumn struct {
	Name          string `json:"name"`
	DataType      string `json:"data_type"`
	Nullable      bool   `json:"nullable"`
	PrimaryKey    bool   `json:"primary_key,omitempty"`
	Comment       string `json:"comment,omitempty"`
	ForeignKeyRef string `json:"foreign_key_ref,omitempty"`
	SuggestedPII  string `json:"suggested_pii,omitempty"`
	PIIType       string `json:"pii_type,omitempty"`
}

type IntrospectedRelation struct {
	Schema    string               `json:"schema"`
	Name      string               `json:"name"`
	Kind      string               `json:"kind"`
	Comment   string               `json:"comment,omitempty"`
	Columns   []IntrospectedColumn `json:"columns"`
	DependsOn []string             `json:"depends_on,omitempty"`
}

func (r IntrospectedRelation) Key() string {
	return strings.ToLower(r.Schema + "." + r.Name)
}

type IntrospectedSchema struct {
	Relations []IntrospectedRelation `json:"relations"`
}

func (s *IntrospectedSchema) ColumnMap() map[string][]string {
	out := map[string][]string{}
	if s == nil {
		return out
	}
	for _, r := range s.Relations {
		cols := make([]string, len(r.Columns))
		for i, c := range r.Columns {
			cols[i] = strings.ToLower(c.Name)
		}
		out[r.Key()] = cols
	}
	return out
}

func (s *IntrospectedSchema) RelationByKey(key string) (IntrospectedRelation, bool) {
	if s == nil {
		return IntrospectedRelation{}, false
	}
	k := strings.ToLower(strings.TrimSpace(key))
	for _, r := range s.Relations {
		if r.Key() == k {
			return r, true
		}
	}
	return IntrospectedRelation{}, false
}

// SuggestPIIHandling heuristically detects PII columns by name.
func SuggestPIIHandling(colName string) (piiType string, handling string) {
	c := strings.ToLower(strings.TrimSpace(colName))
	if c == "" {
		return "", ""
	}
	switch {
	case strings.Contains(c, "ssn") || strings.Contains(c, "national_id") || strings.Contains(c, "tax_id") ||
		c == "dni" || c == "nif" || c == "nie" || c == "cpf" || c == "curp" || strings.Contains(c, "passport"):
		return "national_id", "redact"
	case strings.Contains(c, "iban") || strings.Contains(c, "bank_account") || strings.Contains(c, "credit_card") || strings.Contains(c, "card_number"):
		return "financial_id", "redact"
	case strings.Contains(c, "email") || strings.Contains(c, "e_mail"):
		return "email", "mask"
	case strings.Contains(c, "phone") || strings.Contains(c, "mobile") || strings.Contains(c, "tel_num") || c == "telefono" || c == "tel":
		return "phone", "mask"
	case c == "dob" || strings.Contains(c, "date_of_birth") || strings.Contains(c, "birth_date") || strings.Contains(c, "fecha_nacimiento"):
		return "dob", "mask"
	case strings.Contains(c, "street") || strings.Contains(c, "home_address") || c == "address" || c == "direccion" ||
		strings.Contains(c, "postcode") || strings.Contains(c, "postal_code") || strings.Contains(c, "zip_code"):
		return "address", "mask"
	case strings.Contains(c, "ip_address") || c == "client_ip":
		return "ip_address", "mask"
	default:
		return "", ""
	}
}

func IntrospectPostgres(ctx context.Context, pool *pgxpool.Pool, schemas []string, includeViews bool) (*IntrospectedSchema, error) {
	var clean []string
	for _, s := range schemas {
		ns := strings.ToLower(strings.TrimSpace(s))
		if ns != "" && !datasources.IsForbiddenSystemSchema(ns) {
			clean = append(clean, ns)
		}
	}
	if len(clean) == 0 {
		return &IntrospectedSchema{}, nil
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin introspect tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SET TRANSACTION READ ONLY"); err != nil {
		return nil, err
	}
	_, _ = tx.Exec(ctx, "SET LOCAL statement_timeout = '5000ms'")

	relTypes := []string{"BASE TABLE"}
	if includeViews {
		relTypes = append(relTypes, "VIEW")
	}
	relMap := map[string]*IntrospectedRelation{}
	var order []string
	qTables := "SELECT t.table_schema, t.table_name, t.table_type, COALESCE(pg_catalog.obj_description(c.oid, 'pg_class'), '') " +
		"FROM information_schema.tables t " +
		"LEFT JOIN pg_catalog.pg_namespace n ON n.nspname = t.table_schema " +
		"LEFT JOIN pg_catalog.pg_class c ON c.relnamespace = n.oid AND c.relname = t.table_name " +
		"WHERE t.table_schema = ANY($1::text[]) AND t.table_type = ANY($2::text[]) " +
		"ORDER BY t.table_schema, t.table_name"
	rows, err := tx.Query(ctx, qTables, clean, relTypes)
	if err != nil {
		return nil, fmt.Errorf("introspect tables: %w", err)
	}
	for rows.Next() {
		var s, name, ttype, comment string
		if err := rows.Scan(&s, &name, &ttype, &comment); err != nil {
			rows.Close()
			return nil, err
		}
		kind := "table"
		if strings.EqualFold(ttype, "VIEW") {
			kind = "view"
		}
		key := strings.ToLower(s + "." + name)
		relMap[key] = &IntrospectedRelation{
			Schema:  strings.ToLower(s),
			Name:    strings.ToLower(name),
			Kind:    kind,
			Comment: strings.TrimSpace(comment),
		}
		order = append(order, key)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(order) == 0 {
		return &IntrospectedSchema{}, nil
	}

	pkSet := map[string]bool{}
	qPK := "SELECT kcu.table_schema, kcu.table_name, kcu.column_name " +
		"FROM information_schema.table_constraints tc " +
		"JOIN information_schema.key_column_usage kcu ON tc.constraint_name = kcu.constraint_name AND tc.table_schema = kcu.table_schema " +
		"WHERE tc.constraint_type = 'PRIMARY KEY' AND tc.table_schema = ANY($1::text[])"
	if pkRows, err := tx.Query(ctx, qPK, clean); err == nil {
		for pkRows.Next() {
			var s, t, c string
			if pkRows.Scan(&s, &t, &c) == nil {
				pkSet[strings.ToLower(s+"."+t+"."+c)] = true
			}
		}
		pkRows.Close()
	}

	fkMap := map[string]string{}
	qFK := "SELECT kcu.table_schema, kcu.table_name, kcu.column_name, ccu.table_schema, ccu.table_name, ccu.column_name " +
		"FROM information_schema.table_constraints tc " +
		"JOIN information_schema.key_column_usage kcu ON tc.constraint_name = kcu.constraint_name AND tc.table_schema = kcu.table_schema " +
		"JOIN information_schema.constraint_column_usage ccu ON ccu.constraint_name = tc.constraint_name AND ccu.constraint_schema = tc.constraint_schema " +
		"WHERE tc.constraint_type = 'FOREIGN KEY' AND tc.table_schema = ANY($1::text[])"
	if fkRows, err := tx.Query(ctx, qFK, clean); err == nil {
		for fkRows.Next() {
			var s, t, c, rs, rt, rc string
			if fkRows.Scan(&s, &t, &c, &rs, &rt, &rc) == nil {
				fkMap[strings.ToLower(s+"."+t+"."+c)] = strings.ToLower(rs + "." + rt + "." + rc)
			}
		}
		fkRows.Close()
	}

	qCols := "SELECT col.table_schema, col.table_name, col.column_name, col.data_type, col.is_nullable, " +
		"COALESCE(pg_catalog.col_description(c.oid, col.ordinal_position), '') " +
		"FROM information_schema.columns col " +
		"LEFT JOIN pg_catalog.pg_namespace n ON n.nspname = col.table_schema " +
		"LEFT JOIN pg_catalog.pg_class c ON c.relnamespace = n.oid AND c.relname = col.table_name " +
		"WHERE col.table_schema = ANY($1::text[]) ORDER BY col.table_schema, col.table_name, col.ordinal_position"
	colRows, err := tx.Query(ctx, qCols, clean)
	if err != nil {
		return nil, fmt.Errorf("introspect columns: %w", err)
	}
	for colRows.Next() {
		var s, t, c, dtype, nullable, comment string
		if err := colRows.Scan(&s, &t, &c, &dtype, &nullable, &comment); err != nil {
			colRows.Close()
			return nil, err
		}
		rel, ok := relMap[strings.ToLower(s+"."+t)]
		if !ok {
			continue
		}
		colKey := strings.ToLower(s + "." + t + "." + c)
		piiType, piiHandling := SuggestPIIHandling(c)
		rel.Columns = append(rel.Columns, IntrospectedColumn{
			Name:          strings.ToLower(c),
			DataType:      dtype,
			Nullable:      strings.EqualFold(nullable, "YES"),
			PrimaryKey:    pkSet[colKey],
			Comment:       strings.TrimSpace(comment),
			ForeignKeyRef: fkMap[colKey],
			SuggestedPII:  piiHandling,
			PIIType:       piiType,
		})
	}
	colRows.Close()
	if err := colRows.Err(); err != nil {
		return nil, err
	}

	if includeViews {
		qDep := "SELECT DISTINCT vn.nspname, v.relname, bn.nspname, b.relname " +
			"FROM pg_catalog.pg_class v " +
			"JOIN pg_catalog.pg_namespace vn ON vn.oid = v.relnamespace " +
			"JOIN pg_catalog.pg_rewrite r ON r.ev_class = v.oid " +
			"JOIN pg_catalog.pg_depend d ON d.objid = r.oid " +
			"JOIN pg_catalog.pg_class b ON b.oid = d.refobjid " +
			"JOIN pg_catalog.pg_namespace bn ON bn.oid = b.relnamespace " +
			"WHERE v.relkind = 'v' AND vn.nspname = ANY($1::text[]) AND b.relkind IN ('r','p','v','m') AND b.oid <> v.oid " +
			"ORDER BY vn.nspname, v.relname, bn.nspname, b.relname"
		if depRows, err := tx.Query(ctx, qDep, clean); err == nil {
			for depRows.Next() {
				var vs, vn, bs, bn string
				if depRows.Scan(&vs, &vn, &bs, &bn) == nil {
					if rel, ok := relMap[strings.ToLower(vs+"."+vn)]; ok {
						rel.DependsOn = append(rel.DependsOn, strings.ToLower(bs+"."+bn))
					}
				}
			}
			depRows.Close()
		}
	}

	out := make([]IntrospectedRelation, 0, len(order))
	for _, k := range order {
		r := relMap[k]
		sort.Strings(r.DependsOn)
		out = append(out, *r)
	}
	return &IntrospectedSchema{Relations: out}, nil
}
