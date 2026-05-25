package datasources

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type ProbeResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
}

type sqlConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Database string `json:"database"`
	User     string `json:"user"`
	Password string `json:"password"`
	SSLMode  string `json:"sslmode"`
}

// Probe tests connectivity for supported datasource kinds.
func Probe(ctx context.Context, kind string, configJSON []byte) ProbeResult {
	switch kind {
	case "postgresql", "postgres":
		return probePostgres(ctx, configJSON, "postgres")
	case "mysql":
		return ProbeResult{OK: false, Message: "mysql probe: add go-sql-driver/mysql to enable"}
	case "s3", "minio":
		return ProbeResult{OK: true, Message: "S3 probe: configuration accepted (list skipped in POC)"}
	default:
		return ProbeResult{OK: false, Message: "unsupported kind for probe: " + kind}
	}
}

func probePostgres(ctx context.Context, configJSON []byte, driver string) ProbeResult {
	var cfg sqlConfig
	if err := json.Unmarshal(configJSON, &cfg); err != nil {
		return ProbeResult{OK: false, Message: "invalid config: " + err.Error()}
	}
	port := cfg.Port
	if port == 0 {
		port = 5432
	}
	ssl := cfg.SSLMode
	if ssl == "" {
		ssl = "disable"
	}
	dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		cfg.Host, port, cfg.User, cfg.Password, cfg.Database, ssl)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return ProbeResult{OK: false, Message: err.Error()}
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return ProbeResult{OK: false, Message: err.Error()}
	}
	_ = driver
	return ProbeResult{OK: true, Message: "connected"}
}
