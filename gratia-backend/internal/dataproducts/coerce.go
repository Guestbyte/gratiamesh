package dataproducts

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ValidationError signals a client-side schema/type validation failure (HTTP 400).
type ValidationError struct {
	Msg string
}

func (e *ValidationError) Error() string { return e.Msg }

func invalidValue(format string, args ...any) error {
	return &ValidationError{Msg: fmt.Sprintf(format, args...)}
}

// NormalizeExtractedRow settles values decoded with json.Decoder.UseNumber: numbers become
// float64 (legacy behaviour) unless the field has coerce=false, in which case any scalar is
// kept verbatim as a string (SKU "00042", 20-digit ids, gene names like "SEPT2").
func NormalizeExtractedRow(schema AttributeSchema, row map[string]any) {
	for _, f := range schema.Fields {
		n := strings.ToLower(f.Name)
		v, ok := row[n]
		if !ok {
			continue
		}
		if f.CoerceEnabled() {
			if num, isNum := v.(json.Number); isNum {
				if fl, err := num.Float64(); err == nil {
					row[n] = fl
				}
			}
			continue
		}
		switch t := v.(type) {
		case string, nil:
		case json.Number:
			row[n] = t.String()
		case float64:
			row[n] = strconv.FormatFloat(t, 'f', -1, 64)
		default:
			row[n] = fmt.Sprint(t)
		}
	}
}

// CoerceFieldValue validates and converts a raw value to the Go/PG type for field.
func CoerceFieldValue(field AttributeField, raw any) (any, error) {
	if raw == nil {
		return nil, nil
	}
	canon, _, err := NormalizeType(field.Type)
	if err != nil {
		return nil, invalidValue("field %q: %v", field.Name, err)
	}
	switch canon {
	case "text":
		switch v := raw.(type) {
		case string:
			return v, nil
		case json.Number:
			return v.String(), nil
		case float64:
			if !field.CoerceEnabled() {
				return strconv.FormatFloat(v, 'f', -1, 64), nil
			}
			return strconv.FormatFloat(v, 'f', -1, 64), nil
		case int, int32, int64, bool:
			return fmt.Sprint(v), nil
		default:
			return nil, invalidValue("field %q expects text", field.Name)
		}
	case "boolean":
		switch v := raw.(type) {
		case bool:
			return v, nil
		case string:
			s := strings.ToLower(strings.TrimSpace(v))
			if s == "true" || s == "1" {
				return true, nil
			}
			if s == "false" || s == "0" {
				return false, nil
			}
			return nil, invalidValue("field %q expects boolean", field.Name)
		default:
			return nil, invalidValue("field %q expects boolean", field.Name)
		}
	case "int":
		n, ok := parseInt64Value(raw)
		if !ok || n < math.MinInt32 || n > math.MaxInt32 {
			return nil, invalidValue("field %q expects int", field.Name)
		}
		return int32(n), nil
	case "bigint":
		n, ok := parseInt64Value(raw)
		if !ok {
			return nil, invalidValue("field %q expects bigint", field.Name)
		}
		return n, nil
	case "numeric", "float":
		f, ok := parseFloat64Value(raw)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, invalidValue("field %q expects %s", field.Name, canon)
		}
		return f, nil
	case "date":
		switch v := raw.(type) {
		case time.Time:
			return v.UTC().Format("2006-01-02"), nil
		case string:
			s := strings.TrimSpace(v)
			if t, err := time.Parse("2006-01-02", s); err == nil {
				return t.Format("2006-01-02"), nil
			}
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				return t.UTC().Format("2006-01-02"), nil
			}
			return nil, invalidValue("field %q expects date (YYYY-MM-DD)", field.Name)
		default:
			return nil, invalidValue("field %q expects date (YYYY-MM-DD)", field.Name)
		}
	case "timestamptz":
		switch v := raw.(type) {
		case time.Time:
			return v.UTC(), nil
		case string:
			s := strings.TrimSpace(v)
			if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
				return t.UTC(), nil
			}
			if t, err := time.Parse("2006-01-02", s); err == nil {
				return t.UTC(), nil
			}
			return nil, invalidValue("field %q expects RFC3339 timestamptz", field.Name)
		default:
			return nil, invalidValue("field %q expects RFC3339 timestamptz", field.Name)
		}
	case "uuid":
		switch v := raw.(type) {
		case uuid.UUID:
			return v, nil
		case string:
			u, err := uuid.Parse(strings.TrimSpace(v))
			if err != nil {
				return nil, invalidValue("field %q expects uuid", field.Name)
			}
			return u, nil
		default:
			return nil, invalidValue("field %q expects uuid", field.Name)
		}
	case "jsonb":
		switch v := raw.(type) {
		case json.RawMessage:
			if !json.Valid(v) {
				return nil, invalidValue("field %q expects valid jsonb", field.Name)
			}
			return []byte(v), nil
		case string:
			if !json.Valid([]byte(v)) {
				return nil, invalidValue("field %q expects valid jsonb", field.Name)
			}
			return []byte(v), nil
		default:
			b, err := json.Marshal(v)
			if err != nil {
				return nil, invalidValue("field %q expects valid jsonb", field.Name)
			}
			return b, nil
		}
	default:
		return raw, nil
	}
}

// CoerceFilterValue coerces a string query filter into the column's PG type so B-tree indexes apply.
func CoerceFilterValue(field AttributeField, raw string) (any, error) {
	return CoerceFieldValue(field, raw)
}

// ValidateRecordValues strictly validates incoming API values against attribute_schema:
// rejects unknown fields, coerces declared types, and enforces Required fields on insert.
func ValidateRecordValues(schema AttributeSchema, values map[string]any, isInsert bool) (map[string]any, error) {
	fields := map[string]AttributeField{}
	for _, f := range UserFieldsExcludingSystem(schema) {
		fields[strings.ToLower(f.Name)] = f
	}
	out := make(map[string]any, len(values))
	for k, v := range values {
		kn := strings.ToLower(strings.TrimSpace(k))
		if kn == "external_key" || kn == "document_id" {
			out[kn] = v
			continue
		}
		f, ok := fields[kn]
		if !ok {
			return nil, invalidValue("unknown field %q", k)
		}
		coerced, err := CoerceFieldValue(f, v)
		if err != nil {
			return nil, err
		}
		out[kn] = coerced
	}
	if isInsert {
		for name, f := range fields {
			if !f.Required {
				continue
			}
			v, ok := out[name]
			if !ok || isEmptyValue(v) {
				return nil, invalidValue("required field %q is missing", f.Name)
			}
		}
	}
	return out, nil
}

func parseInt64Value(raw any) (int64, bool) {
	switch v := raw.(type) {
	case int:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Trunc(v) != v {
			return 0, false
		}
		return int64(v), true
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return n, true
		}
		if f, err := v.Float64(); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) && math.Trunc(f) == f {
			return int64(f), true
		}
		return 0, false
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		return n, err == nil
	default:
		return 0, false
	}
}

func parseFloat64Value(raw any) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f, err == nil
	default:
		return 0, false
	}
}
