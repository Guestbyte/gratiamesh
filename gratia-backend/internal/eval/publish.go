package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PublishParams creates an immutable dataset version from normalized rows.
type PublishParams struct {
	DatasetID   uuid.UUID
	PublishedBy uuid.UUID
	Stage       string
	Tag         string
	Rows        []NormalizedRow
}

// PublishResult is the created version plus row count.
type PublishResult struct {
	Version db.GratiaEvalDatasetVersion
	Rows    int
}

// PublishVersion inserts a new immutable version and its rows in one transaction.
// Rows must already pass NormalizeCases (caller validates).
func PublishVersion(ctx context.Context, pool *pgxpool.Pool, p PublishParams) (*PublishResult, error) {
	if pool == nil {
		return nil, fmt.Errorf("eval publish: pool is nil")
	}
	if len(p.Rows) == 0 {
		return nil, ErrEmptyImport
	}
	if len(p.Rows) > MaxRowsPerVersion {
		return nil, fmt.Errorf("%w: %d > %d", ErrTooManyRows, len(p.Rows), MaxRowsPerVersion)
	}
	stage := p.Stage
	if stage == "" {
		stage = "curated"
	}
	if err := ValidateStage(stage); err != nil {
		return nil, err
	}
	for i, row := range p.Rows {
		raw, err := json.Marshal(row)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", i, err)
		}
		if len(raw) > MaxRowJSONBytes {
			return nil, fmt.Errorf("%w: row %d", ErrRowTooLarge, i)
		}
	}
	checksum, err := ChecksumRows(p.Rows)
	if err != nil {
		return nil, err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("eval publish begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := db.New(tx)
	next, err := q.NextEvalDatasetVersion(ctx, p.DatasetID)
	if err != nil {
		return nil, fmt.Errorf("eval next version: %w", err)
	}

	var tag pgtype.Text
	if t := strings.TrimSpace(p.Tag); t != "" {
		tag = pgtype.Text{String: t, Valid: true}
	}

	ver, err := q.CreateEvalDatasetVersion(ctx, db.CreateEvalDatasetVersionParams{
		DatasetID:   p.DatasetID,
		Version:     next,
		Stage:       stage,
		Tag:         tag,
		RowCount:    int32(len(p.Rows)),
		Checksum:    checksum,
		PublishedBy: p.PublishedBy,
	})
	if err != nil {
		return nil, fmt.Errorf("eval create version: %w", err)
	}

	for i, row := range p.Rows {
		inJSON, err := json.Marshal(row.Input)
		if err != nil {
			return nil, fmt.Errorf("row %d input: %w", i, err)
		}
		expJSON, err := json.Marshal(row.Expected)
		if err != nil {
			return nil, fmt.Errorf("row %d expected: %w", i, err)
		}
		metaJSON, err := json.Marshal(row.Metadata)
		if err != nil {
			return nil, fmt.Errorf("row %d metadata: %w", i, err)
		}
		if _, err := q.CreateEvalDatasetRow(ctx, db.CreateEvalDatasetRowParams{
			DatasetVersionID: ver.ID,
			Position:         int32(i),
			Input:            inJSON,
			Expected:         expJSON,
			Metadata:         metaJSON,
		}); err != nil {
			return nil, fmt.Errorf("eval insert row %d: %w", i, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("eval publish commit: %w", err)
	}
	return &PublishResult{Version: ver, Rows: len(p.Rows)}, nil
}

// EnsureDataset loads a dataset or returns a not-found error.
func EnsureDataset(ctx context.Context, q *db.Queries, id uuid.UUID) (db.GratiaEvalDataset, error) {
	ds, err := q.GetEvalDatasetByID(ctx, id)
	if err != nil {
		if err == pgx.ErrNoRows {
			return db.GratiaEvalDataset{}, fmt.Errorf("dataset not found")
		}
		return db.GratiaEvalDataset{}, err
	}
	return ds, nil
}
