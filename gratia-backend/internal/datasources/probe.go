package datasources

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"gratia/internal/ssrf"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

const (
	envAllowedPrivateDatasourceHosts = "GRATIA_DATASOURCE_ALLOWED_PRIVATE_HOSTS"
	envAllowSelfDB                   = "GRATIA_DATASOURCE_ALLOW_SELF_DB"
)

type ProbeResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
}

// PostgresConnParams holds normalized Postgres connection fields extracted from
// a datasource's decrypted config JSON.
type PostgresConnParams struct {
	Host     string
	Port     int
	Database string
	User     string
	Password string
	SSLMode  string
}

// sqlConfig acepta el formato canónico (user/port int) y tolera el alias
// histórico (username/port como string) que la UI utilizaba antes de la
// corrección del contrato del POST /datasources.
type sqlConfig struct {
	Host     string      `json:"host"`
	Port     json.Number `json:"port"`
	Database string      `json:"database"`
	User     string      `json:"user"`
	Username string      `json:"username"`
	Password string      `json:"password"`
	SSLMode  string      `json:"sslmode"`
}

func (c sqlConfig) port() int {
	if c.Port == "" {
		return 0
	}
	if n, err := c.Port.Int64(); err == nil {
		return int(n)
	}
	return 0
}

func (c sqlConfig) user() string {
	if c.User != "" {
		return c.User
	}
	return c.Username
}

// AllowedPrivateHosts returns operator-allowlisted private datasource endpoints
// from GRATIA_DATASOURCE_ALLOWED_PRIVATE_HOSTS (comma-separated host or host:port).
func AllowedPrivateHosts() []string {
	raw := strings.TrimSpace(os.Getenv(envAllowedPrivateDatasourceHosts))
	if raw == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// IsForbiddenSystemSchema reports schemas that external SQL connections may
// never target (Postgres internals and GratiaMesh's own schemas).
func IsForbiddenSystemSchema(schema string) bool {
	switch strings.ToLower(strings.TrimSpace(schema)) {
	case "pg_catalog", "information_schema", "pg_toast", "gratia", "gratia_records":
		return true
	default:
		return false
	}
}

// SelfDBGuard rejects connections whose (host/IP, port, database) matches
// GratiaMesh's own internal Postgres (DATABASE_URL or DB_HOST/DB_PORT/DB_NAME)
// unless GRATIA_DATASOURCE_ALLOW_SELF_DB=true is explicitly set by an operator.
func SelfDBGuard(host string, port int, database string) error {
	if strings.EqualFold(strings.TrimSpace(os.Getenv(envAllowSelfDB)), "true") {
		return nil
	}
	selfHost, selfPort, selfDB := parseSelfDBTarget()
	if selfHost == "" || selfDB == "" {
		return nil
	}
	if port <= 0 {
		port = 5432
	}
	if port != selfPort || !strings.EqualFold(strings.TrimSpace(database), selfDB) {
		return nil
	}
	if hostsOverlap(host, selfHost) {
		return fmt.Errorf("connecting to GratiaMesh internal database is not allowed")
	}
	return nil
}

func parseSelfDBTarget() (host string, port int, database string) {
	port = 5432
	if raw := strings.TrimSpace(os.Getenv("DATABASE_URL")); raw != "" {
		if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
			host = u.Hostname()
			if p, err := strconv.Atoi(u.Port()); err == nil && p > 0 {
				port = p
			}
			database = strings.TrimPrefix(u.Path, "/")
			return host, port, database
		}
	}
	host = strings.TrimSpace(os.Getenv("DB_HOST"))
	if p, err := strconv.Atoi(strings.TrimSpace(os.Getenv("DB_PORT"))); err == nil && p > 0 {
		port = p
	}
	database = strings.TrimSpace(os.Getenv("DB_NAME"))
	return host, port, database
}

func hostsOverlap(a, b string) bool {
	na := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(a), "."))
	nb := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(b), "."))
	if na == "" || nb == "" {
		return false
	}
	if na == nb {
		return true
	}
	ipsA := resolveIPSet(na)
	ipsB := resolveIPSet(nb)
	for ip := range ipsA {
		if ipsB[ip] {
			return true
		}
	}
	return false
}

func resolveIPSet(host string) map[string]bool {
	out := map[string]bool{}
	if ip := net.ParseIP(host); ip != nil {
		out[ip.String()] = true
		return out
	}
	if ips, err := net.LookupIP(host); err == nil {
		for _, ip := range ips {
			out[ip.String()] = true
		}
	}
	return out
}

