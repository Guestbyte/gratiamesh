package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/metrics"
	"gratia/internal/textgraphsvc"

	"github.com/google/uuid"
)

const (
	materializeLLMTextMaxRunes = 12000
	materializeLLMMaxRecords   = 50
)

// MaterializeRecordsJobArgs is the background_jobs payload.
type MaterializeRecordsJobArgs struct {
	DataProductID string `json:"data_product_id"`
	KnowledgeID   string `json:"knowledge_id"`
}

type materializeRecordsWorker struct {
	q   *db.Queries
	llm func() textgraphsvc.LLMClient
}

func newMaterializeRecordsWorker(q *db.Queries) *materializeRecordsWorker {
	return &materializeRecordsWorker{
		q:   q,
		llm: defaultExtractLLMClient,
	}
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

	llmClient := w.llmClient()
	modelID := resolveEntityExtractionModel(ctx, w.q, "")

	var sum materializeSummary
	for _, doc := range docs {
		if doc.Status != "ready" {
			sum.Skipped++
			continue
		}
		text := ""
		if doc.ExtractedText.Valid {
			text = doc.ExtractedText.String
		}
		if strings.TrimSpace(text) == "" {
			sum.Skipped++
			continue
		}
		records := extractRecordsFromDoc(doc, schema, text)
		if records == nil && needsLLMExtract(doc.FileName) {
			records = extractRecordsViaLLM(ctx, llmClient, modelID, schema, doc.FileName, text)
		}
		if len(records) == 0 {
			sum.Fail++
			continue
		}
		if len(records) > materializeLLMMaxRecords {
			log.Printf("[MaterializeRecordsJob] truncate doc=%s records=%d→%d", doc.ID, len(records), materializeLLMMaxRecords)
			records = records[:materializeLLMMaxRecords]
		}
		docID := doc.ID
		for i, vals := range records {
			ek := dataproducts.ExternalKeyFromValues(schema, vals, docID.String(), i)
			if ek == "" {
				sum.Skipped++
				continue
			}
			if _, uerr := store.UpsertRecord(ctx, ek, vals, "ingest", &docID, nil); uerr != nil {
				log.Printf("[MaterializeRecordsJob] upsert ek=%s: %v", ek, uerr)
				sum.Fail++
				continue
			}
			sum.OK++
			metrics.IncDataProductRecordsWrite("ingest")
		}
	}
	sum.FailClosed = dp.FailClosed
	if raw, merr := json.Marshal(sum.withTime()); merr == nil {
		_ = w.q.UpdateDataProductLastMaterialize(ctx, db.UpdateDataProductLastMaterializeParams{ID: dpID, LastMaterialize: raw})
	}
	log.Printf("[MaterializeRecordsJob] dp=%s knowledge=%s ok=%d fail=%d skipped=%d", dpID, kid, sum.OK, sum.Fail, sum.Skipped)
	if verr := sum.verdict(); verr != nil {
		metrics.IncDataProductMaterialize("fail")
		return verr
	}
	metrics.IncDataProductMaterialize(sum.result())
	return nil
}

// materializeSummary counts one run: OK upserts, Fail (upsert errors + ready docs yielding no
// records), Skipped (not ready / empty text). Persisted to data_products.last_materialize.
type materializeSummary struct {
	At         string `json:"at,omitempty"`
	OK         int    `json:"ok"`
	Fail       int    `json:"fail"`
	Skipped    int    `json:"skipped"`
	FailClosed bool   `json:"fail_closed"`
}

func (m materializeSummary) withTime() materializeSummary {
	m.At = time.Now().UTC().Format(time.RFC3339)
	return m
}

func (m materializeSummary) result() string {
	if m.Fail > 0 {
		return "partial"
	}
	return "ok"
}

// verdict is a permanent error when the DP is fail_closed and any failure occurred.
func (m materializeSummary) verdict() error {
	if m.FailClosed && m.Fail > 0 {
		return fmt.Errorf("%w: materialize fail_closed: ok=%d fail=%d skipped=%d", ErrPermanent, m.OK, m.Fail, m.Skipped)
	}
	return nil
}

func (w *materializeRecordsWorker) llmClient() textgraphsvc.LLMClient {
	if w.llm != nil {
		return w.llm()
	}
	return defaultExtractLLMClient()
}

func needsLLMExtract(fileName string) bool {
	name := strings.ToLower(fileName)
	if strings.HasSuffix(name, ".csv") || strings.HasSuffix(name, ".json") {
		return false
	}
	return true
}

func extractRecordsFromDoc(doc db.GratiaKnowledgeDocument, schema dataproducts.AttributeSchema, text string) []map[string]any {
	name := strings.ToLower(doc.FileName)
	if strings.HasSuffix(name, ".csv") {
		return extractCSVRecords(text, schema)
	}
	if strings.HasSuffix(name, ".json") {
		return extractJSONRecords(text, schema)
	}
	return nil
}

