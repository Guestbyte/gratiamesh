package sqlaccess

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"gratia/internal/agents"
	"gratia/internal/dataproducts"
	"gratia/internal/datasources"
	"gratia/internal/db"
	"gratia/internal/metrics"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const truncatedHint = "Resultado recortado; usa agregaciones (COUNT, SUM, GROUP BY) o LIMIT/filtros más estrictos."

type ExecuteRequest struct {
	Mode            string
	ToolName        string
	DatasourceID    uuid.UUID
	DatasourceName  string
	DecryptedConfig []byte
	RawSQL          string
	ValidateOpts    ValidateOptions
	Limits          Limits
	UserRateKey     string
	DataProductIDs  []string
	Queries         *db.Queries
	PoolOverride    *pgxpool.Pool
	RateLimiter     *SQLRateLimiter
}

type ColumnarResponse struct {
	Columns         []string `json:"columns"`
	Rows            [][]any  `json:"rows"`
	RowCount        int      `json:"row_count"`
	Truncated       bool     `json:"truncated"`
	TruncatedReason *string  `json:"truncated_reason"`
	Limits          struct {
		MaxRows          int `json:"max_rows"`
		MaxResponseBytes int `json:"max_response_bytes"`
	} `json:"limits"`
	Hint *string `json:"hint"`
}

type ExecuteErrorResponse struct {
	OK    bool `json:"ok"`
	Error struct {
		Code         string `json:"code"`
		Message      string `json:"message"`
		RetryAfterMs int    `json:"retry_after_ms,omitempty"`
	} `json:"error"`
}

