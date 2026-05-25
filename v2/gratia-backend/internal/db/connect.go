package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

var Pool *pgxpool.Pool

func Connect() error {
	if Pool != nil {
		return nil
	}

	url := DatabaseURL()

	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		return fmt.Errorf("create pgxpool: %w", err)
	}

	Pool = pool
	return nil
}

func Close() {
	if Pool != nil {
		Pool.Close()
		Pool = nil
	}
}