func extractRecordsViaLLM(
	ctx context.Context,
	client textgraphsvc.LLMClient,
	modelID string,
	schema dataproducts.AttributeSchema,
	fileName, text string,
) []map[string]any {
	if client == nil {
		log.Printf("[MaterializeRecordsJob] skip LLM extract file=%s: nil client", fileName)
		return nil
	}
	fields := dataproducts.UserFieldsExcludingSystem(schema)
	if len(fields) == 0 {
		return nil
	}
	trimmed := truncateRunes(text, materializeLLMTextMaxRunes)
	sys, user := buildMaterializeExtractPrompts(schema, fileName, trimmed)
	resp, err := client.Complete(ctx, textgraphsvc.CompletionRequest{
		SystemPrompt: sys,
		UserPrompt:   user,
		Model:        modelID,
		JSONMode:     true,
		Temperature:  0,
	})
	if err != nil {
		log.Printf("[MaterializeRecordsJob] LLM extract file=%s: %v", fileName, err)
		return nil
	}
	rows, perr := parseMaterializeLLMRecords(resp.Content, schema)
	if perr != nil {
		log.Printf("[MaterializeRecordsJob] LLM parse file=%s: %v", fileName, perr)
		return nil
	}
	return rows
}

func buildMaterializeExtractPrompts(schema dataproducts.AttributeSchema, fileName, text string) (system, user string) {
	type fieldSpec struct {
		Name        string `json:"name"`
		Type        string `json:"type"`
		Description string `json:"description,omitempty"`
		ExtractHint string `json:"extract_hint,omitempty"`
		Required    bool   `json:"required,omitempty"`
		Verbatim    bool   `json:"verbatim,omitempty"`
	}
	specs := make([]fieldSpec, 0, len(schema.Fields))
	for _, f := range dataproducts.UserFieldsExcludingSystem(schema) {
		specs = append(specs, fieldSpec{
			Name:        strings.ToLower(f.Name),
			Type:        f.Type,
			Description: f.Description,
			ExtractHint: f.ExtractHint,
			Required:    f.Required,
			Verbatim:    !f.CoerceEnabled(),
		})
	}
	schemaJSON, _ := json.Marshal(specs)
	system = `You extract structured records from a document for a certified data product.
Return ONLY JSON: {"records":[ {...}, ... ]} with at most 50 objects.
Each object may ONLY use the field names from the schema. Omit unknown keys.
Do not invent values; skip a field if not present in the text. Use null only when required and truly unknown.
Fields marked "verbatim" are identifiers: return them as JSON strings exactly as written (keep leading zeros).`
	user = fmt.Sprintf("File: %s\nSchema fields:\n%s\n\nDocument text:\n%s", fileName, string(schemaJSON), text)
	return system, user
}

func parseMaterializeLLMRecords(raw string, schema dataproducts.AttributeSchema) ([]map[string]any, error) {
	stripped := stripMaterializeJSON(raw)
	var parsed struct {
		Records []map[string]any `json:"records"`
	}
	if err := decodeUseNumber(stripped, &parsed); err != nil {
		// Tolerate a bare array.
		var arr []map[string]any
		if err2 := decodeUseNumber(stripped, &arr); err2 != nil {
			return nil, fmt.Errorf("json: %w", err)
		}
		parsed.Records = arr
	}
	allowed := map[string]struct{}{}
	for _, f := range dataproducts.UserFieldsExcludingSystem(schema) {
		allowed[strings.ToLower(f.Name)] = struct{}{}
	}
	var out []map[string]any
	for _, row := range parsed.Records {
		clean := map[string]any{}
		for k, v := range row {
			kn := strings.ToLower(strings.TrimSpace(k))
			if _, ok := allowed[kn]; !ok {
				continue
			}
			if v == nil {
				continue
			}
			if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
				continue
			}
			clean[kn] = v
		}
		if len(clean) > 0 {
			dataproducts.NormalizeExtractedRow(schema, clean)
			out = append(out, clean)
		}
		if len(out) >= materializeLLMMaxRecords {
			break
		}
	}
	return out, nil
}

func stripMaterializeJSON(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```json")
		s = strings.TrimPrefix(s, "```JSON")
		s = strings.TrimPrefix(s, "```")
		if i := strings.LastIndex(s, "```"); i >= 0 {
			s = s[:i]
		}
		s = strings.TrimSpace(s)
	}
	start := strings.IndexAny(s, "{[")
	endObj := strings.LastIndex(s, "}")
	endArr := strings.LastIndex(s, "]")
	end := endObj
	if endArr > end {
		end = endArr
	}
	if start >= 0 && end > start {
		return s[start : end+1]
	}
	return s
}

func truncateRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n >= max {
			break
		}
		b.WriteRune(r)
		n++
	}
	b.WriteString("\n…[truncated]")
	return b.String()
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
		if len(out) >= materializeLLMMaxRecords {
			break
		}
	}
	return out
}

func extractJSONRecords(text string, schema dataproducts.AttributeSchema) []map[string]any {
	var root any
	if err := decodeUseNumber(text, &root); err != nil {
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
			dataproducts.NormalizeExtractedRow(schema, row)
			out = append(out, row)
		}
		if len(out) >= materializeLLMMaxRecords {
			break
		}
	}
	return out
}

func decodeUseNumber(text string, v any) error {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	return dec.Decode(v)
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