func Execute(ctx context.Context, req ExecuteRequest) (string, *agents.SQLTraceMeta) {
	started := time.Now()
	normSQL, sqlHash := NormalizeSQL(req.RawSQL)
	traceMeta := &agents.SQLTraceMeta{
		Mode:           req.Mode,
		DatasourceID:   req.DatasourceID.String(),
		DatasourceName: req.DatasourceName,
		DataProducts:   req.DataProductIDs,
		SQL:            normSQL,
		SQLSHA256:      sqlHash,
	}

	fail := func(code, msg string, retryAfterMs int, piiBlocked bool) (string, *agents.SQLTraceMeta) {
		traceMeta.DurationMS = time.Since(started).Milliseconds()
		traceMeta.ErrorCode = code
		traceMeta.PIIBlocked = piiBlocked
		agents.SetSQLTrace(ctx, traceMeta)
		metrics.IncSQLQuery(req.Mode, code)
		metrics.ObserveSQLQueryDuration(req.Mode, time.Since(started).Seconds())
		recordToolInvocation(ctx, req.Queries, req.ToolName, sqlHash, traceMeta.DurationMS, false, code)
		var resp ExecuteErrorResponse
		resp.OK = false
		resp.Error.Code = code
		resp.Error.Message = msg
		resp.Error.RetryAfterMs = retryAfterMs
		b, _ := json.Marshal(resp)
		return string(b), traceMeta
	}

	rl := req.RateLimiter
	if rl == nil {
		rl = DefaultRateLimiter
	}

	if !AllowTurnCall(ctx, req.Limits.MaxCallsPerTurn) {
		metrics.IncSQLRateLimited("turn")
		return fail(ErrCodeRateLimited, "SQL call limit per turn reached; synthesize with the data already retrieved", 0, false)
	}
	if req.UserRateKey != "" && !rl.AllowUserAgent(req.UserRateKey, req.Limits.UserAgentRatePerMin) {
		metrics.IncSQLRateLimited("user_agent")
		return fail(ErrCodeRateLimited, "SQL rate limit exceeded for this user and agent", 5000, false)
	}
	if req.DatasourceID != uuid.Nil && !rl.AllowConnection(req.DatasourceID.String(), req.Limits.ConnRatePerMin) {
		metrics.IncSQLRateLimited("connection")
		return fail(ErrCodeRateLimited, "SQL rate limit exceeded for this connection", 5000, false)
	}

	valOpts := req.ValidateOpts
	valOpts.MaxRows = req.Limits.MaxRows
	validated, err := ValidateRelational(req.RawSQL, valOpts)
	if err != nil {
		code := ErrCodeParseError
		msg := "SQL validation failed"
		var ve *ValidationError
		if errors.As(err, &ve) {
			code = ve.Code
			msg = ve.Message
		}
		if code == ErrCodeTableNotAllowed || code == ErrCodeSchemaNotAllowed {
			msg = tableSchemaError(msg, req)
		}
		return fail(code, msg, 0, code == ErrCodePIIBlocked)
	}
	traceMeta.Relations = validated.Relations
	traceMeta.RLSApplied = validated.RLSApplied

	release, ok := rl.AcquireConcurrency(req.DatasourceID.String(), req.Limits.MaxConcurrent)
	if !ok {
		metrics.IncSQLRateLimited("concurrency")
		return fail(ErrCodeConcurrencyLimited, "too many concurrent SQL queries on this connection", 1000, false)
	}
	defer release()

	pool := req.PoolOverride
	if pool == nil {
		pool, err = DefaultPoolManager.GetOrCreate(ctx, req.DatasourceID, req.DecryptedConfig, req.Limits)
		if err != nil {
			return fail(ErrCodeConnectionUnavailable, "could not connect to SQL datasource", 0, false)
		}
	}

	execTimeout := time.Duration(req.Limits.StatementTimeoutMs+req.Limits.ConnectTimeoutMs+1000) * time.Millisecond
	qCtx, cancel := context.WithTimeout(ctx, execTimeout)
	defer cancel()

	tx, err := pool.Begin(qCtx)
	if err != nil {
		return fail(classifyPGError(err), "SQL connection or transaction error", 0, false)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if _, err := tx.Exec(qCtx, "SET TRANSACTION READ ONLY"); err != nil {
		return fail(classifyPGError(err), "failed to start read-only transaction", 0, false)
	}
	if _, err := tx.Exec(qCtx, fmt.Sprintf("SET LOCAL statement_timeout = '%dms'", req.Limits.StatementTimeoutMs)); err != nil {
		return fail(classifyPGError(err), "failed to set statement timeout", 0, false)
	}
	if _, err := tx.Exec(qCtx, fmt.Sprintf("SET LOCAL lock_timeout = '%dms'", req.Limits.LockTimeoutMs)); err != nil {
		return fail(classifyPGError(err), "failed to set lock timeout", 0, false)
	}
	_, _ = tx.Exec(qCtx, fmt.Sprintf("SET LOCAL idle_in_transaction_session_timeout = '%dms'", req.Limits.StatementTimeoutMs*2))
	if sp := buildSafeSearchPath(valOpts.AllowedSchemas); sp != "" {
		if _, err := tx.Exec(qCtx, "SET LOCAL search_path = "+sp); err != nil {
			return fail(classifyPGError(err), "failed to restrict search_path", 0, false)
		}
	}

	rows, err := tx.Query(qCtx, validated.SQL, validated.Args...)
	if err != nil {
		return fail(classifyPGError(err), pgSchemaError(err, "SQL query execution failed", req, validated.Relations), 0, false)
	}
	defer rows.Close()

	piiByPos := map[int]OutputPII{}
	maskedColSet := map[string]bool{}
	for _, p := range validated.OutputPII {
		piiByPos[p.Position] = p
		maskedColSet[p.Column] = true
	}

	fds := rows.FieldDescriptions()
	columns := make([]string, len(fds))
	for i, fd := range fds {
		columns[i] = string(fd.Name)
	}

	var outRows [][]any
	truncated := false
	truncReason := ""
	cellTruncated := false
	approxBytes := 160 + len(columns)*16

	for rows.Next() {
		if len(outRows) >= validated.EffectiveRows {
			truncated = true
			truncReason = "rows"
			break
		}
		vals, err := rows.Values()
		if err != nil {
			return fail(classifyPGError(err), "failed reading SQL result row", 0, false)
		}
		row := make([]any, len(vals))
		for i, v := range vals {
			nv := normalizeCellValue(v)
			if p, masked := piiByPos[i]; masked && nv != nil {
				nv = dataproducts.MaskValue(nv, p.Handling)
			}
			nv, wasCut := truncateCellValue(nv, req.Limits.MaxCellChars)
			if wasCut {
				cellTruncated = true
			}
			row[i] = nv
		}
		rowBytes, _ := json.Marshal(row)
		if len(outRows) > 0 && approxBytes+len(rowBytes)+2 > req.Limits.MaxResponseBytes {
			truncated = true
			truncReason = "bytes"
			break
		}
		outRows = append(outRows, row)
		approxBytes += len(rowBytes) + 2
	}
	rows.Close()
	if err := rows.Err(); err != nil && !truncated {
		return fail(classifyPGError(err), pgSchemaError(err, "SQL stream error", req, validated.Relations), 0, false)
	}

	if !truncated && cellTruncated {
		truncated = true
		truncReason = "cells"
	}

	payloadJSON := FormatColumnarJSON(columns, outRows, truncated, truncReason, req.Limits)
	if truncated {
		metrics.IncSQLTruncated(req.Mode, truncReason)
	}

	maskedCols := make([]string, 0, len(maskedColSet))
	for c := range maskedColSet {
		maskedCols = append(maskedCols, c)
	}
	sort.Strings(maskedCols)

	traceMeta.RowCount = len(outRows)
	traceMeta.Truncated = truncated
	traceMeta.PayloadBytes = len(payloadJSON)
	traceMeta.DurationMS = time.Since(started).Milliseconds()
	traceMeta.PIIMaskedCols = maskedCols
	agents.SetSQLTrace(ctx, traceMeta)

	metrics.IncSQLQuery(req.Mode, "ok")
	metrics.ObserveSQLQueryDuration(req.Mode, time.Since(started).Seconds())
	metrics.ObserveSQLRowsReturned(req.Mode, len(outRows))
	recordToolInvocation(ctx, req.Queries, req.ToolName, sqlHash, traceMeta.DurationMS, true, "")

	source := req.DatasourceName
	if source == "" {
		source = req.DatasourceID.String()
	}
	return WrapUntrustedSQL(req.Mode, source, payloadJSON), traceMeta
}

func FormatColumnarJSON(columns []string, rows [][]any, truncated bool, truncReason string, limits Limits) string {
	if columns == nil {
		columns = []string{}
	}
	if rows == nil {
		rows = [][]any{}
	}
	build := func(r [][]any, trunc bool, reason string) []byte {
		var resp ColumnarResponse
		resp.Columns = columns
		resp.Rows = r
		resp.RowCount = len(r)
		resp.Truncated = trunc
		if trunc && reason != "" {
			rr := reason
			resp.TruncatedReason = &rr
			h := truncatedHint
			resp.Hint = &h
		}
		resp.Limits.MaxRows = limits.MaxRows
		resp.Limits.MaxResponseBytes = limits.MaxResponseBytes
		b, _ := json.Marshal(resp)
		return b
	}

	b := build(rows, truncated, truncReason)
	for limits.MaxResponseBytes > 0 && len(b) > limits.MaxResponseBytes && len(rows) > 0 {
		rows = rows[:len(rows)-1]
		truncated = true
		truncReason = "bytes"
		b = build(rows, truncated, truncReason)
	}
	return string(b)
}

func buildSafeSearchPath(schemas []string) string {
	var parts []string
	seen := map[string]bool{}
	for _, s := range schemas {
		ns := strings.ToLower(strings.TrimSpace(s))
		if ns == "" || ns == "public" || seen[ns] {
			continue
		}
		seen[ns] = true
		parts = append(parts, pgQuoteIdent(ns))
	}
	return strings.Join(parts, ", ")
}

func normalizeCellValue(v any) any {
	if v == nil {
		return nil
	}
	switch t := v.(type) {
	case time.Time:
		return t.UTC().Format(time.RFC3339)
	case [16]byte:
		return uuid.UUID(t).String()
	case []byte:
		return string(t)
	case pgtype.Numeric:
		if !t.Valid {
			return nil
		}
		if f, err := t.Float64Value(); err == nil && f.Valid {
			return f.Float64
		}
		return fmt.Sprintf("%v", t)
	default:
		return t
	}
}

func truncateCellValue(v any, maxChars int) (any, bool) {
	if v == nil || maxChars <= 0 {
		return v, false
	}
	s, ok := v.(string)
	if !ok {
		return v, false
	}
	runes := []rune(s)
	if len(runes) <= maxChars {
		return s, false
	}
	return string(runes[:maxChars]) + "…", true
}

// pgSchemaError helps the model retry without exposing raw database errors,
// which may suggest columns outside the allowed metadata.
func pgSchemaError(err error, base string, req ExecuteRequest, relations []string) string {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return base
	}
	switch pgErr.Code {
	case "42703":
		return schemaError(base+": unknown column", req, relations)
	case "42P01", "3F000":
		return tableSchemaError(base+": unknown table", req)
	}
	return base
}

