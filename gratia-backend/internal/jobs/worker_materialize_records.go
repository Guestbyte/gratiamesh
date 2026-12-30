package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/metrics"
	"gratia/internal/textgraphsvc"
	platformtools "gratia/internal/tools/platform"

	"github.com/google/uuid"
)

func init() {
	platformtools.MaterializeLinkPreview = func(ctx context.Context, q *db.Queries, dp db.GratiaDataProduct, kid uuid.UUID) (any, error) {
		return MaterializeLink(ctx, q, dp, kid, true, nil)
	}
}

const (
	materializeLLMTextMaxRunes = 12000
	materializeLLMMaxRecords   = 50
	dryRunMaxSample            = 10
	dryRunMaxMatchedFiles      = 50
)

// MaterializeRecordsJobArgs is the background_jobs payload.
type MaterializeRecordsJobArgs struct {
	DataProductID string `json:"data_product_id"`
	KnowledgeID   string `json:"knowledge_id"`
}

// MaterializeSample is one projected row returned by dry-run.
type MaterializeSample struct {
	ExternalKey string   `json:"external_key"`
	Action      string   `json:"action"`
	Fields      []string `json:"fields,omitempty"`
}

// MaterializeLinkResult summarizes one knowledge→DP materialization (real or dry-run).
type MaterializeLinkResult struct {
	KnowledgeID    string              `json:"knowledge_id"`
	DocsTotal      int                 `json:"docs_total"`
	DocsMatched    int                 `json:"docs_matched"`
	DocsFiltered   int                 `json:"docs_filtered"`
	MatchedFiles   []string            `json:"matched_files,omitempty"`
	Inserted       int                 `json:"inserted"`
	Updated        int                 `json:"updated"`
	Unchanged      int                 `json:"unchanged"`
	SkippedNoMatch int                 `json:"skipped_no_match"`
	Skipped        int                 `json:"skipped"`
	Fail           int                 `json:"fail"`
	Sample         []MaterializeSample `json:"sample,omitempty"`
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
	res, err := MaterializeLink(ctx, w.q, dp, kid, false, w.llmClient())
	if err != nil {
		return err
	}
	rel := dp.RecordsRelation.String
	if i := strings.LastIndex(rel, "."); i >= 0 {
		rel = rel[i+1:]
	}
	store := dataproducts.RecordStore{Pool: db.Pool, Relation: rel, Schema: schema}
	incomplete, _ := store.CountIncompleteRows(ctx)

	sum := materializeSummary{
		KnowledgeID:    kid.String(),
		OK:             res.Inserted + res.Updated,
		Fail:           res.Fail,
		Skipped:        res.Skipped + res.DocsFiltered + res.SkippedNoMatch,
		FailClosed:     dp.FailClosed,
		Inserted:       res.Inserted,
		Updated:        res.Updated,
		Unchanged:      res.Unchanged,
		SkippedNoMatch: res.SkippedNoMatch,
		SkippedFilter:  res.DocsFiltered,
		IncompleteRows: incomplete,
	}
	if raw, merr := json.Marshal(sum.withTime()); merr == nil {
		_ = w.q.UpdateDataProductLastMaterialize(ctx, db.UpdateDataProductLastMaterializeParams{ID: dpID, LastMaterialize: raw})
	}
	log.Printf("[MaterializeRecordsJob] dp=%s knowledge=%s inserted=%d updated=%d unchanged=%d skipped_no_match=%d skipped_filter=%d fail=%d incomplete=%d",
		dpID, kid, res.Inserted, res.Updated, res.Unchanged, res.SkippedNoMatch, res.DocsFiltered, res.Fail, incomplete)
	if verr := sum.verdict(); verr != nil {
		metrics.IncDataProductMaterialize("fail")
		return verr
	}
	metrics.IncDataProductMaterialize(sum.result())
	return nil
}

