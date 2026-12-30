package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"gratia/migrations"
)

const migrationLockKey int64 = 0x677261746961 // "gratia"

// DatabaseURL returns DATABASE_URL or the local dev default.
func DatabaseURL() string {
	if url := strings.TrimSpace(os.Getenv("DATABASE_URL")); url != "" {
		return url
	}
	return "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable&search_path=gratia,public"
}

// MigrateDatabaseURL returns MIGRATE_DATABASE_URL when set (so runtime processes can
// use a least-privilege DATABASE_URL while migrations run as the schema owner),
// falling back to DatabaseURL() for single-user deployments.
func MigrateDatabaseURL() string {
	if url := strings.TrimSpace(os.Getenv("MIGRATE_DATABASE_URL")); url != "" {
		return url
	}
	return DatabaseURL()
}

// AutoMigrateEnabled is true unless GRATIA_AUTO_MIGRATE=false.
func AutoMigrateEnabled() bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv("GRATIA_AUTO_MIGRATE")))
	return v != "false" && v != "0" && v != "no"
}

// WaitForDatabase retries until Postgres accepts a connection or ctx expires.
func WaitForDatabase(ctx context.Context) error {
	url := DatabaseURL()
	delay := 2 * time.Second

	for attempt := 1; ; attempt++ {
		conn, err := pgx.Connect(ctx, url)
		if err == nil {
			conn.Close(ctx)
			return nil
		}
		if ctx.Err() != nil {
			return fmt.Errorf("database not ready: %w", ctx.Err())
		}

		log.Printf("database not ready (attempt %d): %v", attempt, err)
		select {
		case <-ctx.Done():
			return fmt.Errorf("database not ready: %w", ctx.Err())
		case <-time.After(delay):
		}
		if delay < 10*time.Second {
			delay += time.Second
		}
	}
}

// RunMigrations applies pending goose migrations using embedded SQL files and an advisory lock.
func RunMigrations(ctx context.Context) error {
	if !AutoMigrateEnabled() {
		log.Print("database migrations skipped (GRATIA_AUTO_MIGRATE=false)")
		return nil
	}

	dbConn, err := sql.Open("pgx", MigrateDatabaseURL())
	if err != nil {
		return fmt.Errorf("open db for migrate: %w", err)
	}
	defer dbConn.Close()

	if err := dbConn.PingContext(ctx); err != nil {
		return fmt.Errorf("ping db for migrate: %w", err)
	}

	// Do not CREATE goose_db_version manually: an empty table breaks goose (ErrNoNextVersion).
	if err := repairEmptyGooseVersionTable(ctx, dbConn); err != nil {
		return fmt.Errorf("goose version table repair: %w", err)
	}

	version, err := currentGooseVersion(dbConn)
	if err != nil {
		return fmt.Errorf("goose version: %w", err)
	}
	if version == 0 {
		legacy, err := detectLegacySchemaVersion(ctx, dbConn)
		if err != nil {
			return fmt.Errorf("detect legacy schema: %w", err)
		}
		if legacy > 0 {
			log.Printf("database: baselining goose to version %d from existing schema", legacy)
			if err := stampMigrationVersion(ctx, dbConn, legacy); err != nil {
				return fmt.Errorf("stamp goose version: %w", err)
			}
		}
	}

	if _, err := dbConn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", migrationLockKey); err != nil {
		return fmt.Errorf("migration lock: %w", err)
	}
	defer func() {
		if _, err := dbConn.ExecContext(context.Background(), "SELECT pg_advisory_unlock($1)", migrationLockKey); err != nil {
			log.Printf("migration unlock: %v", err)
		}
	}()

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("goose dialect: %w", err)
	}

	beforeVer, err := currentGooseVersion(dbConn)
	if err != nil {
		return fmt.Errorf("goose version before up: %w", err)
	}

	if err := goose.UpContext(ctx, dbConn, "."); err != nil {
		return fmt.Errorf("goose up: %w", err)
	}

	afterVer, err := currentGooseVersion(dbConn)
	if err != nil {
		return fmt.Errorf("goose version after up: %w", err)
	}

	if afterVer > beforeVer {
		log.Printf("database migrations applied: %d -> %d", beforeVer, afterVer)
		if migs, err := goose.CollectMigrations(".", beforeVer, afterVer); err == nil {
			for _, m := range migs {
				log.Printf("  + %s (version %d)", m.Source, m.Version)
			}
		}
	} else {
		log.Printf("database migrations: no pending (version %d)", afterVer)
	}
	return nil
}

// repairEmptyGooseVersionTable drops a goose_db_version table left empty by older
// bootstrap code (CREATE TABLE without seed row). Goose cannot migrate in that state.
func repairEmptyGooseVersionTable(ctx context.Context, dbConn *sql.DB) error {
	var exists bool
	if err := dbConn.QueryRowContext(ctx,
		`SELECT to_regclass('goose_db_version') IS NOT NULL`,
	).Scan(&exists); err != nil || !exists {
		return nil
	}
	var applied int
	if err := dbConn.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM goose_db_version WHERE is_applied = true`,
	).Scan(&applied); err != nil {
		return err
	}
	if applied == 0 {
		log.Print("database: dropping goose_db_version (no applied migration rows)")
		_, err := dbConn.ExecContext(ctx, `DROP TABLE goose_db_version`)
		return err
	}
	return nil
}

func stampMigrationVersion(ctx context.Context, dbConn *sql.DB, version int64) error {
	for v := int64(1); v <= version; v++ {
		if _, err := dbConn.ExecContext(ctx,
			`INSERT INTO goose_db_version (version_id, is_applied) VALUES ($1, true)`,
			v,
		); err != nil {
			return err
		}
	}
	return nil
}

func detectLegacySchemaVersion(ctx context.Context, dbConn *sql.DB) (int64, error) {
	checks := []struct {
		version int64
		query   string
	}{
		{7, `SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = 'gratia' AND table_name = 'agents' AND column_name = 'temperature'
		)`},
		{6, `SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = 'gratia' AND table_name = 'chat_sessions' AND column_name = 'llm_id'
		)`},
		{5, `SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = 'gratia' AND table_name = 'usage_log' AND column_name = 'llm_id'
		)`},
		{4, `SELECT to_regclass('gratia.data_retrievers') IS NOT NULL`},
		{3, `SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = 'gratia' AND table_name = 'app_settings' AND column_name = 'branding_avatar_mime'
		)`},
		{2, `SELECT to_regclass('gratia.llms') IS NOT NULL`},
		{1, `SELECT to_regclass('gratia.users') IS NOT NULL`},
	}

	for _, check := range checks {
		var ok bool
		if err := dbConn.QueryRowContext(ctx, check.query).Scan(&ok); err != nil {
			return 0, err
		}
		if ok {
			return check.version, nil
		}
	}
	return 0, nil
}

func currentGooseVersion(dbConn *sql.DB) (int64, error) {
	version, err := goose.GetDBVersion(dbConn)
	if err == nil {
		return version, nil
	}
	if errors.Is(err, goose.ErrNoNextVersion) {
		return 0, nil
	}
	return 0, err
}