func tableSchemaError(base string, req ExecuteRequest) string {
	opts := req.ValidateOpts
	var rels []string
	for rel := range opts.TableColumns {
		schema, _, _ := strings.Cut(rel, ".")
		if opts.AllowedRelations != nil && !opts.AllowedRelations[rel] {
			continue
		}
		if datasources.IsForbiddenSystemSchema(schema) {
			continue
		}
		if len(opts.AllowedSchemas) > 0 && !slices.ContainsFunc(opts.AllowedSchemas, func(s string) bool {
			return strings.EqualFold(strings.TrimSpace(s), schema)
		}) {
			continue
		}
		rels = append(rels, rel)
	}
	sort.Strings(rels)
	return schemaError(base, req, rels)
}

func schemaError(base string, req ExecuteRequest, relations []string) string {
	opts := req.ValidateOpts
	limit := req.Limits.MaxResponseBytes
	if limit <= 0 {
		limit = DefaultMaxResponseBytes
	}
	var parts []string
	size := 0
	for _, rel := range relations {
		var cols []string
		for _, c := range opts.TableColumns[rel] {
			if piiSeverity(opts.PIICols[rel][strings.ToLower(c)]) < piiSeverity("block") {
				cols = append(cols, c)
			}
		}
		if len(cols) == 0 {
			continue
		}
		part := rel + " (" + strings.Join(cols, ", ") + ")"
		if size+len(part) > limit {
			parts = append(parts, "...")
			break
		}
		parts = append(parts, part)
		size += len(part) + 2
	}
	if len(parts) == 0 {
		return base
	}
	return base + "; available columns: " + strings.Join(parts, "; ") + ". Retry with these tables and columns."
}