// ParsePostgresConfig decodes a datasource's decrypted JSON into normalized
// Postgres connection parameters.
func ParsePostgresConfig(configJSON []byte) (PostgresConnParams, error) {
	var cfg sqlConfig
	if err := json.Unmarshal(configJSON, &cfg); err != nil {
		return PostgresConnParams{}, fmt.Errorf("invalid config: %w", err)
	}
	port := cfg.port()
	if port == 0 {
		port = 5432
	}
	ssl := strings.TrimSpace(cfg.SSLMode)
	if ssl == "" {
		ssl = "disable"
	}
	return PostgresConnParams{
		Host:     strings.TrimSpace(cfg.Host),
		Port:     port,
		Database: strings.TrimSpace(cfg.Database),
		User:     strings.TrimSpace(cfg.user()),
		Password: cfg.Password,
		SSLMode:  ssl,
	}, nil
}

// BuildPostgresConnConfig validates SSRF + self-DB guards and builds a read-only
// pgx.ConnConfig with a pinned safe dialer.
func BuildPostgresConnConfig(params PostgresConnParams, connectTimeout time.Duration, statementTimeoutMs int) (*pgx.ConnConfig, error) {
	allowed := AllowedPrivateHosts()
	if err := ssrf.AssertSafeHostWithAllowedPrivateHosts(params.Host, strconv.Itoa(params.Port), allowed); err != nil {
		return nil, fmt.Errorf("unsafe host: %w", err)
	}
	if err := SelfDBGuard(params.Host, params.Port, params.Database); err != nil {
		return nil, err
	}
	if statementTimeoutMs <= 0 {
		statementTimeoutMs = 5000
	}
	dsn := postgresDSNFromParams(params, statementTimeoutMs)
	parsed, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("invalid postgres connection config")
	}
	if connectTimeout > 0 {
		parsed.ConnectTimeout = connectTimeout
	}
	parsed.DialFunc = ssrf.SafeDialContextWithAllowedPrivateHosts(allowed)
	// Keep the original hostname so the SSRF dialer resolves, pins and checks the allowlist itself.
	parsed.LookupFunc = func(ctx context.Context, host string) ([]string, error) {
		return []string{host}, nil
	}
	return parsed, nil
}

// Probe tests connectivity for supported datasource kinds.
func Probe(ctx context.Context, kind string, configJSON []byte) ProbeResult {
	switch kind {
	case "postgresql", "postgres":
		return probePostgres(ctx, configJSON, "postgres")
	case "mysql":
		return ProbeResult{OK: false, Message: "mysql probe: add go-sql-driver/mysql to enable"}
	case "s3", "minio":
		return probeS3(configJSON)
	case "drive":
		return probeDrive(ctx, configJSON)
	case "git":
		return probeGit(configJSON)
	case "azure_blob", "azure_ai_search":
		// Connectivity for Azure kinds is validated via knowledge azure-*-probe
		// endpoints (full credential + optional query). Datasource probe stays
		// a shallow JSON shape check so Console save/test does not 500.
		return probeAzureDatasourceConfig(kind, configJSON)
	default:
		return ProbeResult{OK: false, Message: "unsupported kind for probe: " + kind}
	}
}

func postgresDSN(cfg sqlConfig, port int, sslMode string) string {
	return postgresDSNFromParams(PostgresConnParams{
		Host:     cfg.Host,
		Port:     port,
		Database: cfg.Database,
		User:     cfg.user(),
		Password: cfg.Password,
		SSLMode:  sslMode,
	}, 5000)
}

func postgresDSNFromParams(params PostgresConnParams, statementTimeoutMs int) string {
	encodedDatabase := url.PathEscape(params.Database)
	u := url.URL{
		Scheme:  "postgres",
		User:    url.UserPassword(params.User, params.Password),
		Host:    net.JoinHostPort(params.Host, strconv.Itoa(params.Port)),
		Path:    "/" + params.Database,
		RawPath: "/" + encodedDatabase,
	}
	query := url.Values{}
	query.Set("sslmode", params.SSLMode)
	query.Set("default_transaction_read_only", "on")
	query.Set("statement_timeout", strconv.Itoa(statementTimeoutMs)+"ms")
	u.RawQuery = query.Encode()
	return u.String()
}

func postgresConnectionConfig(cfg sqlConfig, port int, sslMode string) (*pgx.ConnConfig, error) {
	return BuildPostgresConnConfig(PostgresConnParams{
		Host:     cfg.Host,
		Port:     port,
		Database: cfg.Database,
		User:     cfg.user(),
		Password: cfg.Password,
		SSLMode:  sslMode,
	}, 10*time.Second, 5000)
}

func probePostgres(ctx context.Context, configJSON []byte, driver string) ProbeResult {
	params, err := ParsePostgresConfig(configJSON)
	if err != nil {
		return ProbeResult{OK: false, Message: err.Error()}
	}
	connConfig, err := BuildPostgresConnConfig(params, 10*time.Second, 5000)
	if err != nil {
		return ProbeResult{OK: false, Message: err.Error()}
	}
	db := sql.OpenDB(stdlib.GetConnector(*connConfig))
	defer db.Close()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return ProbeResult{OK: false, Message: err.Error()}
	}
	_ = driver
	return ProbeResult{OK: true, Message: "connected"}
}
