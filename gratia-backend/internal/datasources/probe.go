package datasources

import (
	"context"
	"database/sql"
	"encoding/json"
	"net"
	"net/url"
	"strconv"
	"time"

	"gratia/internal/ssrf"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

type ProbeResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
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
	encodedDatabase := url.PathEscape(cfg.Database)
	u := url.URL{
		Scheme:  "postgres",
		User:    url.UserPassword(cfg.user(), cfg.Password),
		Host:    net.JoinHostPort(cfg.Host, strconv.Itoa(port)),
		Path:    "/" + cfg.Database,
		RawPath: "/" + encodedDatabase,
	}
	query := url.Values{}
	query.Set("sslmode", sslMode)
	query.Set("default_transaction_read_only", "on")
	query.Set("statement_timeout", "5000ms")
	u.RawQuery = query.Encode()
	return u.String()
}

func postgresConnectionConfig(cfg sqlConfig, port int, sslMode string) (*pgx.ConnConfig, error) {
	parsed, err := pgx.ParseConfig(postgresDSN(cfg, port, sslMode))
	if err != nil {
		return nil, err
	}
	parsed.DialFunc = ssrf.SafeDialContext
	return parsed, nil
}

func probePostgres(ctx context.Context, configJSON []byte, driver string) ProbeResult {
	var cfg sqlConfig
	if err := json.Unmarshal(configJSON, &cfg); err != nil {
		return ProbeResult{OK: false, Message: "invalid config: " + err.Error()}
	}
	port := cfg.port()
	if port == 0 {
		port = 5432
	}
	if err := ssrf.AssertSafeHost(cfg.Host); err != nil {
		return ProbeResult{OK: false, Message: "unsafe host: " + err.Error()}
	}
	ssl := cfg.SSLMode
	if ssl == "" {
		ssl = "disable"
	}
	connConfig, err := postgresConnectionConfig(cfg, port, ssl)
	if err != nil {
		return ProbeResult{OK: false, Message: "invalid postgres connection config"}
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