func classifyPGError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrCodeTimeout
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "57014":
			return ErrCodeTimeout
		case "25006":
			return ErrCodeNotReadOnly
		case "42601":
			return ErrCodeParseError
		case "42501":
			return ErrCodeTableNotAllowed
		}
	}
	return ErrCodeExecutionError
}

func recordToolInvocation(ctx context.Context, queries *db.Queries, toolName, argsHash string, latencyMs int64, ok bool, errCode string) {
	if queries == nil {
		return
	}
	scope, _ := agents.ToolInvocationScopeFromContext(ctx)
	if argsHash == "" {
		sum := sha256.Sum256([]byte(toolName))
		argsHash = hex.EncodeToString(sum[:])
	}
	_, _ = queries.InsertToolInvocation(ctx, db.InsertToolInvocationParams{
		RequestID: pgtype.Text{String: scope.RequestID, Valid: scope.RequestID != ""},
		AgentID:   uuid.NullUUID{UUID: scope.AgentID, Valid: scope.AgentID != uuid.Nil},
		RunID:     uuid.NullUUID{UUID: scope.RunID, Valid: scope.RunID != uuid.Nil},
		SessionID: uuid.NullUUID{UUID: scope.SessionID, Valid: scope.SessionID != uuid.Nil},
		ToolName:  toolName,
		ToolType:  "sql",
		ArgsHash:  pgtype.Text{String: argsHash, Valid: true},
		LatencyMs: int32(latencyMs),
		Ok:        ok,
		ErrorCode: pgtype.Text{String: errCode, Valid: errCode != ""},
	})
}
