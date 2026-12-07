package dataproducts

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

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