// MaterializeLink runs extraction and upsert (or dry-run preview) for one knowledge→DP link.
// When llmClient is nil, defaultExtractLLMClient() is used.
func MaterializeLink(
	ctx context.Context,
	q *db.Queries,
	dp db.GratiaDataProduct,
	kid uuid.UUID,
	dryRun bool,
	llmClient textgraphsvc.LLMClient,
) (MaterializeLinkResult, error) {
	out := MaterializeLinkResult{KnowledgeID: kid.String()}
	schema, err := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
	if err != nil {
		return out, fmt.Errorf("%w: schema: %v", ErrPermanent, err)
	}

	var cfg dataproducts.ExtractConfig
	multiKB := false
	if links, lerr := q.ListDataProductKnowledgeLinks(ctx, dp.ID); lerr == nil {
		multiKB = len(links) > 1
		for _, l := range links {
			if l.KnowledgeID == kid {
				if parsed, perr := dataproducts.ParseExtractConfig(l.ExtractConfig); perr == nil {
					cfg = parsed
				}
				break
			}
		}
	}

	scopedSchema := cfg.ScopedSchema(schema)
	allowedFields := cfg.AllowedFieldSet(schema)
	reqFields := cfg.RequiredFieldsForLink(schema)
	keyNorm := cfg.EffectiveKeyNormalize(multiKB)
	extractMode := cfg.EffectiveExtractMode()
	enrichOnly := cfg.EffectiveMode() == dataproducts.LinkModeEnrichOnly

	hasRelation := dp.RecordsRelation.Valid && strings.TrimSpace(dp.RecordsRelation.String) != ""
	var store dataproducts.RecordStore
	if hasRelation {
		rel := dp.RecordsRelation.String
		if i := strings.LastIndex(rel, "."); i >= 0 {
			rel = rel[i+1:]
		}
		store = dataproducts.RecordStore{Pool: db.Pool, Relation: rel, Schema: schema}
	} else if !dryRun {
		return out, fmt.Errorf("%w: records relation not created", ErrPermanent)
	}

	docs, err := q.ListKnowledgeDocuments(ctx, kid)
	if err != nil {
		return out, fmt.Errorf("list docs: %w", err)
	}
	modelID := resolveEntityExtractionModel(ctx, q, "")
	if llmClient == nil {
		if strings.TrimSpace(modelID) == "" {
			log.Printf("[MaterializeRecordsJob] dp=%s skipped: no entity extraction LLM configured", dp.ID)
			return out, fmt.Errorf("%w: no entity extraction LLM configured", ErrPermanent)
		}
		llmClient = defaultExtractLLMClient()
	}

	for _, doc := range docs {
		out.DocsTotal++
		if !cfg.MatchesDocFilter(doc.FileName) {
			out.DocsFiltered++
			continue
		}
		if doc.Status != "ready" {
			out.Skipped++
			continue
		}
		text := ""
		if doc.ExtractedText.Valid {
			text = doc.ExtractedText.String
		}
		if strings.TrimSpace(text) == "" {
			out.Skipped++
			continue
		}
		out.DocsMatched++
		if len(out.MatchedFiles) < dryRunMaxMatchedFiles {
			out.MatchedFiles = append(out.MatchedFiles, doc.FileName)
		}

		records := extractRecordsWithMode(ctx, llmClient, modelID, doc, scopedSchema, text, extractMode, cfg.MatchHint)
		if len(records) == 0 {
			out.Fail++
			continue
		}
		if len(records) > materializeLLMMaxRecords {
			log.Printf("[MaterializeRecordsJob] truncate doc=%s records=%d→%d", doc.ID, len(records), materializeLLMMaxRecords)
			records = records[:materializeLLMMaxRecords]
		}
		docID := doc.ID
		for i, rawVals := range records {
			vals := filterAllowedValues(rawVals, allowedFields)
			ek := dataproducts.ExternalKeyFromValuesNormalized(schema, vals, docID.String(), i, keyNorm)
			if ek == "" {
				out.Skipped++
				continue
			}
			if missingRequired(vals, reqFields) {
				out.Fail++
				continue
			}
			var action string
			if !hasRelation && dryRun {
				if enrichOnly {
					action = "skipped_no_match"
				} else {
					action = "inserted"
				}
			} else {
				var uerr error
				action, uerr = store.UpsertRecordIngest(ctx, ek, vals, &docID, dataproducts.IngestOpts{
					AllowedFields: allowedFields,
					EnrichOnly:    enrichOnly,
					DryRun:        dryRun,
				})
				if uerr != nil {
					log.Printf("[MaterializeRecordsJob] upsert ek=%s: %v", ek, uerr)
					out.Fail++
					continue
				}
			}
			switch action {
			case "inserted":
				out.Inserted++
				if !dryRun {
					metrics.IncDataProductRecordsWrite("ingest")
				}
			case "updated":
				out.Updated++
				if !dryRun {
					metrics.IncDataProductRecordsWrite("ingest")
				}
			case "skipped_no_match":
				out.SkippedNoMatch++
			default:
				out.Unchanged++
			}
			if dryRun && len(out.Sample) < dryRunMaxSample {
				out.Sample = append(out.Sample, MaterializeSample{
					ExternalKey: ek,
					Action:      action,
					Fields:      sortedKeys(vals),
				})
			}
		}
	}
	return out, nil
}

