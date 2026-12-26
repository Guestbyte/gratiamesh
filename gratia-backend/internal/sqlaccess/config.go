// Package sqlaccess implements the unified read-only SQL execution engine
// shared by Mode A (certified SQL Data Products) and Mode B (direct SQL Connections).
package sqlaccess

import (
	"encoding/json"
	"strings"
)

// Modes recorded in traces and metrics.
const (
	ModeDataProduct      = "data_product"
	ModeDirectConnection = "direct_connection"
)

// Sanitized error codes returned to the LLM and stored in traces.
const (
	ErrCodeNotReadOnly           = "sql_not_read_only"
	ErrCodeTableNotAllowed       = "sql_table_not_allowed"
	ErrCodeSchemaNotAllowed      = "sql_schema_not_allowed"
	ErrCodePIIBlocked            = "sql_pii_blocked"
	ErrCodeTimeout               = "sql_timeout"
	ErrCodeRateLimited           = "sql_rate_limited"
	ErrCodeConcurrencyLimited    = "sql_concurrency_limited"
	ErrCodeConnectionUnavailable = "sql_connection_unavailable"
	ErrCodeParseError            = "sql_parse_error"
	ErrCodeRLSUnavailable        = "sql_rls_unavailable"
	ErrCodeExecutionError        = "sql_execution_error"
)

// Server defaults and hard ceilings (PLAN_SQL_DATA_TOOL.md §7.2).
const (
	DefaultUserAgentRatePerMin  = 20
	CeilingUserAgentRatePerMin  = 120
	DefaultConnRatePerMin       = 60
	CeilingConnRatePerMin       = 600
	DefaultMaxCallsPerTurn      = 6
	CeilingMaxCallsPerTurn      = 12
	DefaultMaxConcurrent        = 4
	CeilingMaxConcurrent        = 8
	DefaultConnectTimeoutMs     = 3000
	CeilingConnectTimeoutMs     = 10000
	DefaultStatementTimeoutMs   = 5000
	CeilingStatementTimeoutMs   = 30000
	DefaultLockTimeoutMs        = 1000
	CeilingLockTimeoutMs        = 5000
	DefaultMaxRows              = 100
	CeilingMaxRows              = 1000
	DefaultMaxResponseBytes     = 16000
	CeilingMaxResponseBytes     = 64000
	DefaultMaxCellChars         = 500
	CeilingMaxCellChars         = 4000
	envelopeOverheadMarginBytes = 320
	minEffectiveResponseBytes   = 512
)

// SQLAccessConfig is stored under datasources.config["sql_access"] (public JSONB).
type SQLAccessConfig struct {
	Enabled            bool     `json:"enabled"`
	AllowedSchemas     []string `json:"allowed_schemas,omitempty"`
	StatementTimeoutMs int      `json:"statement_timeout_ms,omitempty"`
	ConnectTimeoutMs   int      `json:"connect_timeout_ms,omitempty"`
	LockTimeoutMs      int      `json:"lock_timeout_ms,omitempty"`
	MaxRows            int      `json:"max_rows,omitempty"`
	MaxResponseBytes   int      `json:"max_response_bytes,omitempty"`
	MaxCellChars       int      `json:"max_cell_chars,omitempty"`
	RatePerMin         int      `json:"rate_per_min,omitempty"`
	MaxConcurrent      int      `json:"max_concurrent,omitempty"`
	HeuristicPII       *bool    `json:"heuristic_pii,omitempty"`
}

// HeuristicPIIEnabled defaults to true when unset.
func (c SQLAccessConfig) HeuristicPIIEnabled() bool {
	if c.HeuristicPII == nil {
		return true
	}
	return *c.HeuristicPII
}

// AgentSQLOverride holds optional per-agent/per-binding overrides that can only
// tighten (never raise) connection and server ceilings.
type AgentSQLOverride struct {
	StatementTimeoutMs int
	MaxRows            int
	MaxResponseBytes   int
	RatePerMin         int
	MaxCallsPerTurn    int
}

