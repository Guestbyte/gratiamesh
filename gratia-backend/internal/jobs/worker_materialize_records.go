package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/metrics"

	"github.com/google/uuid"
)

// MaterializeRecordsJobArgs is the background_jobs payload.
type MaterializeRecordsJobArgs struct {
	DataProductID string `json:"data_product_id"`
	KnowledgeID   string `json:"knowledge_id"`
}

type materializeRecordsWorker struct {
	q *db.Queries
}

func (w *materializeRecordsWorker) Work(ctx context.Context, job *Job) error {
	var args MaterializeRecordsJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: bad args: %v", ErrPermanent, err)
	}
	dpID, err := uuid.Parse(args.DataProductID)
	if err != nil {
		return fmt.Errorf("%w: data_product_id", ErrPermanent)
	}
	kid, err := uuid.Parse(args.KnowledgeID)
	if err != nil {
		return fmt.Errorf("%w: knowledge_id", ErrPermanent)
	}
	dp, err := w.q.GetDataProductByID(ctx, dpID)
	if err != nil {
		return fmt.Errorf("%w: load dp: %v", ErrPermanent, err)
	}
	if !dp.RecordsEnabled || !dp.RecordsRelation.Valid {
		return fmt.Errorf("%w: records not enabled", ErrPermanent)
	}
	schema, err := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
	if err != nil {
		return fmt.Errorf("%w: schema: %v", ErrPermanent, err)
	}
	rel := dp.RecordsRelation.String
	if i := strings.LastIndex(rel, "."); i >= 0 {
		rel = rel[i+1:]
	}
	store := dataproducts.RecordStore{Pool: db.Pool, Relation: rel, Schema: schema}

	docs, err := w.q.ListKnowledgeDocuments(ctx, kid)
	if err != nil {
		return fmt.Errorf("list docs: %w", err)
	}

	upserted := 0
	for _, doc := range docs {
		if doc.Status != "ready" {
			continue
		}
		text := ""
		if doc.ExtractedText.Valid {
			text = doc.ExtractedText.String
		}
		if strings.TrimSpace(text) == "" {
			continue
		}
		records := extractRecordsFromDoc(doc, schema, text)
		if len(records) > 50 {
			log.Printf("[MaterializeRecordsJob] truncate doc=%s records=%d→50", doc.ID, len(records))
			records = records[:50]
		}
		docID := doc.ID
		for i, vals := range records {
			ek := dataproducts.ExternalKeyFromValues(schema, vals, docID.String(), i)
			if _, uerr := store.UpsertRecord(ctx, ek, vals, "ingest", &docID, nil); uerr != nil {
				log.Printf("[MaterializeRecordsJob] upsert ek=%s: %v", ek, uerr)
				continue
			}
			upserted++
			metrics.IncDataProductRecordsWrite("ingest")
		}
	}
	metrics.IncDataProductMaterialize("ok")
	log.Printf("[MaterializeRecordsJob] dp=%s knowledge=%s upserted=%d", dpID, kid, upserted)
	return nil
}

func extractRecordsFromDoc(doc db.GratiaKnowledgeDocument, schema dataproducts.AttributeSchema, text string) []map[string]any {
	name := strings.ToLower(doc.FileName)
	if strings.HasSuffix(name, ".csv") {
		return extractCSVRecords(text, schema)
	}
	if strings.HasSuffix(name, ".json") {
		return extractJSONRecords(text, schema)
	}
	// Prose/PDF: LLM structured extract lands with D1 L2/L3; v1 skips inventing values.
	return nil
}

func extractCSVRecords(text string, schema dataproducts.AttributeSchema) []map[string]any {
	lines := strings.Split(text, "\n")
	if len(lines) < 2 {
		return nil
	}
	headers := splitCSVLine(lines[0])
	headerIdx := map[string]int{}
	for i, h := range headers {
		headerIdx[strings.ToLower(strings.TrimSpace(h))] = i
	}
	var out []map[string]any
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		cols := splitCSVLine(line)
		row := map[string]any{}
		for _, f := range dataproducts.UserFieldsExcludingSystem(schema) {
			n := strings.ToLower(f.Name)
			if idx, ok := headerIdx[n]; ok && idx < len(cols) {
				row[n] = strings.TrimSpace(cols[idx])
				continue
			}
			for h, idx := range headerIdx {
				if strings.ReplaceAll(h, " ", "_") == n && idx < len(cols) {
					row[n] = strings.TrimSpace(cols[idx])
				}
			}
		}
		if len(row) > 0 {
			out = append(out, row)
		}
		if len(out) >= 50 {
			break
		}
	}
	return out
}

func extractJSONRecords(text string, schema dataproducts.AttributeSchema) []map[string]any {
	var root any
	if err := json.Unmarshal([]byte(text), &root); err != nil {
		return nil
	}
	var objs []map[string]any
	switch v := root.(type) {
	case map[string]any:
		objs = []map[string]any{v}
	case []any:
		for _, item := range v {
			if m, ok := item.(map[string]any); ok {
				objs = append(objs, m)
			}
		}
	}
	var out []map[string]any
	for _, obj := range objs {
		row := map[string]any{}
		for _, f := range dataproducts.UserFieldsExcludingSystem(schema) {
			n := strings.ToLower(f.Name)
			for k, val := range obj {
				if strings.ToLower(k) == n {
					row[n] = val
				}
			}
		}
		if len(row) > 0 {
			out = append(out, row)
		}
		if len(out) >= 50 {
			break
		}
	}
	return out
}

func splitCSVLine(line string) []string {
	var out []string
	var cur strings.Builder
	inQ := false
	for _, r := range line {
		switch {
		case r == '"':
			inQ = !inQ
		case r == ',' && !inQ:
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	out = append(out, cur.String())
	return out
}