func extractRecordsWithMode(
	ctx context.Context,
	llmClient textgraphsvc.LLMClient,
	modelID string,
	doc db.GratiaKnowledgeDocument,
	schema dataproducts.AttributeSchema,
	text, extractMode, matchHint string,
) []map[string]any {
	switch extractMode {
	case dataproducts.ExtractModeTabularStrict:
		return extractRecordsFromDoc(doc, schema, text)
	case dataproducts.ExtractModeLLMStructured:
		return extractRecordsViaLLM(ctx, llmClient, modelID, schema, doc.FileName, text, matchHint)
	default:
		records := extractRecordsFromDoc(doc, schema, text)
		if records == nil && needsLLMExtract(doc.FileName) {
			records = extractRecordsViaLLM(ctx, llmClient, modelID, schema, doc.FileName, text, matchHint)
		}
		return records
	}
}

func filterAllowedValues(vals map[string]any, allowed map[string]struct{}) map[string]any {
	if allowed == nil {
		return vals
	}
	out := make(map[string]any, len(vals))
	for k, v := range vals {
		kn := strings.ToLower(strings.TrimSpace(k))
		if _, ok := allowed[kn]; ok {
			out[kn] = v
		}
	}
	return out
}

func missingRequired(vals map[string]any, reqFields []string) bool {
	for _, f := range reqFields {
		v, ok := vals[f]
		if !ok || v == nil {
			return true
		}
		if s, isStr := v.(string); isStr {
			t := strings.TrimSpace(s)
			if t == "" || t == "-" || t == "—" {
				return true
			}
		}
	}
	return false
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// materializeSummary counts one run: OK upserts, Fail (upsert errors + ready docs yielding no
// records), Skipped (not ready / empty text / filtered / no_match). Persisted to data_products.last_materialize.
type materializeSummary struct {
	At             string `json:"at,omitempty"`
	KnowledgeID    string `json:"knowledge_id,omitempty"`
	OK             int    `json:"ok"`
	Fail           int    `json:"fail"`
	Skipped        int    `json:"skipped"`
	FailClosed     bool   `json:"fail_closed"`
	Inserted       int    `json:"inserted,omitempty"`
	Updated        int    `json:"updated,omitempty"`
	Unchanged      int    `json:"unchanged,omitempty"`
	SkippedNoMatch int    `json:"skipped_no_match,omitempty"`
	SkippedFilter  int    `json:"skipped_filter,omitempty"`
	IncompleteRows int64  `json:"incomplete_rows,omitempty"`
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
	fileName, text, matchHint string,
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
	sys, user := buildMaterializeExtractPrompts(schema, fileName, trimmed, matchHint)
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

func buildMaterializeExtractPrompts(schema dataproducts.AttributeSchema, fileName, text, matchHint string) (system, user string) {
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
	hintBlock := ""
	if h := strings.TrimSpace(matchHint); h != "" {
		hintBlock = "\nExtraction hint: " + h
	}
	user = fmt.Sprintf("File: %s%s\nSchema fields:\n%s\n\nDocument text:\n%s", fileName, hintBlock, string(schemaJSON), text)
	return system, user
}

func parseMaterializeLLMRecords(raw string, schema dataproducts.AttributeSchema) ([]map[string]any, error) {
	stripped := stripMaterializeJSON(raw)
	var parsed struct {
		Records []map[string]any `json:"records"`
	}
	if err := decodeUseNumber(stripped, &parsed); err != nil {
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