// Limits holds the resolved effective limits for a single SQL execution.
type Limits struct {
	ConnectTimeoutMs   int `json:"connect_timeout_ms,omitempty"`
	StatementTimeoutMs int `json:"statement_timeout_ms,omitempty"`
	LockTimeoutMs      int `json:"lock_timeout_ms,omitempty"`
	MaxRows            int `json:"max_rows"`
	MaxResponseBytes   int `json:"max_response_bytes"`
	MaxCellChars       int `json:"max_cell_chars,omitempty"`
	UserAgentRatePerMin int `json:"-"`
	ConnRatePerMin     int `json:"-"`
	MaxCallsPerTurn    int `json:"-"`
	MaxConcurrent      int `json:"-"`
}

// ParseSQLAccessConfig extracts the optional "sql_access" block from a
// datasource's public config JSONB.
func ParseSQLAccessConfig(configJSON []byte) SQLAccessConfig {
	var wrapper struct {
		SQLAccess SQLAccessConfig `json:"sql_access"`
	}
	if len(configJSON) > 0 {
		_ = json.Unmarshal(configJSON, &wrapper)
	}
	var cleaned []string
	seen := map[string]bool{}
	for _, s := range wrapper.SQLAccess.AllowedSchemas {
		ns := strings.ToLower(strings.TrimSpace(s))
		if ns != "" && !seen[ns] {
			seen[ns] = true
			cleaned = append(cleaned, ns)
		}
	}
	wrapper.SQLAccess.AllowedSchemas = cleaned
	return wrapper.SQLAccess
}

// EffectiveLimits computes min(agent, connection, server_ceiling) for every cap
// and clamps max_response_bytes to fit inside maxToolResultChars without cutting JSON.
func EffectiveLimits(conn SQLAccessConfig, agent AgentSQLOverride, maxToolResultChars int) Limits {
	clamp := func(val, def, ceiling int) int {
		if val <= 0 {
			val = def
		}
		if val > ceiling {
			val = ceiling
		}
		return val
	}
	tighten := func(base, override int) int {
		if override > 0 && override < base {
			return override
		}
		return base
	}

	stmtMs := tighten(clamp(conn.StatementTimeoutMs, DefaultStatementTimeoutMs, CeilingStatementTimeoutMs), agent.StatementTimeoutMs)
	maxRows := tighten(clamp(conn.MaxRows, DefaultMaxRows, CeilingMaxRows), agent.MaxRows)
	maxBytes := tighten(clamp(conn.MaxResponseBytes, DefaultMaxResponseBytes, CeilingMaxResponseBytes), agent.MaxResponseBytes)
	if maxToolResultChars > 0 {
		budget := maxToolResultChars - envelopeOverheadMarginBytes
		if budget < minEffectiveResponseBytes {
			budget = minEffectiveResponseBytes
		}
		if maxBytes > budget {
			maxBytes = budget
		}
	}
	userRate := clamp(agent.RatePerMin, DefaultUserAgentRatePerMin, CeilingUserAgentRatePerMin)
	connRate := clamp(conn.RatePerMin, DefaultConnRatePerMin, CeilingConnRatePerMin)
	maxCalls := clamp(agent.MaxCallsPerTurn, DefaultMaxCallsPerTurn, CeilingMaxCallsPerTurn)

	return Limits{
		ConnectTimeoutMs:    clamp(conn.ConnectTimeoutMs, DefaultConnectTimeoutMs, CeilingConnectTimeoutMs),
		StatementTimeoutMs:  stmtMs,
		LockTimeoutMs:       clamp(conn.LockTimeoutMs, DefaultLockTimeoutMs, CeilingLockTimeoutMs),
		MaxRows:             maxRows,
		MaxResponseBytes:    maxBytes,
		MaxCellChars:        clamp(conn.MaxCellChars, DefaultMaxCellChars, CeilingMaxCellChars),
		UserAgentRatePerMin: userRate,
		ConnRatePerMin:      connRate,
		MaxCallsPerTurn:     maxCalls,
		MaxConcurrent:       clamp(conn.MaxConcurrent, DefaultMaxConcurrent, CeilingMaxConcurrent),
	}
}
