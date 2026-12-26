package dataproducts

import (
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// SQLSourceConfig is stored in data_products.source_config when source_type = 'sql_query'.
type SQLSourceConfig struct {
	DatasourceID string   `json:"datasource_id"`
	Schema       string   `json:"schema"`
	Relation     string   `json:"relation"`
	RelationKind string   `json:"relation_kind"`
	DependsOn    []string `json:"depends_on,omitempty"`
}

func (c SQLSourceConfig) RelationKey() string {
	return strings.ToLower(strings.TrimSpace(c.Schema) + "." + strings.TrimSpace(c.Relation))
}

func (c SQLSourceConfig) DatasourceUUID() (uuid.UUID, error) {
	return uuid.Parse(strings.TrimSpace(c.DatasourceID))
}

func IsSQLDataProduct(dp db.GratiaDataProduct) bool {
	return strings.EqualFold(strings.TrimSpace(dp.SourceType), "sql_query")
}

func ParseSQLSourceConfig(dp db.GratiaDataProduct) (SQLSourceConfig, error) {
	if !IsSQLDataProduct(dp) {
		return SQLSourceConfig{}, fmt.Errorf("data product is not sql_query")
	}
	var cfg SQLSourceConfig
	if len(dp.SourceConfig) == 0 || json.Unmarshal(dp.SourceConfig, &cfg) != nil {
		return SQLSourceConfig{}, fmt.Errorf("invalid sql_query source_config")
	}
	cfg.Schema = strings.ToLower(strings.TrimSpace(cfg.Schema))
	cfg.Relation = strings.ToLower(strings.TrimSpace(cfg.Relation))
	if cfg.DatasourceID == "" || cfg.Schema == "" || cfg.Relation == "" {
		return SQLSourceConfig{}, fmt.Errorf("sql_query source_config missing datasource_id, schema, or relation")
	}
	if cfg.RelationKind == "" {
		cfg.RelationKind = "table"
	}
	return cfg, nil
}

func SQLProductKey(dsID uuid.UUID, schema, relation string) string {
	return fmt.Sprintf("sql:%s:%s.%s", dsID.String(), strings.ToLower(strings.TrimSpace(schema)), strings.ToLower(strings.TrimSpace(relation)))
}

type SQLColumnSpec struct {
	Name          string
	DataType      string
	Nullable      bool
	PrimaryKey    bool
	Comment       string
	ForeignKeyRef string
	SuggestedPII  string
}

func MapPostgresDataType(pgType string) string {
	t := strings.ToLower(strings.TrimSpace(pgType))
	switch {
	case t == "boolean" || t == "bool":
		return "boolean"
	case t == "integer" || t == "int4" || t == "smallint" || t == "int2":
		return "int"
	case t == "bigint" || t == "int8":
		return "bigint"
	case t == "numeric" || t == "decimal" || t == "money":
		return "numeric"
	case t == "double precision" || t == "real" || t == "float4" || t == "float8":
		return "float"
	case t == "date":
		return "date"
	case strings.HasPrefix(t, "timestamp"):
		return "timestamptz"
	case t == "uuid":
		return "uuid"
	case t == "json" || t == "jsonb":
		return "jsonb"
	default:
		return "text"
	}
}

func BuildSQLAttributeSchema(cols []SQLColumnSpec, glossaryByName map[string]string) AttributeSchema {
	schema := AttributeSchema{
		Version: 1,
		Fields:  make([]AttributeField, 0, len(cols)),
	}
	for _, c := range cols {
		name := strings.ToLower(strings.TrimSpace(c.Name))
		if name == "" {
			continue
		}
		if c.PrimaryKey {
			schema.PrimaryKey = append(schema.PrimaryKey, name)
		}
		f := AttributeField{
			Name:        name,
			Type:        MapPostgresDataType(c.DataType),
			Required:    !c.Nullable,
			Description: strings.TrimSpace(c.Comment),
			PIIHandling: c.SuggestedPII,
			Ref:         strings.TrimSpace(c.ForeignKeyRef),
		}
		if gt, ok := matchGlossaryTerm(name, glossaryByName); ok {
			f.GlossaryTerm = gt
		}
		schema.Fields = append(schema.Fields, f)
	}
	return schema
}

func MergeSQLSchemaDiff(existing AttributeSchema, existingPending []PendingField, introspected []SQLColumnSpec) (updatedPending []PendingField, added []string, drift []string) {
	byName := map[string]AttributeField{}
	for _, f := range existing.Fields {
		byName[strings.ToLower(f.Name)] = f
	}
	pendingSet := map[string]bool{}
	updatedPending = append([]PendingField(nil), existingPending...)
	for _, p := range existingPending {
		pendingSet[strings.ToLower(p.Name)] = true
	}

	seenNow := map[string]bool{}
	for _, c := range introspected {
		name := strings.ToLower(strings.TrimSpace(c.Name))
		if name == "" {
			continue
		}
		seenNow[name] = true
		mappedType := MapPostgresDataType(c.DataType)
		if cur, ok := byName[name]; ok {
			if cur.Type != "" && mappedType != cur.Type {
				drift = append(drift, fmt.Sprintf("column %q type changed: %s -> %s", name, cur.Type, mappedType))
			}
			continue
		}
		if !pendingSet[name] {
			updatedPending = append(updatedPending, PendingField{
				Name:        name,
				Type:        mappedType,
				Description: strings.TrimSpace(c.Comment),
				PIIHandling: c.SuggestedPII,
			})
			pendingSet[name] = true
			added = append(added, name)
		}
	}
	for _, f := range existing.Fields {
		if !seenNow[strings.ToLower(f.Name)] {
			drift = append(drift, fmt.Sprintf("column %q no longer present in source", f.Name))
		}
	}
	return updatedPending, added, drift
}

func matchGlossaryTerm(colName string, glossaryByName map[string]string) (string, bool) {
	if len(glossaryByName) == 0 {
		return "", false
	}
	norm := strings.ToLower(strings.TrimSpace(colName))
	if t, ok := glossaryByName[norm]; ok {
		return t, true
	}
	spaced := strings.ReplaceAll(norm, "_", " ")
	if t, ok := glossaryByName[spaced]; ok {
		return t, true
	}
	return "", false
}
